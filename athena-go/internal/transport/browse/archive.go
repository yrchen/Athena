package browse

import (
	"context"
	"errors"

	contentpkg "athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/encoding"
	termutil "athena-go/internal/terminal"
)

func (s *session) loadArchive(ctx context.Context, folder int64) error {
	boardID := s.currentBoard().ID
	title := s.currentBoard().Title
	parent := int64(0)
	if folder != 0 {
		f, err := s.reader.ArchiveFolder(ctx, boardID, folder)
		if errors.Is(err, board.ErrNotFound) {
			s.archiveIndex = 0
			return s.loadArchive(ctx, 0)
		}
		if err != nil {
			return err
		}
		title = f.Title
		parent = f.ParentID
	}
	folders, err := s.reader.ArchiveFolders(ctx, boardID, folder)
	if folder != 0 && errors.Is(err, board.ErrNotFound) {
		s.archiveIndex = 0
		return s.loadArchive(ctx, 0)
	}
	if err != nil {
		return err
	}
	var entries []contentpkg.Entry
	for _, f := range folders {
		entries = append(entries, contentpkg.Entry{ID: f.ID, Title: "[分類] " + f.Title})
	}
	if folder != 0 {
		articles, err := s.reader.ArchiveItems(ctx, boardID, folder)
		if errors.Is(err, board.ErrNotFound) {
			s.archiveIndex = 0
			return s.loadArchive(ctx, 0)
		}
		if err != nil {
			return err
		}
		entries = append(entries, articles...)
	}
	if s.big5 {
		title = encoding.PrepareBig5(title, "精華區分類", s.report)
	}
	s.archiveTitle = title
	s.archiveFolder = folder
	s.archiveParent = parent
	s.archiveFolders = len(folders)
	s.archiveEntries = s.listTitles(entries, "精華區")
	s.archiveIndex = min(s.archiveIndex, max(0, len(entries)-1))
	s.level = 5
	return nil
}
func (s *session) navigateArchive(ctx context.Context, key termutil.Key) error {
	switch key {
	case termutil.KeyBack:
		if s.archiveFolder == 0 {
			s.level = 1
			return s.loadArticles(ctx)
		}
		s.archiveIndex = 0
		return s.loadArchive(ctx, s.archiveParent)
	case termutil.KeyOpen:
		if len(s.archiveEntries) == 0 {
			return nil
		}
		entry := s.archiveEntries[s.archiveIndex]
		if s.archiveIndex < s.archiveFolders {
			s.archiveIndex = 0
			return s.loadArchive(ctx, entry.ID)
		}
		s.archiveArticle = true
		s.articleID = entry.ID
		s.page = 0
		s.level = 2
	default:
		s.archiveIndex = move(s.archiveIndex, len(s.archiveEntries), key, s.rows())
	}
	return nil
}
