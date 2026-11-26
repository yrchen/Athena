package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"athena-go/internal/administration"
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/identity"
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

func (c *Catalog) InsertBoard(ctx context.Context, p identity.Principal, title string, public bool) (int64, error) {
	if !p.Staff {
		return 0, identity.ErrDenied
	}
	var id int64
	err := c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var err error
		id, err = insertBoard(ctx, tx, title, public)
		return err
	})
	return id, err
}

func (c *Catalog) SetModerator(ctx context.Context, p identity.Principal, boardID int64, name string, enabled bool) error {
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
		if enabled {
			_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO board_moderators VALUES (?,?)", boardID, memberID)
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM board_moderators WHERE board_id=? AND account_id=?", boardID, memberID)
		}
		return err
	})
}

func (c *Catalog) AppendArticle(ctx context.Context, p identity.Principal, boardID, replyTo int64, title, body string) (int64, error) {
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
SELECT board_id, title FROM articles WHERE id = ? AND reply_to IS NULL AND hidden = 0 AND deleted = 0`, replyTo).Scan(&boardID, &title)
			title = article.ReplyTitle(title)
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

func (c *Catalog) SetModeration(ctx context.Context, p identity.Principal, articleID int64, hidden bool, reason string) error {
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
INSERT INTO moderation_log(article_id,actor_id,hidden,reason,at,action) VALUES (?,?,?,?,?,?)`, articleID, p.ID, hidden, reason, time.Now().Unix(), moderationAction(hidden))
		return err
	})
}

func (c *Catalog) ModerationLog(ctx context.Context, p identity.Principal, articleID int64) ([]administration.ModerationEvent, error) {
	if err := c.checkSession(ctx, c.db, p); err != nil {
		return nil, err
	}
	rows, err := c.db.QueryContext(ctx, `
SELECT accounts.name, log.hidden, log.reason, log.at, log.action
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
		if err := rows.Scan(&event.Actor, &event.Hidden, &event.Reason, &event.At, &event.Action); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

const boardMetadataSchema = `
ALTER TABLE boards ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE boards ADD COLUMN category TEXT NOT NULL DEFAULT '';
ALTER TABLE boards ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE boards ADD COLUMN status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived'));
UPDATE boards SET name = 'board-' || id;
CREATE UNIQUE INDEX boards_name ON boards(name);
CREATE INDEX boards_category ON boards(category,id);
`

func insertBoard(ctx context.Context, tx *sql.Tx, title string, public bool) (int64, error) {
	var id int64
	if err := tx.QueryRowContext(ctx, "INSERT INTO boards(title,public) VALUES (?,?) RETURNING id", title, public).Scan(&id); err != nil {
		return 0, err
	}
	_, err := tx.ExecContext(ctx, "UPDATE boards SET name = ? WHERE id = ?", board.DefaultName(id), id)
	return id, err
}

func (c *Catalog) SaveMetadata(ctx context.Context, p identity.Principal, id int64, m board.Metadata) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE boards SET name=?,title=?,category=?,description=?,status=? WHERE id=?", m.Name, m.Title, m.Category, m.Description, m.Status, id)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return board.ErrNotFound
		}
		return nil
	})
}

func (reader catalogReader) BoardDetails(ctx context.Context, id int64) (board.Metadata, error) {
	var m board.Metadata
	err := reader.db.QueryRowContext(ctx, "SELECT id,name,title,category,description,status FROM boards WHERE id = ? AND "+readableBoard, reader.arguments(id)...).Scan(&m.ID, &m.Name, &m.Title, &m.Category, &m.Description, &m.Status)
	if errors.Is(err, sql.ErrNoRows) {
		err = board.ErrNotFound
	}
	return m, err
}

func (reader catalogReader) BoardsByCategory(ctx context.Context, category string) ([]board.Metadata, error) {
	rows, err := reader.db.QueryContext(ctx, "SELECT id,name,title,category,description,status FROM boards WHERE category = ? AND "+readableBoard+" ORDER BY id", reader.arguments(category)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []board.Metadata
	for rows.Next() {
		var m board.Metadata
		if err := rows.Scan(&m.ID, &m.Name, &m.Title, &m.Category, &m.Description, &m.Status); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

// CanModerate reports the same board assignment required by lifecycle writes.
func (c *Catalog) CanModerate(ctx context.Context, p identity.Principal, boardID int64) (bool, error) {
	if err := c.checkSession(ctx, c.db, p); err != nil {
		return false, err
	}
	var can bool
	err := c.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM board_moderators WHERE board_id=? AND account_id=?)`, boardID, p.ID).Scan(&can)
	return can, err
}
