package browse

import (
	"context"
	"strings"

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
	if s.level == 2 {
		if err := s.refreshArticle(ctx); err != nil {
			return "", false, err
		}
	}
	return s.screen(), false, nil
}
