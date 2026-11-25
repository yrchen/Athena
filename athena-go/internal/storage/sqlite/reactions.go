package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"athena-go/internal/article"
	"athena-go/internal/identity"
)

const reactionSchema = `
CREATE TABLE article_reactions (
 id INTEGER PRIMARY KEY,
 article_id INTEGER NOT NULL REFERENCES articles(id),
 author_id INTEGER NOT NULL REFERENCES accounts(id),
 kind TEXT NOT NULL CHECK(kind IN ('push','boo','comment')),
 body TEXT NOT NULL,
 created_at INTEGER NOT NULL
);
CREATE INDEX article_reactions_article ON article_reactions(article_id,id);
`

func (c *Catalog) AppendReaction(ctx context.Context, p identity.Principal, id int64, kind article.Evaluation, body string) (int64, error) {
	var reactionID int64
	err := c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		reader := catalogReader{principal: p}
		var target int64
		err := tx.QueryRowContext(ctx, `SELECT articles.id FROM articles JOIN boards ON boards.id=articles.board_id WHERE articles.id=? AND articles.deleted=0 AND `+readableArticle, reader.arguments(id)...).Scan(&target)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrUnavailable
		}
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `INSERT INTO article_reactions(article_id,author_id,kind,body,created_at) VALUES(?,?,?,?,?) RETURNING id`, target, p.ID, kind, body, time.Now().Unix()).Scan(&reactionID)
	})
	return reactionID, err
}

func (reader catalogReader) Reactions(ctx context.Context, id int64) ([]article.Reaction, error) {
	if _, err := reader.Article(ctx, id); err != nil {
		return nil, err
	}
	rows, err := reader.db.QueryContext(ctx, `SELECT article_reactions.id,article_reactions.article_id,accounts.name,kind,article_reactions.body,article_reactions.created_at
 FROM article_reactions JOIN accounts ON accounts.id=article_reactions.author_id JOIN articles ON articles.id=article_reactions.article_id JOIN boards ON boards.id=articles.board_id
 WHERE articles.id=? AND `+readableArticle+` ORDER BY article_reactions.id`, reader.arguments(id)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []article.Reaction
	for rows.Next() {
		var m article.Reaction
		if err := rows.Scan(&m.ID, &m.ArticleID, &m.Author, &m.Kind, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
