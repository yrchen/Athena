package terminal_test

import (
	"slices"
	"strings"
	"testing"

	termutil "athena-go/internal/terminal"
)

func TestWrapUsesTerminalColumns(t *testing.T) {
	const yellow = "\x1b[33m"
	content := strings.Repeat("中", 39) + "a"
	got := termutil.ArticleLines(yellow + content + "文B" + termutil.ResetStyle)
	want := []string{yellow + content, yellow + "文B" + termutil.ResetStyle}
	if !slices.Equal(got, want) {
		t.Fatalf("換行 %q，預期 %q", got, want)
	}
	if got := termutil.ClipTitle(content+"文B", termutil.Columns); got != content {
		t.Fatalf("標題截斷 %q", got)
	}
}
