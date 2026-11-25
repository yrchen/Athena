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

func validateCreation(p identity.Principal, title string) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	if !article.ValidTitle(title) {
		return article.ErrInvalidText
	}
	return nil
}

type Repository interface {
	InsertBoard(context.Context, identity.Principal, string, bool) (int64, error)
	AddModerator(context.Context, identity.Principal, int64, string) error
}
type Service struct{ store Repository }

func New(store Repository) Service { return Service{store: store} }
func (s Service) CreateBoard(ctx context.Context, p identity.Principal, title string, public bool) (int64, error) {
	if err := validateCreation(p, title); err != nil {
		return 0, err
	}
	return s.store.InsertBoard(ctx, p, title, public)
}
func (s Service) AssignModerator(ctx context.Context, p identity.Principal, boardID int64, name string) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	return s.store.AddModerator(ctx, p, boardID, name)
}

var _ Manager = Service{}
