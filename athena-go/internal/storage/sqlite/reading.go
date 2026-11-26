package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/reading"
)

const readingSchema = `
CREATE TABLE member_favorites (
 account_id INTEGER NOT NULL REFERENCES accounts(id),
 board_id INTEGER NOT NULL REFERENCES boards(id),
 PRIMARY KEY(account_id,board_id)
);
CREATE TABLE member_collections (
 account_id INTEGER NOT NULL REFERENCES accounts(id),
 article_id INTEGER NOT NULL REFERENCES articles(id),
 PRIMARY KEY(account_id,article_id)
);
CREATE TABLE member_reading (
 account_id INTEGER NOT NULL REFERENCES accounts(id),
 article_id INTEGER NOT NULL REFERENCES articles(id),
 is_read INTEGER NOT NULL DEFAULT 0 CHECK(is_read IN (0,1)),
 progress INTEGER NOT NULL DEFAULT 0 CHECK(progress BETWEEN 0 AND 100),
 PRIMARY KEY(account_id,article_id)
);`

const readingArticleFrom = ` FROM articles JOIN boards ON boards.id=articles.board_id `

func (c *Catalog) Saved(ctx context.Context, p identity.Principal, kind reading.Kind) ([]article.Entry, error) {
	if err := c.CheckSession(ctx, p); err != nil {
		return nil, err
	}
	reader := catalogReader{principal: p}
	var query string
	switch kind {
	case reading.Favorite:
		query = `SELECT boards.id,boards.title FROM boards JOIN member_favorites ON member_favorites.board_id=boards.id WHERE member_favorites.account_id=:owner AND ` + readableBoard + ` ORDER BY boards.id`
	case reading.Collection:
		query = `SELECT articles.id,articles.title` + readingArticleFrom + `JOIN member_collections ON member_collections.article_id=articles.id WHERE member_collections.account_id=:owner AND ` + readableArticle + ` ORDER BY articles.id`
	default:
		return nil, identity.ErrUnavailable
	}
	return queryEntries(ctx, c.db, query, reader.arguments(sql.Named("owner", p.ID))...)
}

func readableTarget(ctx context.Context, tx *sql.Tx, p identity.Principal, kind reading.Kind, id int64) error {
	reader := catalogReader{principal: p}
	var query string
	switch kind {
	case reading.Favorite:
		query = `SELECT boards.id FROM boards WHERE boards.id=? AND ` + readableBoard
	case reading.Collection:
		query = `SELECT articles.id` + readingArticleFrom + `WHERE articles.id=? AND ` + readableArticle
	default:
		return identity.ErrUnavailable
	}
	var target int64
	err := tx.QueryRowContext(ctx, query, reader.arguments(id)...).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrUnavailable
	}
	return err
}

func (c *Catalog) SetSaved(ctx context.Context, p identity.Principal, kind reading.Kind, id int64, on bool) error {
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		if err := readableTarget(ctx, tx, p, kind, id); err != nil {
			return err
		}
		var query string
		switch kind {
		case reading.Favorite:
			if on {
				query = `INSERT INTO member_favorites(account_id,board_id) VALUES(?,?) ON CONFLICT DO NOTHING`
			} else {
				query = `DELETE FROM member_favorites WHERE account_id=? AND board_id=?`
			}
		case reading.Collection:
			if on {
				query = `INSERT INTO member_collections(account_id,article_id) VALUES(?,?) ON CONFLICT DO NOTHING`
			} else {
				query = `DELETE FROM member_collections WHERE account_id=? AND article_id=?`
			}
		default:
			return identity.ErrUnavailable
		}
		_, err := tx.ExecContext(ctx, query, p.ID, id)
		return err
	})
}

func (c *Catalog) ReadingState(ctx context.Context, p identity.Principal, id int64) (reading.State, error) {
	if err := c.CheckSession(ctx, p); err != nil {
		return reading.State{}, err
	}
	reader := catalogReader{principal: p}
	var state reading.State
	err := c.db.QueryRowContext(ctx, `SELECT coalesce(member_reading.is_read,0),coalesce(member_reading.progress,0)`+readingArticleFrom+`LEFT JOIN member_reading ON member_reading.article_id=articles.id AND member_reading.account_id=:owner WHERE articles.id=:target AND `+readableArticle, reader.arguments(sql.Named("owner", p.ID), sql.Named("target", id))...).Scan(&state.Read, &state.Progress)
	if errors.Is(err, sql.ErrNoRows) {
		err = identity.ErrUnavailable
	}
	return state, err
}

func (c *Catalog) SetRead(ctx context.Context, p identity.Principal, id int64, on bool) error {
	return c.updateReading(ctx, p, id, `INSERT INTO member_reading(account_id,article_id,is_read) VALUES(?,?,?) ON CONFLICT(account_id,article_id) DO UPDATE SET is_read=excluded.is_read`, on)
}
func (c *Catalog) SetProgress(ctx context.Context, p identity.Principal, id int64, progress int) error {
	if progress < 0 || progress > 100 {
		return reading.ErrInvalidProgress
	}
	return c.updateReading(ctx, p, id, `INSERT INTO member_reading(account_id,article_id,progress) VALUES(?,?,?) ON CONFLICT(account_id,article_id) DO UPDATE SET progress=excluded.progress`, progress)
}
func (c *Catalog) updateReading(ctx context.Context, p identity.Principal, id int64, query string, value any) error {
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		if err := readableTarget(ctx, tx, p, reading.Collection, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, query, p.ID, id, value)
		return err
	})
}

var _ reading.Library = (*Catalog)(nil)
