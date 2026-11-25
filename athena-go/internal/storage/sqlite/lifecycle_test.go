package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestLifecycleMigrationPreservesAuditAndContent(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "station.sqlite")
	old, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.ExecContext(ctx, createCatalogSchema+accountSchema+boardSchema+legacySchema+mailSchema+boardMetadataSchema+roleSchema+reactionSchema+`
INSERT INTO accounts(id,name,password_hash,staff,system_admin) VALUES(17,'operator',X'00',1,1);
INSERT INTO boards(id,title,public,name) VALUES(31,'合成看板',1,'board-31');
INSERT INTO articles(id,board_id,title,body) VALUES(44,31,'合成主文','原文');
INSERT INTO article_reactions(id,article_id,author_id,kind,body,created_at) VALUES(53,44,17,'push','合成推文',100);
INSERT INTO moderation_log(article_id,actor_id,hidden,reason,at) VALUES(44,17,1,'隱藏',100),(44,17,0,'恢復',101);
PRAGMA user_version=8;`)
	if err != nil {
		old.Close()
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	c, err := Open(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	actor, _, err := c.Credentials(ctx, "operator")
	if err != nil {
		t.Fatal(err)
	}
	events, err := c.ModerationLog(ctx, actor, 44)
	if err != nil || len(events) != 2 || events[0].Action != "hide" || events[1].Action != "restore" {
		t.Fatalf("稽核：%+v %v", events, err)
	}
	original, err := c.GuestReader().Article(ctx, 44)
	if err != nil || original.ID != 44 || original.Deleted || original.Body != "原文" {
		t.Fatalf("文章：%+v %v", original, err)
	}
	reactions, err := c.GuestReader().Reactions(ctx, 44)
	if err != nil || len(reactions) != 1 || reactions[0].ID != 53 {
		t.Fatalf("推文：%+v %v", reactions, err)
	}
}
