package board

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalidSearch = errors.New("搜尋欄位或關鍵字不合法")

type Search struct{ Field, Query string }

func (s Search) Validate() (Search, error) {
	s.Query = strings.TrimSpace(s.Query)
	if s.Query == "" || !utf8.ValidString(s.Query) || utf8.RuneCountInString(s.Query) > 120 {
		return Search{}, ErrInvalidSearch
	}
	switch s.Field {
	case "board", "title", "author", "body":
	case "date":
		if _, err := time.Parse("2006-01-02", s.Query); err != nil {
			return Search{}, ErrInvalidSearch
		}
	default:
		return Search{}, ErrInvalidSearch
	}
	return s, nil
}
