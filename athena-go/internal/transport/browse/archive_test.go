package browse

import (
	"context"
	"testing"

	"athena-go/internal/archive"
	"athena-go/internal/article"
	"athena-go/internal/board"
)

type removedArchive struct {
	board.Reader
	duringItems bool
}

func (r removedArchive) ArchiveFolder(context.Context, int64, int64) (archive.Folder, error) {
	return archive.Folder{ID: 2, BoardID: 1, Title: "合成分類"}, nil
}
func (r removedArchive) ArchiveFolders(_ context.Context, _ int64, folder int64) ([]archive.Folder, error) {
	if folder != 0 && !r.duringItems {
		return nil, board.ErrNotFound
	}
	return nil, nil
}
func (r removedArchive) ArchiveItems(context.Context, int64, int64) ([]article.Entry, error) {
	return nil, board.ErrNotFound
}

func TestRemovedEmptyArchiveReturnsToRoot(t *testing.T) {
	for _, duringItems := range []bool{false, true} {
		s := session{reader: removedArchive{duringItems: duringItems}, boards: []article.Entry{{ID: 1, Title: "合成看板"}}, level: 5}
		if err := s.loadArchive(t.Context(), 2); err != nil {
			t.Fatal(err)
		}
		if s.level != 5 || s.archiveFolder != 0 {
			t.Fatalf("did not return to root: %d %d", s.level, s.archiveFolder)
		}
	}
}
