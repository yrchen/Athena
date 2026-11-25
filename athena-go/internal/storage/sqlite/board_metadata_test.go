package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"

	"athena-go/internal/board"
)

func TestBoardMetadataMigratesVersionFive(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "athena.sqlite")
	old, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.ExecContext(ctx, createCatalogSchema+accountSchema+boardSchema+legacySchema+mailSchema+`
INSERT INTO boards(id,title,public) VALUES (17,'合成舊看板',1);
INSERT INTO articles(id,board_id,title,body) VALUES (42,17,'合成舊文章','合成內文');
PRAGMA user_version = 5;`)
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
	reader := c.Reader(board.GuestAccess)
	m, err := reader.BoardDetails(ctx, 17)
	if err != nil || m.ID != 17 || m.Name != "board-17" || m.Title != "合成舊看板" || m.Status != board.Active {
		t.Fatalf("升級後看板：%+v, %v", m, err)
	}
	a, err := reader.Article(ctx, 42)
	if err != nil || a.BoardID != 17 || a.Title != "合成舊文章" {
		t.Fatalf("升級後文章：%+v, %v", a, err)
	}
	var version int
	if err := c.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 6 {
		t.Fatalf("migration 版本：%d, %v", version, err)
	}
}
