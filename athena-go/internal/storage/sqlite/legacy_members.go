package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"

	"athena-go/internal/legacy"
)

const legacyMemberSchema = `
ALTER TABLE accounts ADD COLUMN pending_reset INTEGER NOT NULL DEFAULT 0 CHECK (pending_reset IN (0,1));
CREATE TABLE legacy_members (
 source_id INTEGER PRIMARY KEY CHECK (source_id > 0),
 account_id INTEGER NOT NULL UNIQUE REFERENCES accounts(id)
);
`

// ImportLegacyMembers imports an operator-approved, credential-free identity map.
// The entire map is atomic; existing accounts can never be implicitly claimed.
func (c *Catalog) ImportLegacyMembers(ctx context.Context, input io.Reader) (legacy.MemberReport, error) {
	var report legacy.MemberReport
	err := c.write(ctx, func(tx *sql.Tx) error {
		var admin bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE system_admin=1 AND pending_reset=0)`).Scan(&admin); err != nil {
			return err
		}
		if !admin {
			return errors.New("請先初始化站務帳號")
		}
		return legacy.ScanMembers(input, func(row int, id int64, name string) error {
			invalid := fmt.Errorf("會員對照表第 %d 筆身分衝突", row)
			var existing string
			err := tx.QueryRowContext(ctx, `SELECT a.name FROM legacy_members m JOIN accounts a ON a.id=m.account_id WHERE m.source_id=?`, id).Scan(&existing)
			if err == nil {
				if existing != name {
					return invalid
				}
				report.Unchanged++
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var accountID int64
			err = tx.QueryRowContext(ctx, `INSERT INTO accounts(name,password_hash,pending_reset) VALUES (?,X'',1) ON CONFLICT(name) DO NOTHING RETURNING id`, name).Scan(&accountID)
			if errors.Is(err, sql.ErrNoRows) {
				return invalid
			}
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO legacy_members(source_id,account_id) VALUES (?,?)`, id, accountID); err != nil {
				return err
			}
			report.Imported++
			return nil
		})
	})
	if err != nil {
		return legacy.MemberReport{}, err
	}
	return report, nil
}
