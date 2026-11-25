package article

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"athena-go/internal/identity"
)

type Entry struct {
	ID    int64
	Title string
}
type Article struct {
	ID        int64
	ReplyTo   *int64
	Deleted   bool
	Hidden    bool
	BoardID   int64
	Title     string
	Body      string
	Author    string
	CreatedAt *int64
}
type Evaluation string

const (
	Push    Evaluation = "push"
	Boo     Evaluation = "boo"
	Comment Evaluation = "comment"
)

type Reaction struct {
	ID, ArticleID int64
	Author        string
	Kind          Evaluation
	Body          string
	CreatedAt     int64
}
type Writer interface {
	React(context.Context, identity.Principal, int64, Evaluation, string) (int64, error)
	Post(context.Context, identity.Principal, int64, int64, string, string) (int64, error)
}

const MaxBodyBytes = 16 * 1024

var ErrInvalidText = errors.New("文字欄位為空白或超過長度限制")

func ValidTitle(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= 120
}

func ValidBody(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.ValidString(text) && len(text) <= MaxBodyBytes
}

func PlainText(text string) string {
	return strings.Map(func(char rune) rune {
		if char == '\n' || unicode.IsPrint(char) {
			return char
		}
		return -1
	}, text)
}

func (article Article) Byline() string {
	author := PlainText(article.Author)
	if article.CreatedAt != nil {
		if author != "" {
			author += " · "
		}
		author += time.Unix(*article.CreatedAt, 0).UTC().Format("2006-01-02 15:04 UTC")
	}
	return author
}

func validatePost(replyTo int64, title, body string) error {
	if !ValidBody(body) || (replyTo == 0 && !ValidTitle(title)) {
		return ErrInvalidText
	}
	return nil
}

type Repository interface {
	AppendReaction(context.Context, identity.Principal, int64, Evaluation, string) (int64, error)
	AppendArticle(context.Context, identity.Principal, int64, int64, string, string) (int64, error)
}
type Service struct{ store Repository }

func New(store Repository) Service { return Service{store: store} }
func (s Service) Post(ctx context.Context, p identity.Principal, boardID, replyTo int64, title, body string) (int64, error) {
	if err := validatePost(replyTo, title, body); err != nil {
		return 0, err
	}
	return s.store.AppendArticle(ctx, p, boardID, replyTo, title, body)
}
func (s Service) React(ctx context.Context, p identity.Principal, id int64, kind Evaluation, body string) (int64, error) {
	if (kind != Push && kind != Boo && kind != Comment) || !ValidTitle(body) {
		return 0, ErrInvalidText
	}
	return s.store.AppendReaction(ctx, p, id, kind, body)
}
func ReplyTitle(title string) string { return "Re: " + title }

var _ Writer = Service{}
