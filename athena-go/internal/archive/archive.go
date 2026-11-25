package archive

import (
	"context"
	"errors"

	"athena-go/internal/article"
	"athena-go/internal/identity"
)

// Folder is a category within one board's archive; ParentID zero is the root.
type Folder struct {
	ID, BoardID, ParentID int64
	Title                 string
}

var ErrNotEmpty = errors.New("精華區分類尚有子分類或文章")

type Reader interface {
	ArchiveFolders(context.Context, int64, int64) ([]Folder, error)
	ArchiveFolder(context.Context, int64, int64) (Folder, error)
	ArchiveItems(context.Context, int64, int64) ([]article.Entry, error)
}
type Manager interface {
	CreateFolder(context.Context, identity.Principal, int64, int64, string) (int64, error)
	RenameFolder(context.Context, identity.Principal, int64, int64, string) error
	RemoveFolder(context.Context, identity.Principal, int64, int64) error
	SetArchivedArticle(context.Context, identity.Principal, int64, int64, int64, bool) error
}
