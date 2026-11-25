package telnet

import (
	"context"
	"testing"

	"athena-go/internal/article"
	"athena-go/internal/board"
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
