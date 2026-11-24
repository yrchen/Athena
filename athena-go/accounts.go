package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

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

var (
	errDenied         = errors.New("權限不足")
	errUnavailable    = errors.New("找不到可用項目")
	errSessionExpired = errors.New("登入已失效")
	errCredentials    = errors.New("帳號或認證資料無效")
	accountName       = regexp.MustCompile(`^[a-z][a-z0-9_]{2,23}$`)
)

type principal struct {
	id         int64
	generation int64
	name       string
	staff      bool
}

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func validAccountName(name string) bool {
	return accountName.MatchString(name) && name != "guest" && name != "register" && name != "reset"
}

func passwordHash(password string) ([]byte, error) {
	if len(password) < 12 || len(password) > 72 {
		return nil, errors.New("密碼須為 12 至 72 個 UTF-8 位元組")
	}
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

func (c *catalog) bootstrap(ctx context.Context, name, password string) (principal, error) {
	if !validAccountName(name) {
		return principal{}, errCredentials
	}
	hash, err := passwordHash(password)
	if err != nil {
		return principal{}, err
	}
	var p principal
	err = c.write(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `
INSERT INTO accounts(name,password_hash,staff)
SELECT ?,?,1 WHERE NOT EXISTS (SELECT 1 FROM accounts)
RETURNING id, generation, name, staff`, name, hash).Scan(&p.id, &p.generation, &p.name, &p.staff)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return principal{}, errors.New("站台已有帳號")
	}
	return p, err
}

func (c *catalog) authenticate(ctx context.Context, name, password string) (principal, error) {
	var p principal
	var hash []byte
	if !validAccountName(name) || len(password) > 72 {
		return p, errCredentials
	}
	err := c.db.QueryRowContext(ctx, `
SELECT id,generation,name,staff,password_hash FROM accounts WHERE name = ?`, name).
		Scan(&p.id, &p.generation, &p.name, &p.staff, &hash)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return principal{}, errCredentials
	}
	return p, c.checkSession(ctx, c.db, p)
}

func (c *catalog) checkSession(ctx context.Context, q rowQuery, p principal) error {
	var one int
	err := q.QueryRowContext(ctx, `
SELECT 1 FROM accounts WHERE id = ? AND generation = ? AND staff = ?`, p.id, p.generation, p.staff).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errSessionExpired
	}
	return err
}

func (c *catalog) issueCode(ctx context.Context, p principal, account string, now time.Time) (string, error) {
	if !p.staff {
		return "", errDenied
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

func (c *catalog) redeem(ctx context.Context, reset bool, name, password, code string, now time.Time) (principal, error) {
	if !validAccountName(name) || len(code) != 64 {
		return principal{}, errCredentials
	}
	code = strings.ToLower(code)
	if _, err := hex.DecodeString(code); err != nil {
		return principal{}, errCredentials
	}
	hash, err := passwordHash(password)
	if err != nil {
		return principal{}, err
	}
	digest := sha256.Sum256([]byte(code))
	var p principal
	err = c.write(ctx, func(tx *sql.Tx) error {
		var target sql.NullInt64
		if err := tx.QueryRowContext(ctx, `
DELETE FROM account_codes WHERE digest = ? AND expires_at > ? RETURNING account_id`, digest[:], now.Unix()).Scan(&target); err != nil {
			return err
		}
		if target.Valid != reset {
			return errCredentials
		}
		if reset {
			return tx.QueryRowContext(ctx, `
UPDATE accounts SET password_hash = ?, generation = generation + 1 WHERE id = ? AND name = ?
RETURNING id,generation,name,staff`, hash, target.Int64, name).Scan(&p.id, &p.generation, &p.name, &p.staff)
		}
		return tx.QueryRowContext(ctx, `
INSERT INTO accounts(name,password_hash) VALUES (?,?) ON CONFLICT(name) DO NOTHING
RETURNING id,generation,name,staff`, name, hash).Scan(&p.id, &p.generation, &p.name, &p.staff)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return principal{}, errCredentials
	}
	return p, err
}

func (c *catalog) write(ctx context.Context, apply func(*sql.Tx) error) error {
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
