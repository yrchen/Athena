package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"golang.org/x/text/encoding/traditionalchinese"
)

const (
	columns     = 80
	contentRows = 20
	resetStyle  = "\x1b[0m"
	clearScreen = "\x1b[0m\x1b[2J\x1b[H"
)

type session struct {
	terminal
	boards       []board
	big5         bool
	level        int
	boardIndex   int
	articleIndex int
	page         int
	lines        []string
}

func runSession(conn io.ReadWriter, boards []board) error {
	s := session{terminal: terminal{input: bufio.NewReader(conn), output: conn}, boards: boards}
	if err := s.send(iac, will, binaryTransmission, iac, will, echo, iac, will, suppressGoAhead, iac, do, suppressGoAhead); err != nil {
		return err
	}
	for {
		if err := s.write("1) Big5  2) UTF-8 [1] "); err != nil {
			return err
		}
		line, err := s.readLine()
		if err != nil {
			return err
		}
		if line == "" || line == "1" || line == "2" {
			s.big5 = line != "2"
			break
		}
	}
	for {
		if err := s.write("請輸入訪客帳號 guest："); err != nil {
			return err
		}
		line, err := s.readLine()
		if err != nil {
			return err
		}
		if strings.EqualFold(line, "guest") {
			break
		}
	}
	for {
		if err := s.write(s.screen()); err != nil {
			return err
		}
		pressed, err := s.readKey()
		if err != nil {
			return err
		}
		if pressed == keyQuit {
			return s.write(clearScreen + "下次見！\n")
		}
		s.navigate(pressed)
	}
}

func (s *session) write(text string) error {
	text = strings.ReplaceAll(text, "\n", "\r\n")
	if s.big5 {
		encoded, err := traditionalchinese.Big5.NewEncoder().String(text)
		if err != nil {
			return err
		}
		text = encoded
	}
	_, err := io.WriteString(s.output, text)
	return err
}

func (s *session) screen() string {
	var screen strings.Builder
	screen.WriteString(clearScreen)
	switch s.level {
	case 0:
		screen.WriteString("\x1b[1;36m雅典娜 BBS／公開看板" + resetStyle + "\n\n")
		writeList(&screen, s.boardIndex, len(s.boards), func(i int) string {
			return s.boards[i].title.forBig5(s.big5)
		})
	case 1:
		current := s.boards[s.boardIndex]
		screen.WriteString("\x1b[1;36m看板：" + clipTitle(current.title.forBig5(s.big5), columns-6) + resetStyle + "\n\n")
		writeList(&screen, s.articleIndex, len(current.articles), func(i int) string {
			return current.articles[i].title.forBig5(s.big5)
		})
	case 2:
		current := s.boards[s.boardIndex].articles[s.articleIndex]
		screen.WriteString("\x1b[1;36m" + clipTitle(current.title.forBig5(s.big5), columns) + resetStyle + "\n\n")
		start := s.page * contentRows
		for _, line := range s.lines[start:min(len(s.lines), start+contentRows)] {
			screen.WriteString(line + resetStyle + "\n")
		}
		fmt.Fprintf(&screen, "\n第 %d/%d 頁　PgUp/PgDn 翻頁　左鍵返回　Q 離站", s.page+1, s.lastPage()+1)
	}
	return screen.String()
}

func writeList(screen *strings.Builder, selected, total int, title func(int) string) {
	start := selected / contentRows * contentRows
	if total == 0 {
		screen.WriteString("目前沒有項目。\n")
	}
	for i := start; i < min(total, start+contentRows); i++ {
		prefix := "  "
		if i == selected {
			prefix = "\x1b[1;33m> "
		}
		screen.WriteString(prefix + clipTitle(title(i), columns-2) + resetStyle + "\n")
	}
	screen.WriteString("\n上下鍵選擇　Enter 開啟　左鍵返回　Q 離站")
}

func (s *session) lastPage() int {
	return (max(1, len(s.lines)) - 1) / contentRows
}

func (s *session) navigate(pressed key) {
	switch s.level {
	case 0:
		if pressed == keyOpen && len(s.boards) > 0 {
			s.level = 1
			s.articleIndex = 0
		} else {
			s.boardIndex = move(s.boardIndex, len(s.boards), pressed)
		}
	case 1:
		articles := s.boards[s.boardIndex].articles
		switch {
		case pressed == keyBack:
			s.level = 0
		case pressed == keyOpen && len(articles) > 0:
			s.lines = articleLines(articles[s.articleIndex].body.forBig5(s.big5))
			s.page = 0
			s.level = 2
		default:
			s.articleIndex = move(s.articleIndex, len(articles), pressed)
		}
	case 2:
		switch pressed {
		case keyBack:
			s.level = 1
		case keyDown, keyNextPage, keyOpen:
			s.page = min(s.page+1, s.lastPage())
		case keyUp, keyPrevPage:
			s.page = max(s.page-1, 0)
		}
	}
}

func move(index, total int, pressed key) int {
	switch pressed {
	case keyUp:
		return max(index-1, 0)
	case keyDown:
		return min(index+1, max(total-1, 0))
	default:
		return index
	}
}
