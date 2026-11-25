package app

import (
	"path/filepath"
	"slices"
	"testing"

	"athena-go/internal/article"
	"athena-go/internal/storage/sqlite"
)

func TestArticleReactionsPreserveOriginal(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "athena.sqlite")
	c, err := openStation(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	staff, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	member := addTestMember(t, c, staff, "reader")
	boardID, err := c.CreateBoard(ctx, staff, "合成討論", true)
	if err != nil {
		t.Fatal(err)
	}
	id, err := c.Post(ctx, member, boardID, 0, "主文", "原文內容")
	if err != nil {
		t.Fatal(err)
	}
	reply, err := c.Post(ctx, member, 0, id, "", "回覆內容")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []article.Evaluation{article.Push, article.Boo, article.Comment} {
		if _, err := c.React(ctx, member, id, kind, "合成推文"); err != nil {
			t.Fatal(err)
		}
	}
	got, err := c.GuestReader().Article(ctx, id)
	if err != nil || got.ID != id || got.Body != "原文內容" || got.ReplyTo != nil {
		t.Fatalf("主文：%+v %v", got, err)
	}
	child, err := c.GuestReader().Article(ctx, reply)
	if err != nil || child.ID != reply || child.ReplyTo == nil || *child.ReplyTo != id {
		t.Fatalf("回覆：%+v %v", child, err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c, err = openStation(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	reactions, err := c.GuestReader().Reactions(ctx, id)
	if err != nil || len(reactions) != 3 {
		t.Fatalf("推文：%+v %v", reactions, err)
	}
	for i, kind := range []article.Evaluation{article.Push, article.Boo, article.Comment} {
		if reactions[i].ArticleID != id || reactions[i].Kind != kind || reactions[i].Author != "reader" {
			t.Fatalf("推文：%+v", reactions[i])
		}
	}
	snapshot := filepath.Join(t.TempDir(), "snapshot.sqlite")
	if err := sqlite.BackupDatabase(ctx, path, snapshot); err != nil {
		t.Fatal(err)
	}
	restored, err := openStation(ctx, snapshot, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	saved, err := restored.GuestReader().Reactions(ctx, id)
	if err != nil || !slices.Equal(saved, reactions) {
		t.Fatalf("還原推文：%+v %v", saved, err)
	}

}
