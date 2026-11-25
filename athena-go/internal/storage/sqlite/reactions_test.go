package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestReactionMigrationPreservesArticleThread(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "athena.sqlite")
	old, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.ExecContext(ctx, createCatalogSchema+accountSchema+boardSchema+legacySchema+mailSchema+boardMetadataSchema+roleSchema+`
 INSERT INTO boards(id,title,public,name) VALUES (31,'合成看板',1,'board-31');
 INSERT INTO articles(id,board_id,title,body) VALUES (44,31,'主文','原文');
 INSERT INTO articles(id,board_id,title,body,reply_to) VALUES (45,31,'回覆','內容',44);
 PRAGMA user_version=7;`)
	if err != nil {
		old.Close()
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	c, err := Open(ctx, file, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	root, err := c.GuestReader().Article(ctx, 44)
	if err != nil || root.ID != 44 || root.Body != "原文" {
		t.Fatalf("主文：%+v %v", root, err)
	}
	reply, err := c.GuestReader().Article(ctx, 45)
	if err != nil || reply.ID != 45 || reply.ReplyTo == nil || *reply.ReplyTo != 44 {
		t.Fatalf("回覆：%+v %v", reply, err)
	}
	items, err := c.GuestReader().Reactions(ctx, 44)
	if err != nil || len(items) != 0 {
		t.Fatalf("推文：%+v %v", items, err)
	}
	var version int
	if err := c.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 12 {
		t.Fatalf("migration：%d %v", version, err)
	}
}
