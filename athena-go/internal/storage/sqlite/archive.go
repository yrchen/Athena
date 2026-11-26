package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"athena-go/internal/archive"
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/identity"
)

const archiveSchema = `
CREATE TABLE archive_folders (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 board_id INTEGER NOT NULL REFERENCES boards(id),
 parent_id INTEGER,
 title TEXT NOT NULL,
 UNIQUE(board_id,id),
 FOREIGN KEY(board_id,parent_id) REFERENCES archive_folders(board_id,id)
);
CREATE INDEX archive_tree ON archive_folders(board_id,parent_id,id);
CREATE TABLE archive_entries (
 folder_id INTEGER NOT NULL REFERENCES archive_folders(id),
 article_id INTEGER NOT NULL REFERENCES articles(id),
 PRIMARY KEY(folder_id,article_id)
);`

func (reader catalogReader) ArchiveFolder(ctx context.Context, boardID, id int64) (archive.Folder, error) {
	var folder archive.Folder
	err := reader.db.QueryRowContext(ctx, `SELECT archive_folders.id,archive_folders.board_id,coalesce(parent_id,0),archive_folders.title FROM archive_folders JOIN boards ON boards.id=archive_folders.board_id WHERE archive_folders.id=? AND boards.id=? AND `+readableBoard, reader.arguments(id, boardID)...).Scan(&folder.ID, &folder.BoardID, &folder.ParentID, &folder.Title)
	if errors.Is(err, sql.ErrNoRows) {
		err = board.ErrNotFound
	}
	return folder, err
}
func (reader catalogReader) ArchiveFolders(ctx context.Context, boardID, parent int64) ([]archive.Folder, error) {
	if parent == 0 {
		if _, err := reader.Board(ctx, boardID); err != nil {
			return nil, err
		}
	} else if _, err := reader.ArchiveFolder(ctx, boardID, parent); err != nil {
		return nil, err
	}
	rows, err := reader.db.QueryContext(ctx, `SELECT archive_folders.id,archive_folders.board_id,coalesce(parent_id,0),archive_folders.title FROM archive_folders JOIN boards ON boards.id=archive_folders.board_id WHERE boards.id=? AND coalesce(parent_id,0)=? AND `+readableBoard+` ORDER BY archive_folders.id`, reader.arguments(boardID, parent)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var folders []archive.Folder
	for rows.Next() {
		var f archive.Folder
		if err := rows.Scan(&f.ID, &f.BoardID, &f.ParentID, &f.Title); err != nil {
			return nil, err
		}
		folders = append(folders, f)
	}
	return folders, rows.Err()
}
func (reader catalogReader) ArchiveItems(ctx context.Context, boardID, folder int64) ([]article.Entry, error) {
	if _, err := reader.ArchiveFolder(ctx, boardID, folder); err != nil {
		return nil, err
	}
	return queryEntries(ctx, reader.db, `SELECT articles.id,articles.title FROM articles JOIN boards ON boards.id=articles.board_id JOIN archive_entries ON archive_entries.article_id=articles.id JOIN archive_folders ON archive_folders.id=archive_entries.folder_id WHERE archive_folders.id=? AND archive_folders.board_id=boards.id AND boards.id=? AND `+readableArticle+` ORDER BY articles.id`, reader.arguments(folder, boardID)...)
}

func (c *Catalog) archiveWrite(ctx context.Context, p identity.Principal, boardID int64, apply func(*sql.Tx) error) error {
	return c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		var can bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM board_moderators WHERE board_id=? AND account_id=?)`, boardID, p.ID).Scan(&can); err != nil {
			return err
		}
		if !can {
			return identity.ErrDenied
		}
		return apply(tx)
	})
}
func archiveFolderExists(ctx context.Context, tx *sql.Tx, boardID, folder int64) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM archive_folders WHERE board_id=? AND id=?`, boardID, folder).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = identity.ErrUnavailable
	}
	return err
}
func (c *Catalog) CreateFolder(ctx context.Context, p identity.Principal, boardID, parent int64, title string) (int64, error) {
	if !article.ValidTitle(title) {
		return 0, article.ErrInvalidText
	}
	var id int64
	err := c.archiveWrite(ctx, p, boardID, func(tx *sql.Tx) error {
		var parentID sql.NullInt64
		if parent != 0 {
			if err := archiveFolderExists(ctx, tx, boardID, parent); err != nil {
				return err
			}
			parentID = sql.NullInt64{Int64: parent, Valid: true}
		}
		return tx.QueryRowContext(ctx, `INSERT INTO archive_folders(board_id,parent_id,title) VALUES(?,?,?) RETURNING id`, boardID, parentID, title).Scan(&id)
	})
	return id, err
}
func (c *Catalog) RenameFolder(ctx context.Context, p identity.Principal, boardID, folder int64, title string) error {
	if !article.ValidTitle(title) {
		return article.ErrInvalidText
	}
	return c.archiveWrite(ctx, p, boardID, func(tx *sql.Tx) error {
		if err := archiveFolderExists(ctx, tx, boardID, folder); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE archive_folders SET title=? WHERE id=? AND board_id=?`, title, folder, boardID)
		return err
	})
}
func (c *Catalog) RemoveFolder(ctx context.Context, p identity.Principal, boardID, folder int64) error {
	return c.archiveWrite(ctx, p, boardID, func(tx *sql.Tx) error {
		if err := archiveFolderExists(ctx, tx, boardID, folder); err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM archive_folders WHERE parent_id=?) OR EXISTS(SELECT 1 FROM archive_entries WHERE folder_id=?)`, folder, folder).Scan(&used); err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM archive_folders WHERE id=? AND board_id=?`, folder, boardID)
		return err
	})
}
func (c *Catalog) SetArchivedArticle(ctx context.Context, p identity.Principal, boardID, folder, id int64, on bool) error {
	return c.archiveWrite(ctx, p, boardID, func(tx *sql.Tx) error {
		if err := archiveFolderExists(ctx, tx, boardID, folder); err != nil {
			return err
		}
		if !on {
			_, err := tx.ExecContext(ctx, `DELETE FROM archive_entries WHERE folder_id=? AND article_id=?`, folder, id)
			return err
		}
		var target int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM articles WHERE id=? AND board_id=? AND hidden=0 AND deleted=0`, id, boardID).Scan(&target)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrUnavailable
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO archive_entries(folder_id,article_id) VALUES(?,?) ON CONFLICT DO NOTHING`, folder, target)
		return err
	})
}

var _ archive.Manager = (*Catalog)(nil)
var _ archive.Reader = catalogReader{}
