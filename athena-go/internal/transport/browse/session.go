package browse

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	contentpkg "athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/encoding"
	termutil "athena-go/internal/terminal"
)

const (
	clearScreen = "\x1b[0m\x1b[2J\x1b[H"
)

type session struct {
	write                        func(string) error
	dimensions                   func() termutil.Size
	size                         termutil.Size
	readByte                     func() (byte, error)
	search                       board.Search
	searchResults                []contentpkg.Entry
	searchIndex                  int
	searchNumber                 int64
	searchMessage                string
	searchNext                   bool
	searchBoard                  *contentpkg.Entry
	searchArticle                bool
	archiveArticle               bool
	archiveFolder, archiveParent int64
	archiveTitle                 string
	archiveEntries               []contentpkg.Entry
	archiveFolders, archiveIndex int
	heading                      string
	quitLabel                    string
	reader                       board.Reader
	report                       func(string, ...any)
	boards                       []contentpkg.Entry
	categories                   []string
	categoryIndex                int
	categoryFiltered             bool
	articles                     []contentpkg.Entry
	articleID                    int64
	articleTitle                 string
	big5                         bool
	level                        int
	boardIndex                   int
	articleIndex                 int
	page                         int
	lines                        []string
	offsets                      []int
	resizeAnchor                 *int
}

func Run(ctx context.Context, reader board.Reader, write func(string) error, readByte func() (byte, error), big5 bool, heading, quitLabel string, dimensions func() termutil.Size, report func(string, ...any)) error {
	s := session{reader: reader, write: write, readByte: readByte, big5: big5, heading: heading, quitLabel: quitLabel, dimensions: dimensions, size: termutil.Size{}.Normalized(), report: report}
	boards, err := s.reader.Boards(ctx)
	if err != nil {
		return err
	}
	s.boards = s.listTitles(boards, "看板")
	for {
		s.updateSize()
		if s.level == 2 {
			if err := s.refreshArticle(ctx); err != nil {
				return err
			}
		}
		if err := s.write(s.screen()); err != nil {
			return err
		}
		pressed, err := termutil.ReadKey(s.readByte)
		if err != nil {
			return err
		}
		if pressed == termutil.KeyQuit {
			return nil
		}
		s.searchMessage = ""
		if err := s.navigate(ctx, pressed); err != nil {
			return err
		}
	}
}

func (s *session) columns() int { return s.size.Normalized().Columns }
func (s *session) rows() int    { return s.size.Normalized().Rows - 4 }
func (s *session) updateSize() {
	if s.dimensions == nil {
		return
	}
	next := s.dimensions().Normalized()
	if next == s.size {
		return
	}
	if s.level == 2 && len(s.offsets) > 0 && s.resizeAnchor == nil {
		anchor := s.offsets[min(s.page*s.rows(), len(s.offsets)-1)]
		s.resizeAnchor = &anchor
	}
	s.size = next
}
func (s *session) screen() string {
	var screen strings.Builder
	screen.WriteString(clearScreen)
	switch s.level {
	case 0:
		screen.WriteString("\x1b[1;36m雅典娜 BBS／" + s.heading + termutil.ResetStyle + "\n" + s.searchMessage + "\n")
		s.writeList(&screen, s.boardIndex, s.boards)
		screen.WriteString("　S 搜尋 C 分類")
	case 3:
		screen.WriteString("雅典娜 BBS／看板分類" + termutil.ResetStyle + "\n\n")
		entries := []contentpkg.Entry{{Title: "全部看板"}}
		for _, category := range s.categories {
			title := category
			if title == "" {
				title = "未分類"
			}
			entries = append(entries, contentpkg.Entry{Title: title})
		}
		s.writeList(&screen, s.categoryIndex, s.listTitles(entries, "分類"))
	case 4:
		screen.WriteString("雅典娜 BBS／搜尋結果\n" + s.searchMessage + "\n")
		s.writeList(&screen, s.searchIndex, s.searchResults)
		screen.WriteString("\nS 搜尋")
		if s.searchNumber > 1 {
			screen.WriteString(" P 上頁")
		}
		if s.searchNext {
			screen.WriteString(" N 下頁")
		}
		fmt.Fprintf(&screen, " 搜尋頁 %d", s.searchNumber)
	case 5:
		screen.WriteString("雅典娜 BBS／精華區\n" + termutil.ClipTitle(s.archiveTitle, s.columns()) + "\n")
		s.writeList(&screen, s.archiveIndex, s.archiveEntries)
	case 1:
		current := s.currentBoard()
		screen.WriteString("\x1b[1;36m看板：" + termutil.ClipTitle(current.Title, s.columns()-6) + termutil.ResetStyle + "\n\n")
		s.writeList(&screen, s.articleIndex, s.articles)
		screen.WriteString(" A 精華區")
	case 2:
		screen.WriteString("\x1b[1;36m" + termutil.ClipTitle(s.articleTitle, s.columns()) + termutil.ResetStyle + "\n\n")
		start := s.page * s.rows()
		for _, line := range s.lines[start:min(len(s.lines), start+s.rows())] {
			screen.WriteString(line + termutil.ResetStyle + "\n")
		}
		if s.columns() < 60 {
			fmt.Fprintf(&screen, "\n第 %d/%d 頁 PgUp/PgDn ← %s", s.page+1, s.lastPage()+1, s.quitLabel)
		} else {
			fmt.Fprintf(&screen, "\n第 %d/%d 頁　PgUp/PgDn 翻頁　左鍵返回　%s", s.page+1, s.lastPage()+1, s.quitLabel)
		}
	}
	return screen.String()
}

func (s *session) writeList(screen *strings.Builder, selected int, entries []contentpkg.Entry) {
	total := len(entries)
	start := selected / s.rows() * s.rows()
	if total == 0 {
		screen.WriteString("目前沒有項目。\n")
	}
	for i := start; i < min(total, start+s.rows()); i++ {
		prefix := "  "
		if i == selected {
			prefix = "\x1b[1;33m> "
		}
		screen.WriteString(prefix + termutil.ClipTitle(entries[i].Title, s.columns()-2) + termutil.ResetStyle + "\n")
	}
	if s.level == 4 {
		screen.WriteString("↑↓ Enter ← " + s.quitLabel)
	} else if s.columns() < 60 {
		screen.WriteString("\n↑↓ Enter ← " + s.quitLabel)
	} else {
		screen.WriteString("\n上下鍵選擇　Enter 開啟　左鍵返回　" + s.quitLabel)
	}
}

func (s *session) lastPage() int {
	return (max(1, len(s.lines)) - 1) / s.rows()
}

func (s *session) listTitles(entries []contentpkg.Entry, kind string) []contentpkg.Entry {
	if s.big5 {
		for i := range entries {
			entry := &entries[i]
			entry.Title = encoding.PrepareBig5(entry.Title, fmt.Sprintf("%s %d 標題", kind, entry.ID), s.report)
		}
	}
	return entries
}

func (s *session) loadCategories(ctx context.Context) error {
	entries, err := s.reader.Boards(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	s.categories = nil
	for _, entry := range entries {
		detail, err := s.reader.BoardDetails(ctx, entry.ID)
		if errors.Is(err, board.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if !seen[detail.Category] {
			seen[detail.Category] = true
			s.categories = append(s.categories, detail.Category)
		}
	}
	sort.Strings(s.categories)
	s.categoryIndex = 0
	s.level = 3
	return nil
}

func (s *session) selectCategory(ctx context.Context, index int) error {
	var entries []contentpkg.Entry
	if index == 0 {
		all, err := s.reader.Boards(ctx)
		if err != nil {
			return err
		}
		entries = all
	} else {
		items, err := s.reader.BoardsByCategory(ctx, s.categories[index-1])
		if err != nil {
			return err
		}
		for _, item := range items {
			entries = append(entries, contentpkg.Entry{ID: item.ID, Title: item.Title})
		}
	}
	s.boards = s.listTitles(entries, "看板")
	s.categoryFiltered = index != 0
	s.boardIndex = 0
	s.level = 0
	return nil
}

func (s *session) loadArticles(ctx context.Context) error {
	articles, err := s.reader.Articles(ctx, s.currentBoard().ID)
	if err != nil {
		return err
	}
	s.articles = s.listTitles(articles, "文章")
	s.articleIndex = min(s.articleIndex, max(len(s.articles)-1, 0))
	return nil
}

func (s *session) navigate(ctx context.Context, pressed termutil.Key) error {
	switch s.level {
	case 0:
		if pressed == termutil.KeySearch {
			return s.startSearch(ctx)
		}
		if pressed == termutil.KeyCategories {
			return s.loadCategories(ctx)
		}
		if pressed == termutil.KeyBack && s.categoryFiltered {
			s.level = 3
			return nil
		}
		if pressed == termutil.KeyOpen && len(s.boards) > 0 {
			s.articleIndex = 0
			if err := s.loadArticles(ctx); err != nil {
				return err
			}
			s.level = 1
		} else {
			s.boardIndex = move(s.boardIndex, len(s.boards), pressed, s.rows())
		}
	case 3:
		switch pressed {
		case termutil.KeyBack:
			return s.selectCategory(ctx, 0)
		case termutil.KeyOpen:
			return s.selectCategory(ctx, s.categoryIndex)
		default:
			s.categoryIndex = move(s.categoryIndex, len(s.categories)+1, pressed, s.rows())
		}
	case 4:
		return s.navigateSearch(ctx, pressed)
	case 5:
		return s.navigateArchive(ctx, pressed)
	case 1:
		switch {
		case pressed == termutil.KeyArchive:
			s.archiveIndex = 0
			return s.loadArchive(ctx, 0)
		case pressed == termutil.KeyBack:
			if s.searchBoard != nil {
				s.searchBoard = nil
				s.level = 4
			} else {
				s.level = 0
			}
		case pressed == termutil.KeyOpen && len(s.articles) > 0:
			s.articleID = s.articles[s.articleIndex].ID
			s.page = 0
			s.level = 2
		default:
			s.articleIndex = move(s.articleIndex, len(s.articles), pressed, s.rows())
		}
	case 2:
		switch pressed {
		case termutil.KeyBack:
			s.clearArticle()
			if s.level == 5 {
				return s.loadArchive(ctx, s.archiveFolder)
			}
			if s.level == 4 {
				return s.loadSearch(ctx, s.searchNumber)
			}
			return s.loadArticles(ctx)
		case termutil.KeyDown, termutil.KeyNextPage, termutil.KeyOpen:
			s.resizeAnchor = nil
			s.page = min(s.page+1, s.lastPage())
		case termutil.KeyUp, termutil.KeyPrevPage:
			s.resizeAnchor = nil
			s.page = max(s.page-1, 0)
		}
	}
	return nil
}

// refreshArticle uses the same guest read contract on every article redraw.
func (s *session) refreshArticle(ctx context.Context) error {
	article, err := s.reader.Article(ctx, s.articleID)
	if errors.Is(err, board.ErrNotFound) {
		s.clearArticle()
		if s.level == 5 {
			return s.loadArchive(ctx, s.archiveFolder)
		}
		if s.level == 4 {
			return s.loadSearch(ctx, s.searchNumber)
		}
		return s.loadArticles(ctx)
	}
	if err != nil {
		return err
	}
	s.articleTitle = article.Title
	body := article.Body
	if byline := article.Byline(); byline != "" {
		body = byline + "\n\n" + body
	}
	if s.big5 {
		s.articleTitle = encoding.PrepareBig5(article.Title, fmt.Sprintf("文章 %d 標題", s.articleID), s.report)
		body = encoding.PrepareBig5(body, fmt.Sprintf("文章 %d 內文", s.articleID), s.report)
	}
	s.lines, s.offsets = termutil.ArticleLayout(body, s.columns())
	if s.resizeAnchor != nil {
		line := sort.Search(len(s.offsets), func(i int) bool { return s.offsets[i] > *s.resizeAnchor }) - 1
		s.page = max(0, line) / s.rows()
	}
	s.page = min(s.page, s.lastPage())
	return nil
}

func (s *session) clearArticle() {
	s.articleID = 0
	s.articleTitle = ""
	s.lines = nil
	s.offsets = nil
	s.resizeAnchor = nil
	s.page = 0
	if s.archiveArticle {
		s.archiveArticle = false
		s.level = 5
	} else if s.searchArticle {
		s.searchArticle = false
		s.level = 4
	} else {
		s.level = 1
	}
}

func move(index, total int, pressed termutil.Key, pageRows int) int {
	switch pressed {
	case termutil.KeyUp:
		return max(index-1, 0)
	case termutil.KeyDown:
		return min(index+1, max(total-1, 0))
	case termutil.KeyNextPage:
		return min(index+pageRows, max(total-1, 0))
	case termutil.KeyPrevPage:
		return max(index-pageRows, 0)
	default:
		return index
	}
}
