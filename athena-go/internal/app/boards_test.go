package app

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"athena-go/internal/article"
	boardpkg "athena-go/internal/board"
	"athena-go/internal/identity"
	"athena-go/internal/storage/sqlite"
)

func addTestMember(t *testing.T, c *sqlite.Catalog, op identity.Principal, name string) identity.Principal {
	t.Helper()
	code, err := c.IssueCode(t.Context(), op, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	member, err := c.Redeem(t.Context(), false, name, "synthetic member password", code, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return member
}

func TestModerationPreservesThreadAndScope(t *testing.T) {
	ctx := t.Context()
	database := filepath.Join(t.TempDir(), "athena.sqlite")
	c, err := sqlite.Open(ctx, database, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if c != nil {
			c.Close()
		}
	}()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	mod := addTestMember(t, c, op, "moderator")
	reader := addTestMember(t, c, op, "reader")
	board, err := c.CreateBoard(ctx, op, "社群討論", true)
	if err != nil {
		t.Fatal(err)
	}
	outside, err := c.CreateBoard(ctx, op, "另一個看板", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AssignModerator(ctx, op, board, mod.Name); err != nil {
		t.Fatal(err)
	}
	publish := func(board, reply int64, title, body string) int64 {
		t.Helper()
		id, err := c.Post(ctx, reader, board, reply, title, body)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	root := publish(board, 0, "主文", "主文內容")
	first := publish(0, root, "", "第一則")
	second := publish(0, root, "", "第二則")
	other := publish(outside, 0, "別板文章", "另一個看板")
	if _, err := c.Post(ctx, reader, 0, first, "", "二層回覆"); !errors.Is(err, identity.ErrUnavailable) {
		t.Fatalf("reply to reply: %v", err)
	}
	if err := c.Moderate(ctx, mod, other, true, "跨板限制"); !errors.Is(err, identity.ErrDenied) {
		t.Fatalf("out-of-scope moderator: %v", err)
	}
	if err := c.Moderate(ctx, mod, second, true, "個別回覆"); err != nil {
		t.Fatal(err)
	}
	if err := c.Moderate(ctx, mod, root, true, "暫時隱藏"); err != nil {
		t.Fatal(err)
	}
	guest := c.Reader(boardpkg.GuestAccess)
	for _, id := range []int64{root, first, second} {
		if _, err := guest.Article(ctx, id); !errors.Is(err, boardpkg.ErrNotFound) {
			t.Fatalf("hidden thread article %d: %v", id, err)
		}
	}
	if got, err := guest.Articles(ctx, board); err != nil || len(got) != 0 {
		t.Fatalf("hidden thread appears in list: %v %v", got, err)
	}
	if entry, err := c.MemberReader(mod).Article(ctx, first); err != nil || entry.Body != "第一則" {
		t.Fatalf("moderator cannot inspect thread: %q %v", entry.Body, err)
	}
	if err := c.Moderate(ctx, mod, root, false, "重新開放"); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c, err = sqlite.Open(ctx, database, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.Reader(boardpkg.GuestAccess).Articles(ctx, board)
	if err != nil || !slices.Equal(items, []article.Entry{{ID: root, Title: "主文"}, {ID: first, Title: "Re: 主文"}}) {
		t.Fatalf("restored ordering or reply visibility: %v %v", items, err)
	}
	events, err := c.ModerationLog(ctx, mod, root)
	if err != nil || len(events) != 2 || events[0].Reason != "暫時隱藏" || events[1].Reason != "重新開放" || events[0].Actor != mod.Name || events[0].At == 0 {
		t.Fatalf("audit record: %v %v", events, err)
	}
}
