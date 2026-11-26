package browse

import (
	"context"
	"errors"
	"strings"
	"testing"

	"athena-go/internal/article"
	"athena-go/internal/board"
	termutil "athena-go/internal/terminal"
)

type readingCatalog struct {
	board.Reader
	current article.Article
	reads   int
}

func (r *readingCatalog) Article(_ context.Context, _ int64) (article.Article, error) {
	r.reads++
	return r.current, nil
}

func TestRefreshArticleUsesCurrentReader(t *testing.T) {
	reader := &readingCatalog{current: article.Article{Title: "合成文章", Body: "第一版"}}
	s := session{reader: reader, articleID: 1, level: 2}
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	reader.current.Body = "第二版"
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if reader.reads != 2 || len(s.lines) != 1 || s.lines[0] != "第二版" {
		t.Fatalf("讀取次數 %d，文章 %q", reader.reads, s.lines)
	}
}

type emptyCatalog struct {
	board.Reader
}

func (emptyCatalog) Article(context.Context, int64) (article.Article, error) {
	return article.Article{}, board.ErrNotFound
}

func (emptyCatalog) Articles(context.Context, int64) ([]article.Entry, error) {
	return nil, nil
}

func TestOpenUnavailableArticleReturnsToList(t *testing.T) {
	s := session{
		reader:    emptyCatalog{},
		boards:    []article.Entry{{ID: 1, Title: "合成看板"}},
		articleID: 1, level: 2,
	}
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.level != 1 || s.articleID != 0 || s.articleTitle != "" || len(s.lines) != 0 {
		t.Fatal("無法取得文章時應返回清單")
	}
}

func TestListPagingClampsAtBounds(t *testing.T) {
	if got := move(0, 43, termutil.KeyNextPage, 20); got != 20 {
		t.Fatalf("下一頁：%d", got)
	}
	if got := move(40, 43, termutil.KeyNextPage, 20); got != 42 {
		t.Fatalf("末頁：%d", got)
	}
	if got := move(4, 43, termutil.KeyPrevPage, 20); got != 0 {
		t.Fatalf("首頁：%d", got)
	}
	if got := move(0, 0, termutil.KeyNextPage, 20); got != 0 {
		t.Fatalf("空清單：%d", got)
	}
}

func TestResizeKeepsSourcePosition(t *testing.T) {
	reader := &readingCatalog{current: article.Article{Title: "合成文章", Body: strings.Repeat("短行\n", 45)}}
	size := termutil.Size{Columns: 80, Rows: 24}
	s := session{reader: reader, articleID: 1, level: 2, size: size, dimensions: func() termutil.Size { return size }}
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.page = 1
	anchor := s.offsets[20]
	size = termutil.Size{Columns: 60, Rows: 14}
	s.updateSize()
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.page != 2 || s.offsets[s.page*s.rows()] != anchor {
		t.Fatalf("頁碼 %d，位置 %d", s.page, s.offsets[s.page*s.rows()])
	}
}

func TestResizeRoundTripPreservesSourceAnchor(t *testing.T) {
	reader := &readingCatalog{current: article.Article{Title: "合成文章", Body: strings.Repeat("短行\n", 100)}}
	size := termutil.Size{Columns: 80, Rows: 24}
	s := session{reader: reader, articleID: 1, level: 2, size: size, dimensions: func() termutil.Size { return size }}
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.page = 2
	size = termutil.Size{Columns: 80, Rows: 17}
	s.updateSize()
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	size = termutil.Size{Columns: 80, Rows: 24}
	s.updateSize()
	if err := s.refreshArticle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.page != 2 {
		t.Fatalf("回到原尺寸的頁碼：%d", s.page)
	}
}

func TestSearchInputLimit(t *testing.T) {
	input := strings.NewReader(strings.Repeat("a", 121) + "\n")
	s := session{readByte: input.ReadByte, write: func(string) error { return nil }}
	if _, err := s.readSearchLine(); !errors.Is(err, board.ErrInvalidSearch) {
		t.Fatalf("oversized input: %v", err)
	}
}

func TestSearchFooterFitsSmallTerminal(t *testing.T) {
	s := session{level: 4, size: termutil.Size{Columns: 40, Rows: 10}, searchNumber: 2, searchNext: true, quitLabel: "Q 返回指令"}
	for i := 0; i < 20; i++ {
		s.searchResults = append(s.searchResults, article.Entry{Title: "合成搜尋結果"})
	}
	screen := s.screen()
	lines := strings.Split(screen, "\n")
	footer := lines[len(lines)-1]
	columns := 0
	for _, r := range footer {
		columns += termutil.RuneColumns(r)
	}
	if columns > 40 || len(lines) > 10 {
		t.Fatalf("%d columns %d rows: %q", columns, len(lines), footer)
	}
}
