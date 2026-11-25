package sqlite

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"athena-go/internal/identity"

	"golang.org/x/crypto/bcrypt"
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

func (c *Catalog) Bootstrap(ctx context.Context, name, password string) (identity.Principal, error) {
	if !identity.ValidAccountName(name) {
		return identity.Principal{}, identity.ErrCredentials
	}
	hash, err := identity.PasswordHash(password)
	if err != nil {
		return identity.Principal{}, err
	}
	var p identity.Principal
	err = c.write(ctx, func(tx *sql.Tx) error {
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

func (c *Catalog) Authenticate(ctx context.Context, name, password string) (identity.Principal, error) {
	var p identity.Principal
	var hash []byte
	if !identity.ValidAccountName(name) || len(password) > 72 {
		return p, identity.ErrCredentials
	}
	err := c.db.QueryRowContext(ctx, `
SELECT id,generation,name,staff,password_hash FROM accounts WHERE name = ?`, name).
		Scan(&p.ID, &p.Generation, &p.Name, &p.Staff, &hash)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return identity.Principal{}, identity.ErrCredentials
	}
	return p, c.checkSession(ctx, c.db, p)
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

func (c *Catalog) IssueCode(ctx context.Context, p identity.Principal, account string, now time.Time) (string, error) {
	if !p.Staff {
		return "", identity.ErrDenied
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	code := hex.EncodeToString(secret[:])
	digest := sha256.Sum256([]byte(code))
	err := c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var accountID sql.NullInt64
		lifetime := 24 * time.Hour
		if account != "" {
			if err := tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE name = ?", account).Scan(&accountID); err != nil {
				return err
			}
			lifetime = 30 * time.Minute
			if _, err := tx.ExecContext(ctx, "DELETE FROM account_codes WHERE account_id = ?", accountID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM account_codes WHERE expires_at <= ?", now.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO account_codes VALUES (?,?,?)", digest[:], accountID, now.Add(lifetime).Unix())
		return err
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

func (c *Catalog) Redeem(ctx context.Context, reset bool, name, password, code string, now time.Time) (identity.Principal, error) {
	if !identity.ValidAccountName(name) || len(code) != 64 {
		return identity.Principal{}, identity.ErrCredentials
	}
	code = strings.ToLower(code)
	if _, err := hex.DecodeString(code); err != nil {
		return identity.Principal{}, identity.ErrCredentials
	}
	hash, err := identity.PasswordHash(password)
	if err != nil {
		return identity.Principal{}, err
	}
	digest := sha256.Sum256([]byte(code))
	var p identity.Principal
	err = c.write(ctx, func(tx *sql.Tx) error {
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
