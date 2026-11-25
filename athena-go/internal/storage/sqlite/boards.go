package sqlite

import (
	"athena-go/internal/administration"
	"athena-go/internal/article"
	"athena-go/internal/identity"
	"context"
	"database/sql"
	"errors"
	"time"
)

const boardSchema = `
ALTER TABLE articles ADD COLUMN author_id INTEGER REFERENCES accounts(id);
ALTER TABLE articles ADD COLUMN author_name TEXT NOT NULL DEFAULT '';
ALTER TABLE articles ADD COLUMN created_at INTEGER;
ALTER TABLE articles ADD COLUMN reply_to INTEGER REFERENCES articles(id);
CREATE INDEX articles_replies ON articles(reply_to);
CREATE TABLE board_moderators (
    board_id INTEGER NOT NULL REFERENCES boards(id),
    account_id INTEGER NOT NULL REFERENCES accounts(id),
    PRIMARY KEY (board_id, account_id)
);
CREATE TABLE moderation_log (
    id INTEGER PRIMARY KEY,
    article_id INTEGER NOT NULL REFERENCES articles(id),
    actor_id INTEGER NOT NULL REFERENCES accounts(id),
    hidden INTEGER NOT NULL CHECK (hidden IN (0, 1)),
    reason TEXT NOT NULL,
    at INTEGER NOT NULL
);
CREATE INDEX moderation_article ON moderation_log(article_id);
`

func (c *Catalog) CreateBoard(ctx context.Context, p identity.Principal, title string, public bool) (int64, error) {
	if !p.Staff {
		return 0, identity.ErrDenied
	}
	if !article.ValidTitle(title) {
		return 0, article.ErrInvalidText
	}
	var id int64
	err := c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, "INSERT INTO boards(title,public) VALUES (?,?) RETURNING id", title, public).Scan(&id)
	})
	return id, err
}

func (c *Catalog) AssignModerator(ctx context.Context, p identity.Principal, boardID int64, name string) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var memberID int64
		err := tx.QueryRowContext(ctx, `
SELECT accounts.id FROM accounts, boards WHERE accounts.name = ? AND boards.id = ?`, name, boardID).Scan(&memberID)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrUnavailable
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO board_moderators VALUES (?,?)", boardID, memberID)
		return err
	})
}

func (c *Catalog) Post(ctx context.Context, p identity.Principal, boardID, replyTo int64, title, body string) (int64, error) {
	if !article.ValidBody(body) || (replyTo == 0 && !article.ValidTitle(title)) {
		return 0, article.ErrInvalidText
	}
	var id int64
	err := c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var parent sql.NullInt64
		var err error
		if replyTo == 0 {
			err = tx.QueryRowContext(ctx, "SELECT id FROM boards WHERE id = ?", boardID).Scan(&boardID)
		} else {
			err = tx.QueryRowContext(ctx, `
SELECT board_id, title FROM articles WHERE id = ? AND reply_to IS NULL AND hidden = 0`, replyTo).Scan(&boardID, &title)
			title = "Re: " + title
			parent = sql.NullInt64{Int64: replyTo, Valid: true}
		}
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrUnavailable
		}
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `
INSERT INTO articles(board_id,title,body,author_id,author_name,created_at,reply_to)
VALUES (?,?,?,?,?,?,?) RETURNING id`, boardID, title, body, p.ID, p.Name, time.Now().Unix(), parent).Scan(&id)
	})
	return id, err
}

func (c *Catalog) Moderate(ctx context.Context, p identity.Principal, articleID int64, hidden bool, reason string) error {
	if !article.ValidTitle(reason) {
		return article.ErrInvalidText
	}
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var previous bool
		err := tx.QueryRowContext(ctx, `
SELECT articles.hidden FROM articles
JOIN board_moderators ON board_moderators.board_id = articles.board_id
WHERE articles.id = ? AND board_moderators.account_id = ?`, articleID, p.ID).Scan(&previous)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrDenied
		}
		if err != nil || previous == hidden {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE articles SET hidden = ? WHERE id = ?", hidden, articleID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
INSERT INTO moderation_log(article_id,actor_id,hidden,reason,at) VALUES (?,?,?,?,?)`, articleID, p.ID, hidden, reason, time.Now().Unix())
		return err
	})
}

func (c *Catalog) ModerationLog(ctx context.Context, p identity.Principal, articleID int64) ([]administration.ModerationEvent, error) {
	if err := c.checkSession(ctx, c.db, p); err != nil {
		return nil, err
	}
	rows, err := c.db.QueryContext(ctx, `
SELECT accounts.name, log.hidden, log.reason, log.at
FROM moderation_log log JOIN articles ON articles.id = log.article_id
JOIN accounts ON accounts.id = log.actor_id
WHERE log.article_id = ? AND (? OR EXISTS (
	SELECT 1 FROM board_moderators WHERE board_id = articles.board_id AND account_id = ?
))
ORDER BY log.id`, articleID, p.Staff, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []administration.ModerationEvent
	for rows.Next() {
		var event administration.ModerationEvent
		if err := rows.Scan(&event.Actor, &event.Hidden, &event.Reason, &event.At); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
