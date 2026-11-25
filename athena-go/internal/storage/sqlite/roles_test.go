package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestRoleMigrationPreservesExistingAccounts(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "athena.sqlite")
	old, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.ExecContext(ctx, createCatalogSchema+accountSchema+boardSchema+legacySchema+mailSchema+boardMetadataSchema+`
INSERT INTO accounts(id,name,password_hash,staff,generation) VALUES (17,'operator',X'00',1,4),(22,'reader',X'01',0,2);
PRAGMA user_version = 6;`)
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
	admin, _, err := c.Credentials(ctx, "operator")
	if err != nil || admin.ID != 17 || admin.Generation != 4 || !admin.Staff || !admin.SystemAdmin {
		t.Fatalf("既有站務：%+v, %v", admin, err)
	}
	member, _, err := c.Credentials(ctx, "reader")
	if err != nil || member.ID != 22 || member.Generation != 2 || member.Staff || member.SystemAdmin {
		t.Fatalf("既有會員：%+v, %v", member, err)
	}
	var version int
	if err := c.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 7 {
		t.Fatalf("migration 版本：%d, %v", version, err)
	}
}
