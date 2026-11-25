package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/identity"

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

type Catalog struct {
	db *sql.DB
}

func Open(ctx context.Context, file string, demo fs.FS, report func(string, ...any)) (*Catalog, error) {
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
	return &Catalog{db: db}, nil
}

func sqliteFileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

func (catalog *Catalog) Close() error {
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
	migrations := []string{createCatalogSchema, accountSchema, boardSchema, legacySchema, mailSchema, boardMetadataSchema, roleSchema, reactionSchema, lifecycleSchema, readingSchema, archiveSchema, legacyPublicSchema, legacyMemberSchema, legacyPrivateSchema}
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
		id, err := insertBoard(ctx, tx, board.title, board.public)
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

type catalogReader struct {
	db        *sql.DB
	principal identity.Principal
}

func (catalog *Catalog) GuestReader() board.Reader {
	return catalogReader{db: catalog.db}
}

func (catalog *Catalog) MemberReader(p identity.Principal) board.Reader {
	return catalogReader{db: catalog.db, principal: p}
}

const (
	currentMember   = `EXISTS (SELECT 1 FROM accounts WHERE id = :viewer AND generation = :generation AND staff = :staff AND system_admin = :system_admin)`
	readableBoard   = `((:viewer = 0 AND boards.public = 1) OR (:viewer <> 0 AND ` + currentMember + `))`
	readableArticle = readableBoard + ` AND (
 (:staff OR EXISTS (SELECT 1 FROM board_moderators
  WHERE board_id = articles.board_id AND account_id = :viewer))
 OR (articles.hidden = 0 AND articles.deleted = 0 AND NOT EXISTS (
  SELECT 1 FROM articles AS parent WHERE parent.id = articles.reply_to AND (parent.hidden = 1 OR parent.deleted = 1)
 ))
 )`
)

func (reader catalogReader) arguments(args ...any) []any {
	p := reader.principal
	return append(args, sql.Named("viewer", p.ID), sql.Named("generation", p.Generation), sql.Named("staff", p.Staff), sql.Named("system_admin", p.SystemAdmin))
}

const boardEntries = "SELECT id, title FROM boards WHERE " + readableBoard + " ORDER BY id"

func (reader catalogReader) Boards(ctx context.Context) ([]article.Entry, error) {
	return queryEntries(ctx, reader.db, boardEntries, reader.arguments()...)
}
func (reader catalogReader) BoardsPage(ctx context.Context, number int64) (board.Page, error) {
	return reader.entriesPage(ctx, number, boardEntries)
}

func (reader catalogReader) Board(ctx context.Context, id int64) (article.Entry, error) {
	var entry article.Entry
	err := reader.db.QueryRowContext(ctx, "SELECT id, title FROM boards WHERE id = ? AND "+readableBoard,
		reader.arguments(id)...).Scan(&entry.ID, &entry.Title)
	if errors.Is(err, sql.ErrNoRows) {
		err = board.ErrNotFound
	}
	return entry, err
}

const articleEntries = `
SELECT articles.id, articles.title
FROM articles JOIN boards ON boards.id = articles.board_id
LEFT JOIN legacy_articles ON legacy_articles.article_id = articles.id
WHERE boards.id = ? AND articles.archive_only=0 AND ` + readableArticle + `
ORDER BY legacy_articles.position IS NULL, legacy_articles.position, articles.id`

func (reader catalogReader) Articles(ctx context.Context, boardID int64) ([]article.Entry, error) {
	return queryEntries(ctx, reader.db, articleEntries, reader.arguments(boardID)...)
}
func (reader catalogReader) ArticlesPage(ctx context.Context, boardID, number int64) (board.Page, error) {
	return reader.entriesPage(ctx, number, articleEntries, boardID)
}
func (reader catalogReader) entriesPage(ctx context.Context, number int64, query string, args ...any) (board.Page, error) {
	offset, err := board.PageOffset(number)
	if err != nil {
		return board.Page{}, err
	}
	args = append(reader.arguments(args...), sql.Named("page_limit", board.PageSize+1), sql.Named("page_offset", offset))
	entries, err := queryEntries(ctx, reader.db, query+" LIMIT :page_limit OFFSET :page_offset", args...)
	if err != nil {
		return board.Page{}, err
	}
	page := board.Page{Entries: entries, HasNext: len(entries) > board.PageSize}
	if page.HasNext {
		page.Entries = entries[:board.PageSize]
	}
	return page, nil
}

func (reader catalogReader) Article(ctx context.Context, id int64) (article.Article, error) {
	var article article.Article
	err := reader.db.QueryRowContext(ctx, `
SELECT articles.id, articles.reply_to, articles.deleted, articles.hidden, articles.board_id, articles.title, articles.body, articles.author_name, articles.created_at
FROM articles JOIN boards ON boards.id = articles.board_id
WHERE articles.id = ? AND `+readableArticle, reader.arguments(id)...).
		Scan(&article.ID, &article.ReplyTo, &article.Deleted, &article.Hidden, &article.BoardID, &article.Title, &article.Body, &article.Author, &article.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = board.ErrNotFound
	}
	return article, err
}

func queryEntries(ctx context.Context, db *sql.DB, query string, args ...any) ([]article.Entry, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []article.Entry
	for rows.Next() {
		var entry article.Entry
		if err := rows.Scan(&entry.ID, &entry.Title); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
