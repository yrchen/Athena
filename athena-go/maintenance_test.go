package main

import (
	"athena-go/internal/board"
	"athena-go/internal/storage/sqlite"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupRestoreAndMigration(t *testing.T) {
	ctx := t.Context()
	source := filepath.Join(t.TempDir(), "source.sqlite")
	old, err := sql.Open("sqlite3", source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`
CREATE TABLE boards (
    id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    public INTEGER NOT NULL CHECK (public IN (0, 1))
);
CREATE TABLE articles (
    id INTEGER PRIMARY KEY,
    board_id INTEGER NOT NULL REFERENCES boards(id),
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1))
);
CREATE INDEX articles_board ON articles(board_id, id);
` + `
INSERT INTO boards (title, public) VALUES ('舊版產生的看板',1);
INSERT INTO articles (board_id,title,body) VALUES (1,'升級前文章','合成內文');
PRAGMA user_version = 1;`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	before := filepath.Join(t.TempDir(), "before-upgrade.sqlite")
	if err := sqlite.BackupDatabase(ctx, source, before); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.BackupDatabase(ctx, source, before); err == nil {
		t.Fatal("backup overwrote an existing destination")
	}
	if err := sqlite.CheckDatabase(ctx, before); err != nil {
		t.Fatal(err)
	}
	snapshot, err := sql.Open("sqlite3", before)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	err = snapshot.QueryRow("PRAGMA user_version").Scan(&version)
	snapshot.Close()
	if err != nil || version != 1 {
		t.Fatalf("pre-upgrade snapshot version %d: %v", version, err)
	}

	upgraded, err := sqlite.Open(ctx, source, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	article, err := upgraded.Reader(board.GuestAccess).Article(ctx, 1)
	if err != nil || article.Title != "升級前文章" {
		t.Fatalf("migration lost public article: %+v %v", article, err)
	}
	if _, err := upgraded.Bootstrap(ctx, "operator", "synthetic administrator password"); err != nil {
		t.Fatal(err)
	}
	after := filepath.Join(t.TempDir(), "after-upgrade.sqlite")
	if err := sqlite.BackupDatabase(ctx, source, after); err != nil {
		t.Fatal(err)
	}
	upgraded.Close()

	restoredFile := filepath.Join(t.TempDir(), "restored.sqlite")
	image, err := os.ReadFile(after)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(restoredFile, image, 0o600); err != nil {
		t.Fatal(err)
	}
	restored, err := sqlite.Open(ctx, restoredFile, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if _, err := restored.Authenticate(ctx, "operator", "synthetic administrator password"); err != nil {
		t.Fatal(err)
	}
	entry, err := restored.Reader(board.GuestAccess).Article(ctx, 1)
	if err != nil || entry.Body != "合成內文" {
		t.Fatalf("restored article: %+v %v", entry, err)
	}
}
