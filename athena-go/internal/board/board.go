package board

import (
	"context"
	"errors"

	"athena-go/internal/article"
	"athena-go/internal/identity"
)

var ErrNotFound = errors.New("找不到可用項目")

type ReadAccess bool

const (
	GuestAccess  ReadAccess = false
	MemberAccess ReadAccess = true
)

type Reader interface {
	Boards(context.Context) ([]article.Entry, error)
	Board(context.Context, int64) (article.Entry, error)
	Articles(context.Context, int64) ([]article.Entry, error)
	Article(context.Context, int64) (article.Article, error)
}
type Catalog interface {
	Reader(ReadAccess) Reader
	MemberReader(identity.Principal) Reader
}
type Manager interface {
	CreateBoard(context.Context, identity.Principal, string, bool) (int64, error)
	AssignModerator(context.Context, identity.Principal, int64, string) error
}

func ValidateCreation(p identity.Principal, title string) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	if !article.ValidTitle(title) {
		return article.ErrInvalidText
	}
	return nil
}
