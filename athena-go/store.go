package main

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

const createCatalogSchema = `
CREATE TABLE boards (
    id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    public INTEGER NOT NULL CHECK (public IN (0, 1))
);
CREATE TABLE articles (
    id INTEGER PRIMARY KEY,
    board_id INTEGER NOT NULL REFERENCES boards(id),
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1))
);
CREATE INDEX articles_board ON articles(board_id, id);
`

type catalog struct {
	db *sql.DB
}

func openCatalog(ctx context.Context, file string, demo fs.FS, report func(string, ...any)) (*catalog, error) {
	dsn := ":memory:"
	if file != "" {
		path, err := filepath.Abs(file)
		if err != nil {
			return nil, err
		}
		database, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, err
		}
		if err := database.Close(); err != nil {
			return nil, err
		}
		dsn = sqliteFileURI(path)
	}
	db, err := sql.Open("sqlite3", dsn+"?_foreign_keys=on&_busy_timeout=5000&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // Keep :memory: on the same connection and serialize SQLite access.
	if err := migrateCatalog(ctx, db, demo, report); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化看板資料庫: %w", err)
	}
	return &catalog{db: db}, nil
}

func sqliteFileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

func (catalog *catalog) Close() error {
	return catalog.db.Close()
}

func migrateCatalog(ctx context.Context, db *sql.DB, demo fs.FS, report func(string, ...any)) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	migrations := []string{createCatalogSchema, accountSchema, boardSchema, legacySchema, mailSchema}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("此程式不支援資料庫版本 %d", version)
	}
	for next := version; next < len(migrations); next++ {
		if _, err := tx.ExecContext(ctx, migrations[next]); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", next+1)); err != nil {
			return err
		}
	}
	if version == 0 && demo != nil {
		if err := seedCatalog(ctx, tx, demo, report); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func seedCatalog(ctx context.Context, tx *sql.Tx, demo fs.FS, report func(string, ...any)) error {
	boards, err := loadDemoBoards(demo, report)
	if err != nil {
		return err
	}
	for _, board := range boards {
		result, err := tx.ExecContext(ctx, "INSERT INTO boards(title, public) VALUES (?, ?)", board.title, board.public)
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		for _, article := range board.articles {
			if _, err := tx.ExecContext(ctx, "INSERT INTO articles(board_id, title, body, hidden) VALUES (?, ?, ?, ?)",
				id, article.title, article.body, article.hidden); err != nil {
				return err
			}
		}
	}
	return nil
}

type readAccess bool

const (
	guestAccess  readAccess = false
	memberAccess readAccess = true
)

type catalogReader struct {
	db       *sql.DB
	access   readAccess
	viewerID int64
	staff    bool
}

func (catalog *catalog) reader(access readAccess) catalogReader {
	return catalogReader{db: catalog.db, access: access}
}

func (catalog *catalog) memberReader(p principal) catalogReader {
	return catalogReader{db: catalog.db, access: memberAccess, viewerID: p.id, staff: p.staff}
}

type catalogEntry struct {
	id    int64
	title string
}

type catalogArticle struct {
	boardID   int64
	title     string
	body      string
	author    string
	createdAt sql.NullInt64
}

const (
	readableBoard   = "(boards.public = 1 OR :member)"
	readableArticle = readableBoard + ` AND (
	(:staff OR EXISTS (SELECT 1 FROM board_moderators
		WHERE board_id = articles.board_id AND account_id = :viewer))
	OR (articles.hidden = 0 AND NOT EXISTS (
		SELECT 1 FROM articles AS parent WHERE parent.id = articles.reply_to AND parent.hidden = 1
	))
)`
)

func (reader catalogReader) boards(ctx context.Context) ([]catalogEntry, error) {
	return queryEntries(ctx, reader.db, "SELECT id, title FROM boards WHERE "+readableBoard+" ORDER BY id", reader.access)
}

func (reader catalogReader) board(ctx context.Context, id int64) (catalogEntry, error) {
	var entry catalogEntry
	err := reader.db.QueryRowContext(ctx, "SELECT id, title FROM boards WHERE id = ? AND "+readableBoard,
		id, sql.Named("member", reader.access)).Scan(&entry.id, &entry.title)
	return entry, err
}

func (reader catalogReader) articles(ctx context.Context, boardID int64) ([]catalogEntry, error) {
	return queryEntries(ctx, reader.db, `
SELECT articles.id, articles.title
FROM articles JOIN boards ON boards.id = articles.board_id
LEFT JOIN legacy_articles ON legacy_articles.article_id = articles.id
WHERE boards.id = ? AND `+readableArticle+`
ORDER BY legacy_articles.position IS NULL, legacy_articles.position, articles.id`, boardID, sql.Named("member", reader.access), sql.Named("staff", reader.staff), sql.Named("viewer", reader.viewerID))
}

func (reader catalogReader) article(ctx context.Context, id int64) (catalogArticle, error) {
	var article catalogArticle
	err := reader.db.QueryRowContext(ctx, `
SELECT articles.board_id, articles.title, articles.body, articles.author_name, articles.created_at
FROM articles JOIN boards ON boards.id = articles.board_id
WHERE articles.id = ? AND `+readableArticle, id, sql.Named("member", reader.access), sql.Named("staff", reader.staff), sql.Named("viewer", reader.viewerID)).
		Scan(&article.boardID, &article.title, &article.body, &article.author, &article.createdAt)
	return article, err
}

func queryEntries(ctx context.Context, db *sql.DB, query string, args ...any) ([]catalogEntry, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []catalogEntry
	for rows.Next() {
		var entry catalogEntry
		if err := rows.Scan(&entry.id, &entry.title); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
