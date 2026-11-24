package main

import (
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
	if _, err := old.Exec(createCatalogSchema + `
INSERT INTO boards (title, public) VALUES ('舊版產生的看板',1);
INSERT INTO articles (board_id,title,body) VALUES (1,'升級前文章','合成內文');
PRAGMA user_version = 1;`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	before := filepath.Join(t.TempDir(), "before-upgrade.sqlite")
	if err := backupDatabase(ctx, source, before); err != nil {
		t.Fatal(err)
	}
	if err := backupDatabase(ctx, source, before); err == nil {
		t.Fatal("backup overwrote an existing destination")
	}
	if err := checkDatabase(ctx, before); err != nil {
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

	upgraded, err := openCatalog(ctx, source, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	article, err := upgraded.reader(guestAccess).article(ctx, 1)
	if err != nil || article.title != "升級前文章" {
		t.Fatalf("migration lost public article: %+v %v", article, err)
	}
	if _, err := upgraded.bootstrap(ctx, "operator", "synthetic administrator password"); err != nil {
		t.Fatal(err)
	}
	after := filepath.Join(t.TempDir(), "after-upgrade.sqlite")
	if err := backupDatabase(ctx, source, after); err != nil {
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
	restored, err := openCatalog(ctx, restoredFile, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if _, err := restored.authenticate(ctx, "operator", "synthetic administrator password"); err != nil {
		t.Fatal(err)
	}
	entry, err := restored.reader(guestAccess).article(ctx, 1)
	if err != nil || entry.body != "合成內文" {
		t.Fatalf("restored article: %+v %v", entry, err)
	}
}
