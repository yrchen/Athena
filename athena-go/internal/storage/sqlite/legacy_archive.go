package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	"athena-go/internal/board"
	"athena-go/internal/legacy"
)

const legacyPublicSchema = `
ALTER TABLE articles ADD COLUMN archive_only INTEGER NOT NULL DEFAULT 0 CHECK(archive_only IN (0,1));
CREATE TABLE legacy_board_metadata (
 board_name TEXT PRIMARY KEY REFERENCES legacy_boards(name),
 raw_title TEXT NOT NULL,
 category TEXT NOT NULL,
 description TEXT NOT NULL,
 flags INTEGER NOT NULL,
 max_posts INTEGER NOT NULL,
 max_age INTEGER NOT NULL
);
CREATE TABLE legacy_archive_folders (
 board_name TEXT NOT NULL REFERENCES legacy_boards(name),
 source TEXT NOT NULL,
 folder_id INTEGER NOT NULL UNIQUE REFERENCES archive_folders(id) ON DELETE CASCADE,
 PRIMARY KEY(board_name,source)
);
CREATE TABLE legacy_archive_items (
 board_name TEXT NOT NULL REFERENCES legacy_boards(name),
 source TEXT NOT NULL,
 folder_id INTEGER REFERENCES archive_folders(id) ON DELETE SET NULL,
 article_id INTEGER NOT NULL REFERENCES articles(id),
 digest BLOB NOT NULL,
 PRIMARY KEY(board_name,source)
);`

func importBoardMetadata(ctx context.Context, tx *sql.Tx, source legacy.Board, id int64, created bool) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO legacy_board_metadata VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`, source.Name, source.RawTitle, source.Category, source.Description, source.Flags, source.MaxPosts, source.MaxAge)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	if !created {
		// Earlier imports have a generated name and an unparsed title; preserve local edits.
		var currentName, title, category, description string
		if err := tx.QueryRowContext(ctx, `SELECT name,title,category,description FROM boards WHERE id=?`, id).Scan(&currentName, &title, &category, &description); err != nil {
			return err
		}
		if currentName != board.DefaultName(id) || title != source.RawTitle || category != "" || description != "" {
			return nil
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE boards SET title=?,category=?,description=?,name=CASE WHEN EXISTS(SELECT 1 FROM boards WHERE name=? AND id<>?) THEN name ELSE ? END WHERE id=?`, source.Title, source.Category, source.Description, source.Name, id, source.Name, id)
	return err
}
func importArchiveFolder(ctx context.Context, tx *sql.Tx, boardName string, boardID int64, folder legacy.ArchiveFolder) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT folder_id FROM legacy_archive_folders WHERE board_name=? AND source=?`, boardName, folder.Source).Scan(&id)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var parent sql.NullInt64
	if folder.Parent != "" {
		if err := tx.QueryRowContext(ctx, `SELECT folder_id FROM legacy_archive_folders WHERE board_name=? AND source=?`, boardName, folder.Parent).Scan(&parent); err != nil {
			return err
		}
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO archive_folders(board_id,parent_id,title) VALUES(?,?,?) RETURNING id`, boardID, parent, folder.Title).Scan(&id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO legacy_archive_folders VALUES(?,?,?)`, boardName, folder.Source, id)
	return err
}
func importArchiveArticle(ctx context.Context, tx *sql.Tx, boardName string, boardID int64, item legacy.ArchiveArticle, report *legacy.Report) error {
	var prior []byte
	var priorFolder sql.NullInt64
	var priorArticle int64
	err := tx.QueryRowContext(ctx, `SELECT digest,folder_id,article_id FROM legacy_archive_items WHERE board_name=? AND source=?`, boardName, item.Source).Scan(&prior, &priorFolder, &priorArticle)
	if err == nil {
		report.ArchiveExisting++
		if !bytes.Equal(prior, item.Article.Digest[:]) {
			report.Note(item.Source, "來源內文已變動，保留先前收錄")
		}
		if !priorFolder.Valid {
			var folder int64
			if err := tx.QueryRowContext(ctx, `SELECT folder_id FROM legacy_archive_folders WHERE board_name=? AND source=?`, boardName, item.Folder).Scan(&folder); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO archive_entries(folder_id,article_id) VALUES(?,?) ON CONFLICT DO NOTHING`, folder, priorArticle); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE legacy_archive_items SET folder_id=? WHERE board_name=? AND source=?`, folder, boardName, item.Source)
			return err
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var folder int64
	if err := tx.QueryRowContext(ctx, `SELECT folder_id FROM legacy_archive_folders WHERE board_name=? AND source=?`, boardName, item.Folder).Scan(&folder); err != nil {
		return err
	}
	source := item.Article
	rows, err := tx.QueryContext(ctx, `SELECT legacy_articles.article_id FROM legacy_articles JOIN articles ON articles.id=legacy_articles.article_id WHERE legacy_articles.board_name=? AND legacy_articles.digest=? AND articles.author_name=? LIMIT 2`, boardName, source.Digest[:], source.Author)
	if err != nil {
		return err
	}
	var matches []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		matches = append(matches, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var id int64
	if len(matches) == 1 {
		id = matches[0]
	} else {
		if len(matches) > 1 {
			report.Note(item.Source, "來源對照不唯一，保留為獨立精華文章")
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO articles(board_id,title,body,author_name,created_at,archive_only) VALUES(?,?,?,?,?,1) RETURNING id`, boardID, source.Title, source.Body, source.Author, source.Created).Scan(&id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO archive_entries(folder_id,article_id) VALUES(?,?) ON CONFLICT DO NOTHING`, folder, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO legacy_archive_items VALUES(?,?,?,?,?)`, boardName, item.Source, folder, id, source.Digest[:]); err != nil {
		return err
	}
	report.ArchiveImported++
	return nil
}
