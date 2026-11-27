package browse

import (
	"context"
	"errors"
	"strings"

	contentpkg "athena-go/internal/article"
	"athena-go/internal/board"
	termutil "athena-go/internal/terminal"
)

// Browser renders the same BBS reading state one complete input at a time.
type Browser struct{ state session }

func NewBrowser(ctx context.Context, reader board.Reader, heading string) (*Browser, error) {
	s := session{reader: reader, heading: heading, quitLabel: "Q 離站", size: termutil.Size{}.Normalized(), report: func(string, ...any) {}, write: func(string) error { return nil }}
	boards, err := reader.Boards(ctx)
	if err != nil {
		return nil, err
	}
	s.boards = s.listTitles(boards, "看板")
	return &Browser{state: s}, nil
}

func (b *Browser) Step(ctx context.Context, input string, size termutil.Size) (screen string, done bool, err error) {
	s := &b.state
	s.dimensions = func() termutil.Size { return size }
	if input != "" {
		r := strings.NewReader(input)
		s.readByte = r.ReadByte
		key, err := termutil.ReadKey(s.readByte)
		if err != nil {
			return "", false, err
		}
		if key == termutil.KeyQuit {
			return "", true, nil
		}
		s.searchMessage = ""
		if err := s.navigate(ctx, key); err != nil {
			return "", false, err
		}
	}
	s.updateSize()
	if err := s.refreshBrowserScreen(ctx); err != nil {
		return "", false, err
	}
	return s.screen(), false, nil
}

// Browser requests can be separated by minutes. Re-read visible lists rather
// than displaying cached titles after content or board visibility changes.
func (s *session) refreshBrowserScreen(ctx context.Context) error {
	if s.level == 2 {
		if err := s.refreshArticle(ctx); err != nil {
			return err
		}
		if s.level == 2 {
			return nil
		}
	}
	if s.level == 1 || s.level == 5 {
		current, err := s.reader.Board(ctx, s.currentBoard().ID)
		if errors.Is(err, board.ErrNotFound) {
			s.searchBoard = nil
			return s.selectCategory(ctx, 0)
		}
		if err != nil {
			return err
		}
		if s.searchBoard != nil {
			s.searchBoard = &current
		} else {
			s.boards[s.boardIndex] = current
		}
	}
	switch s.level {
	case 0:
		previous, index := s.boards, s.boardIndex
		category := 0
		if s.categoryFiltered {
			category = s.categoryIndex
		}
		if err := s.selectCategory(ctx, category); err != nil {
			return err
		}
		s.boardIndex = retainSelection(previous, s.boards, index)
	case 1:
		previous, index := s.articles, s.articleIndex
		if err := s.loadArticles(ctx); err != nil {
			return err
		}
		s.articleIndex = retainSelection(previous, s.articles, index)
	case 3:
		previous, index := s.categories, s.categoryIndex
		if err := s.loadCategories(ctx); err != nil {
			return err
		}
		if index > 0 && index <= len(previous) {
			for i, category := range s.categories {
				if category == previous[index-1] {
					s.categoryIndex = i + 1
					break
				}
			}
		}
	case 4:
		previous, index := s.searchResults, s.searchIndex
		if err := s.loadSearch(ctx, s.searchNumber); err != nil {
			return err
		}
		s.searchIndex = retainSelection(previous, s.searchResults, index)
	case 5:
		previous, index, folder, folders := s.archiveEntries, s.archiveIndex, s.archiveFolder, s.archiveFolders
		if err := s.loadArchive(ctx, folder); err != nil {
			return err
		}
		if s.archiveFolder == folder {
			if index < folders {
				s.archiveIndex = retainSelection(previous[:folders], s.archiveEntries[:s.archiveFolders], index)
			} else if s.archiveFolders < len(s.archiveEntries) {
				s.archiveIndex = s.archiveFolders + retainSelection(previous[folders:], s.archiveEntries[s.archiveFolders:], index-folders)
			}
		}
	}
	return nil
}

func retainSelection(previous, current []contentpkg.Entry, index int) int {
	if index >= 0 && index < len(previous) {
		for i, item := range current {
			if item.ID == previous[index].ID {
				return i
			}
		}
	}
	return min(index, max(0, len(current)-1))
}
