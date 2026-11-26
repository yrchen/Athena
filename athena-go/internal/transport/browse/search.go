package browse

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	contentpkg "athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/encoding"
	termutil "athena-go/internal/terminal"
)

func (s *session) currentBoard() contentpkg.Entry {
	if s.searchBoard != nil {
		return *s.searchBoard
	}
	return s.boards[s.boardIndex]
}

func (s *session) startSearch(ctx context.Context) error {
	if err := s.write(clearScreen + "1 看板 2 標題 3 作者 4 內文 5 日期（UTC）\n欄位："); err != nil {
		return err
	}
	choice, err := s.readSearchLine()
	if errors.Is(err, board.ErrInvalidSearch) {
		s.searchMessage = "搜尋條件不合法。"
		return nil
	}
	if err != nil {
		return err
	}
	fields := map[string]string{"1": "board", "2": "title", "3": "author", "4": "body", "5": "date"}
	field, ok := fields[choice]
	if !ok {
		return nil
	}
	if err := s.write("關鍵字："); err != nil {
		return err
	}
	query, err := s.readSearchLine()
	if errors.Is(err, board.ErrInvalidSearch) {
		s.searchMessage = "搜尋條件不合法。"
		return nil
	}
	if err != nil {
		return err
	}
	search, err := (board.Search{Field: field, Query: query}).Validate()
	if errors.Is(err, board.ErrInvalidSearch) {
		s.searchMessage = "搜尋條件不合法。"
		return nil
	}
	if err != nil {
		return err
	}
	s.search = search
	s.searchIndex = 0
	return s.loadSearch(ctx, 1)
}

func (s *session) loadSearch(ctx context.Context, number int64) error {
	page, err := s.reader.SearchPage(ctx, s.search, number)
	if err != nil {
		return err
	}
	s.searchNumber = number
	s.searchNext = page.HasNext
	s.searchResults = s.listTitles(page.Entries, "搜尋")
	s.searchIndex = min(s.searchIndex, max(0, len(s.searchResults)-1))
	s.level = 4
	return nil
}

func (s *session) navigateSearch(ctx context.Context, key termutil.Key) error {
	switch key {
	case termutil.KeyBack:
		s.level = 0
	case termutil.KeySearch:
		return s.startSearch(ctx)
	case termutil.KeySearchNext:
		if s.searchNext {
			s.searchIndex = 0
			return s.loadSearch(ctx, s.searchNumber+1)
		}
	case termutil.KeySearchPrev:
		if s.searchNumber > 1 {
			s.searchIndex = 0
			return s.loadSearch(ctx, s.searchNumber-1)
		}
	case termutil.KeyOpen:
		if len(s.searchResults) == 0 {
			return nil
		}
		entry := s.searchResults[s.searchIndex]
		if s.search.Field == "board" {
			s.searchBoard = &entry
			s.articleIndex = 0
			if err := s.loadArticles(ctx); err != nil {
				return err
			}
			s.level = 1
		} else {
			s.articleID = entry.ID
			s.page = 0
			s.searchArticle = true
			s.level = 2
		}
	default:
		s.searchIndex = move(s.searchIndex, len(s.searchResults), key, s.rows())
	}
	return nil
}

func (s *session) readSearchLine() (string, error) {
	var text []rune
	var pending []byte
	excess := 0
	for {
		b, err := s.readByte()
		if err != nil {
			return "", err
		}
		switch b {
		case '\n':
			if excess > 0 {
				if err := s.write("\n"); err != nil {
					return "", err
				}
				return "", board.ErrInvalidSearch
			}
			if len(pending) > 0 {
				return "", s.write("\n")
			}
			return strings.TrimSpace(string(text)), s.write("\n")
		case 3:
			return "", s.write("\n")
		case 8, 127:
			if len(pending) > 0 {
				pending = nil
				continue
			}
			if excess > 0 {
				excess--
				continue
			}
			if len(text) > 0 {
				width := termutil.RuneColumns(text[len(text)-1])
				text = text[:len(text)-1]
				if err := s.write(strings.Repeat("\b", width) + strings.Repeat(" ", width) + strings.Repeat("\b", width)); err != nil {
					return "", err
				}
			}
			continue
		}
		if b < 32 {
			continue
		}
		pending = append(pending, b)
		var value string
		if s.big5 {
			if pending[0] >= 0x80 && len(pending) < 2 {
				continue
			}
			valid := true
			value, err = encoding.DecodeArticle(pending, "Big5", func(int) { valid = false })
			if err != nil || !valid {
				pending = nil
				continue
			}
		} else {
			if !utf8.FullRune(pending) {
				continue
			}
			r, n := utf8.DecodeRune(pending)
			if r == utf8.RuneError && n == 1 {
				pending = nil
				continue
			}
			value = string(r)
		}
		pending = nil
		for _, r := range value {
			if unicode.IsPrint(r) {
				if len(text) >= 120 {
					excess++
					continue
				}
				text = append(text, r)
				if err := s.write(fmt.Sprintf("%c", r)); err != nil {
					return "", err
				}
			}
		}
	}
}
