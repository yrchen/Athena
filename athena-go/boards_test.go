package main

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func addTestMember(t *testing.T, c *catalog, op principal, name string) principal {
	t.Helper()
	code, err := c.issueCode(t.Context(), op, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	member, err := c.redeem(t.Context(), false, name, "synthetic member password", code, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return member
}

func TestModerationPreservesThreadAndScope(t *testing.T) {
	ctx := t.Context()
	database := filepath.Join(t.TempDir(), "athena.sqlite")
	c, err := openCatalog(ctx, database, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if c != nil {
			c.Close()
		}
	}()
	op, err := c.bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	mod := addTestMember(t, c, op, "moderator")
	reader := addTestMember(t, c, op, "reader")
	board, err := c.createBoard(ctx, op, "社群討論", true)
	if err != nil {
		t.Fatal(err)
	}
	outside, err := c.createBoard(ctx, op, "另一個看板", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.assignModerator(ctx, op, board, mod.name); err != nil {
		t.Fatal(err)
	}
	publish := func(board, reply int64, title, body string) int64 {
		t.Helper()
		id, err := c.post(ctx, reader, board, reply, title, body)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	root := publish(board, 0, "主文", "主文內容")
	first := publish(0, root, "", "第一則")
	second := publish(0, root, "", "第二則")
	other := publish(outside, 0, "別板文章", "另一個看板")
	if _, err := c.post(ctx, reader, 0, first, "", "二層回覆"); !errors.Is(err, errUnavailable) {
		t.Fatalf("reply to reply: %v", err)
	}
	if err := c.moderate(ctx, mod, other, true, "跨板限制"); !errors.Is(err, errDenied) {
		t.Fatalf("out-of-scope moderator: %v", err)
	}
	if err := c.moderate(ctx, mod, second, true, "個別回覆"); err != nil {
		t.Fatal(err)
	}
	if err := c.moderate(ctx, mod, root, true, "暫時隱藏"); err != nil {
		t.Fatal(err)
	}
	guest := c.reader(guestAccess)
	for _, id := range []int64{root, first, second} {
		if _, err := guest.article(ctx, id); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("hidden thread article %d: %v", id, err)
		}
	}
	if got, err := guest.articles(ctx, board); err != nil || len(got) != 0 {
		t.Fatalf("hidden thread appears in list: %v %v", got, err)
	}
	if entry, err := c.memberReader(mod).article(ctx, first); err != nil || entry.body != "第一則" {
		t.Fatalf("moderator cannot inspect thread: %q %v", entry.body, err)
	}
	if err := c.moderate(ctx, mod, root, false, "重新開放"); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c, err = openCatalog(ctx, database, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.reader(guestAccess).articles(ctx, board)
	if err != nil || !slices.Equal(items, []catalogEntry{{root, "主文"}, {first, "Re: 主文"}}) {
		t.Fatalf("restored ordering or reply visibility: %v %v", items, err)
	}
	events, err := c.moderationLog(ctx, mod, root)
	if err != nil || len(events) != 2 || events[0].reason != "暫時隱藏" || events[1].reason != "重新開放" || events[0].actor != mod.name || events[0].at == 0 {
		t.Fatalf("audit record: %v %v", events, err)
	}
}
