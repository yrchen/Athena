package board

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"athena-go/internal/archive"
	"athena-go/internal/article"
	"athena-go/internal/identity"
)

var ErrNotFound = errors.New("找不到可用項目")

type Status string

const (
	Active   Status = "active"
	Archived Status = "archived"
)

// Metadata separates mutable presentation from the permanent board ID.
type Metadata struct {
	ID                                 int64
	Name, Title, Category, Description string
	Status                             Status
}

func DefaultName(id int64) string { return fmt.Sprintf("board-%d", id) }

const PageSize = 20
const MaxPage = math.MaxInt64 / PageSize

var ErrInvalidPage = errors.New("頁碼不合法")

type Page struct {
	Entries []article.Entry
	HasNext bool
}

func PageOffset(number int64) (int64, error) {
	if number < 1 || number > MaxPage {
		return 0, ErrInvalidPage
	}
	return (number - 1) * PageSize, nil
}

type Reader interface {
	archive.Reader
	SearchPage(context.Context, Search, int64) (Page, error)
	BoardsPage(context.Context, int64) (Page, error)
	ArticlesPage(context.Context, int64, int64) (Page, error)
	Reactions(context.Context, int64) ([]article.Reaction, error)
	BoardDetails(context.Context, int64) (Metadata, error)
	BoardsByCategory(context.Context, string) ([]Metadata, error)
	Boards(context.Context) ([]article.Entry, error)
	Board(context.Context, int64) (article.Entry, error)
	Articles(context.Context, int64) ([]article.Entry, error)
	Article(context.Context, int64) (article.Article, error)
}
type Catalog interface {
	GuestReader() Reader
	MemberReader(identity.Principal) Reader
}
type Manager interface {
	RemoveModerator(context.Context, identity.Principal, int64, string) error
	UpdateMetadata(context.Context, identity.Principal, int64, Metadata) error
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
	SaveMetadata(context.Context, identity.Principal, int64, Metadata) error
	InsertBoard(context.Context, identity.Principal, string, bool) (int64, error)
	SetModerator(context.Context, identity.Principal, int64, string, bool) error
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
	return s.store.SetModerator(ctx, p, boardID, name, true)
}

func (s Service) RemoveModerator(ctx context.Context, p identity.Principal, boardID int64, name string) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	return s.store.SetModerator(ctx, p, boardID, name, false)
}

func (s Service) UpdateMetadata(ctx context.Context, p identity.Principal, id int64, m Metadata) error {
	if !p.Staff {
		return identity.ErrDenied
	}
	if !article.ValidTitle(m.Name) || !article.ValidTitle(m.Title) ||
		strings.TrimSpace(m.Name) != m.Name ||
		(strings.HasPrefix(m.Name, "board-") && m.Name != DefaultName(id)) ||
		(m.Category != "" && !article.ValidTitle(m.Category)) ||
		!utf8.ValidString(m.Description) || len(m.Description) > article.MaxBodyBytes ||
		(m.Status != Active && m.Status != Archived) {
		return article.ErrInvalidText
	}
	return s.store.SaveMetadata(ctx, p, id, m)
}

var _ Manager = Service{}
