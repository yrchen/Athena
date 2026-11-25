package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"athena-go/internal/identity"
)

const accountSchema = `
CREATE TABLE accounts (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    password_hash BLOB NOT NULL,
    staff INTEGER NOT NULL DEFAULT 0 CHECK (staff IN (0, 1)),
    generation INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE account_codes (
    digest BLOB PRIMARY KEY NOT NULL,
    account_id INTEGER REFERENCES accounts(id),
    expires_at INTEGER NOT NULL
);
`

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (c *Catalog) CreateFirstAccount(ctx context.Context, name string, hash []byte) (identity.Principal, error) {
	var p identity.Principal
	err := c.write(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `
INSERT INTO accounts(name,password_hash,staff)
SELECT ?,?,1 WHERE NOT EXISTS (SELECT 1 FROM accounts)
RETURNING id, generation, name, staff`, name, hash).Scan(&p.ID, &p.Generation, &p.Name, &p.Staff)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Principal{}, errors.New("站台已有帳號")
	}
	return p, err
}

func (c *Catalog) Credentials(ctx context.Context, name string) (identity.Principal, []byte, error) {
	var p identity.Principal
	var hash []byte
	err := c.db.QueryRowContext(ctx, `
SELECT id,generation,name,staff,password_hash FROM accounts WHERE name = ?`, name).
		Scan(&p.ID, &p.Generation, &p.Name, &p.Staff, &hash)
	return p, hash, err
}

func (c *Catalog) checkSession(ctx context.Context, q rowQuery, p identity.Principal) error {
	var one int
	err := q.QueryRowContext(ctx, `
SELECT 1 FROM accounts WHERE id = ? AND generation = ? AND staff = ?`, p.ID, p.Generation, p.Staff).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrSessionExpired
	}
	return err
}

func (c *Catalog) SaveCode(ctx context.Context, p identity.Principal, account string, digest [32]byte, now, expiresAt time.Time) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var accountID sql.NullInt64
		if account != "" {
			if err := tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE name = ?", account).Scan(&accountID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM account_codes WHERE account_id = ?", accountID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM account_codes WHERE expires_at <= ?", now.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO account_codes VALUES (?,?,?)", digest[:], accountID, expiresAt.Unix())
		return err
	})
}

func (c *Catalog) ConsumeCode(ctx context.Context, reset bool, name string, hash []byte, digest [32]byte, now time.Time) (identity.Principal, error) {
	var p identity.Principal
	err := c.write(ctx, func(tx *sql.Tx) error {
		var target sql.NullInt64
		if err := tx.QueryRowContext(ctx, `
DELETE FROM account_codes WHERE digest = ? AND expires_at > ? RETURNING account_id`, digest[:], now.Unix()).Scan(&target); err != nil {
			return err
		}
		if target.Valid != reset {
			return identity.ErrCredentials
		}
		if reset {
			return tx.QueryRowContext(ctx, `
UPDATE accounts SET password_hash = ?, generation = generation + 1 WHERE id = ? AND name = ?
RETURNING id,generation,name,staff`, hash, target.Int64, name).Scan(&p.ID, &p.Generation, &p.Name, &p.Staff)
		}
		return tx.QueryRowContext(ctx, `
INSERT INTO accounts(name,password_hash) VALUES (?,?) ON CONFLICT(name) DO NOTHING
RETURNING id,generation,name,staff`, name, hash).Scan(&p.ID, &p.Generation, &p.Name, &p.Staff)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Principal{}, identity.ErrCredentials
	}
	return p, err
}

func (c *Catalog) write(ctx context.Context, apply func(*sql.Tx) error) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (c *Catalog) CheckSession(ctx context.Context, p identity.Principal) error {
	return c.checkSession(ctx, c.db, p)
}
