package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"athena-go/internal/identity"
)

const lifecycleSchema = `
ALTER TABLE articles ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0 CHECK(deleted IN (0,1));
ALTER TABLE moderation_log ADD COLUMN action TEXT NOT NULL DEFAULT 'hide' CHECK(action IN ('hide','restore','delete','undelete'));
UPDATE moderation_log SET action = CASE WHEN hidden=1 THEN 'hide' ELSE 'restore' END;
`

func moderationAction(hidden bool) string {
	if hidden {
		return "hide"
	}
	return "restore"
}

func (c *Catalog) SetDeletion(ctx context.Context, p identity.Principal, id int64, deleted bool, reason string) error {
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var previous, hidden bool
		err := tx.QueryRowContext(ctx, `SELECT articles.deleted, articles.hidden FROM articles JOIN board_moderators ON board_moderators.board_id=articles.board_id WHERE articles.id=? AND board_moderators.account_id=?`, id, p.ID).Scan(&previous, &hidden)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrDenied
		}
		if err != nil || previous == deleted {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE articles SET deleted=? WHERE id=?", deleted, id); err != nil {
			return err
		}
		action := "undelete"
		if deleted {
			action = "delete"
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_log(article_id,actor_id,hidden,reason,at,action) VALUES(?,?,?,?,?,?)`, id, p.ID, hidden, reason, time.Now().Unix(), action)
		return err
	})
}
