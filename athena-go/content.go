package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/traditionalchinese"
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
			body, err := decodeArticle(raw, item.Encoding, func(offset int) {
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

func prepareBig5(text, name string, report func(string, ...any)) string {
	encoder := traditionalchinese.Big5.NewEncoder()
	if _, err := encoder.String(text); err == nil {
		return text
	}
	var big5 strings.Builder
	for offset, char := range text {
		if _, err := encoder.String(string(char)); err != nil {
			report("%s: UTF-8 位元組位置 %d 無法以 Big5 顯示", name, offset)
			char = '?'
		}
		big5.WriteRune(char)
	}
	return big5.String()
}

func decodeArticle(raw []byte, encoding string, report func(int)) (string, error) {
	var result strings.Builder
	switch encoding {
	case "UTF-8":
		for offset := 0; offset < len(raw); {
			char, size := utf8.DecodeRune(raw[offset:])
			if char == utf8.RuneError && size == 1 {
				report(offset)
				char = '?'
			}
			result.WriteRune(char)
			offset += size
		}
	case "Big5":
		decoder := traditionalchinese.Big5.NewDecoder()
		for offset := 0; offset < len(raw); {
			lead := raw[offset]
			if lead < 0x80 {
				result.WriteByte(lead)
				offset++
				continue
			}
			if lead >= 0x81 && lead <= 0xfe && offset+1 < len(raw) {
				trail := raw[offset+1]
				if (trail >= 0x40 && trail <= 0x7e) || (trail >= 0xa1 && trail <= 0xfe) {
					decoded, err := decoder.Bytes(raw[offset : offset+2])
					if err == nil && !strings.ContainsRune(string(decoded), utf8.RuneError) {
						result.Write(decoded)
						offset += 2
						continue
					}
					if trail >= 0x80 {
						report(offset)
						result.WriteByte('?')
						offset += 2
						continue
					}
				}
			}
			report(offset)
			result.WriteByte('?')
			offset++
		}
	default:
		return "", fmt.Errorf("未知的文章編碼 %q", encoding)
	}
	return result.String(), nil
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
