package app

import (
	"athena-go/internal/article"
	"testing"
)

func TestArticleLifecycleKeepsIdentityAndAudit(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	member := addTestMember(t, c, op, "reader")
	boardID, err := c.CreateBoard(ctx, op, "合成看板", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AssignModerator(ctx, op, boardID, op.Name); err != nil {
		t.Fatal(err)
	}
	root, err := c.Post(ctx, member, boardID, 0, "主文", "合成原文")
	if err != nil {
		t.Fatal(err)
	}
	reply, err := c.Post(ctx, member, 0, root, "", "合成回覆")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.React(ctx, member, root, article.Push, "合成推文"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteArticle(ctx, op, root, true, "合成刪除原因"); err != nil {
		t.Fatal(err)
	}
	items, err := c.GuestReader().Articles(ctx, boardID)
	if err != nil || len(items) != 0 {
		t.Fatalf("刪除後公開清單：%+v %v", items, err)
	}
	if err := c.DeleteArticle(ctx, op, root, false, "合成復原原因"); err != nil {
		t.Fatal(err)
	}
	items, err = c.GuestReader().Articles(ctx, boardID)
	if err != nil || len(items) != 2 || items[0].ID != root || items[1].ID != reply {
		t.Fatalf("復原清單：%+v %v", items, err)
	}
	reactions, err := c.GuestReader().Reactions(ctx, root)
	if err != nil || len(reactions) != 1 {
		t.Fatalf("復原推文：%+v %v", reactions, err)
	}
	audit, err := c.ModerationLog(ctx, op, root)
	if err != nil || len(audit) != 2 || audit[0].Action != "delete" || audit[1].Action != "undelete" {
		t.Fatalf("稽核：%+v %v", audit, err)
	}
}
