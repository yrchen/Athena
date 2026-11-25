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
	BoardID   int64
	Title     string
	Body      string
	Author    string
	CreatedAt *int64
}
type Writer interface {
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

func ValidatePost(replyTo int64, title, body string) error {
	if !ValidBody(body) || (replyTo == 0 && !ValidTitle(title)) {
		return ErrInvalidText
	}
	return nil
}
