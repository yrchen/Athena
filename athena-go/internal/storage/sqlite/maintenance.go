package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func openSnapshot(ctx context.Context, source string) (*sql.DB, error) {
	name, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", sqliteFileURI(name)+"?mode=ro&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func BackupDatabase(ctx context.Context, source, destination string) error {
	db, err := openSnapshot(ctx, source)
	if err != nil {
		return err
	}
	defer db.Close()
	name, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", name); err != nil {
		os.Remove(name)
		return err
	}
	if err := CheckDatabase(ctx, name); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func CheckDatabase(ctx context.Context, name string) error {
	db, err := openSnapshot(ctx, name)
	if err != nil {
		return err
	}
	defer db.Close()
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("SQLite 完整性檢查失敗: %s", integrity)
	}
	var violations int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&violations); err != nil {
		return err
	}
	if violations != 0 {
		return errors.New("SQLite 外鍵檢查失敗")
	}
	return nil
}
