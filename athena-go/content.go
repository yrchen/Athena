package main

import (
	"athena-go/internal/encoding"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"
	"unicode"
)

type demoArticle struct {
	title  string
	body   string
	hidden bool
}

type demoBoard struct {
	title    string
	public   bool
	articles []demoArticle
}

func loadDemoBoards(files fs.FS, report func(string, ...any)) ([]demoBoard, error) {
	type articleFile struct {
		Title    string
		File     string
		Encoding string
		Hidden   bool
	}
	var catalog []struct {
		Title    string
		Public   bool
		Articles []articleFile
	}
	data, err := fs.ReadFile(files, "fixtures/boards.json")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		return nil, fmt.Errorf("看板清單: %w", err)
	}

	var boards []demoBoard
	for _, entry := range catalog {
		current := demoBoard{title: entry.Title, public: entry.Public}
		for _, item := range entry.Articles {
			if !fs.ValidPath(item.File) || item.File == "." {
				return nil, fmt.Errorf("文章檔名無效: %q", item.File)
			}
			name := path.Join("fixtures", item.File)
			raw, err := fs.ReadFile(files, name)
			if err != nil {
				return nil, err
			}
			body, err := encoding.DecodeArticle(raw, item.Encoding, func(offset int) {
				report("%s: 來源位元組位置 %d 無法解碼", name, offset)
			})
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			current.articles = append(current.articles, demoArticle{title: item.Title, body: body, hidden: item.Hidden})
		}
		boards = append(boards, current)
	}
	return boards, nil
}

func plainText(text string) string {
	return strings.Map(func(char rune) rune {
		if char == '\n' || unicode.IsPrint(char) {
			return char
		}
		return -1
	}, text)
}

func (article catalogArticle) byline() string {
	author := plainText(article.author)
	if article.createdAt.Valid {
		if author != "" {
			author += " · "
		}
		author += time.Unix(article.createdAt.Int64, 0).UTC().Format("2006-01-02 15:04 UTC")
	}
	return author
}
