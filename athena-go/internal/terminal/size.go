package terminal

import "sync"

// Size describes the character cells available to a terminal.
type Size struct{ Columns, Rows int }

func (s Size) Normalized() Size {
	if s.Columns == 0 {
		s.Columns = 80
	}
	if s.Rows == 0 {
		s.Rows = 24
	}
	s.Columns = max(40, min(240, s.Columns))
	s.Rows = max(10, min(100, s.Rows))
	return s
}

type SizeTracker struct {
	mu   sync.Mutex
	size Size
}

func (t *SizeTracker) Set(columns, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.size = Size{columns, rows}.Normalized()
}
func (t *SizeTracker) Get() Size { t.mu.Lock(); defer t.mu.Unlock(); return t.size.Normalized() }
