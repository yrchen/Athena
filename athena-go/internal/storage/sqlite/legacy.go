package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path"

	"athena-go/internal/legacy"
)

const legacySchema = `
CREATE TABLE legacy_boards (
    name TEXT PRIMARY KEY NOT NULL,
    board_id INTEGER NOT NULL UNIQUE REFERENCES boards(id),
    position INTEGER NOT NULL
);
CREATE TABLE legacy_articles (
    board_name TEXT NOT NULL REFERENCES legacy_boards(name),
    filename TEXT NOT NULL,
    article_id INTEGER NOT NULL UNIQUE REFERENCES articles(id),
    position INTEGER NOT NULL,
    source_date TEXT NOT NULL,
    digest BLOB NOT NULL,
    PRIMARY KEY (board_name, filename)
);
`

func (c *Catalog) ImportLegacy(ctx context.Context, directory, format string, selected []string) (legacy.Report, error) {
	var report legacy.Report
	err := c.write(ctx, func(tx *sql.Tx) error {
		var boardID int64
		var scanErr error
		report, scanErr = legacy.ScanWithArchive(directory, format, selected, func(board legacy.Board) error {
			err := tx.QueryRowContext(ctx, "SELECT board_id FROM legacy_boards WHERE name = ?", board.Name).Scan(&boardID)
			if err == nil {
				return importBoardMetadata(ctx, tx, board, boardID, false)
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			boardID, err = insertBoard(ctx, tx, board.Title, true)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO legacy_boards VALUES (?,?,?)", board.Name, boardID, board.Position)
			if err != nil {
				return err
			}
			return importBoardMetadata(ctx, tx, board, boardID, true)
		}, func(boardName string, article legacy.Article, progress *legacy.Report) error {
			var prior []byte
			err := tx.QueryRowContext(ctx, "SELECT digest FROM legacy_articles WHERE board_name = ? AND filename = ?", boardName, article.Filename).Scan(&prior)
			if err == nil {
				progress.Existing++
				if !bytes.Equal(prior, article.Digest[:]) {
					progress.Note(path.Join("boards", boardName, article.Filename), "來源內文已變動，保留先前匯入的文章")
				}
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var id int64
			if err := tx.QueryRowContext(ctx, `
INSERT INTO articles (board_id,title,body,author_name,created_at) VALUES (?,?,?,?,?) RETURNING id`,
				boardID, article.Title, article.Body, article.Author, article.Created).Scan(&id); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO legacy_articles VALUES (?,?,?,?,?,?)",
				boardName, article.Filename, id, article.Position, article.Date, article.Digest[:])
			if err == nil {
				progress.Imported++
			}
			return err
		}, func(name string, folder legacy.ArchiveFolder, report *legacy.Report) error {
			return importArchiveFolder(ctx, tx, name, boardID, folder)
		}, func(name string, item legacy.ArchiveArticle, report *legacy.Report) error {
			return importArchiveArticle(ctx, tx, name, boardID, item, report)
		})
		return scanErr
	})
	if err != nil {
		report.Imported = 0
		report.ArchiveImported = 0
	}
	return report, err
}
