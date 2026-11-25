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

func TestCurrentStyleContinuesAcrossLines(t *testing.T) {
	got := termutil.ArticleLines("\x1b[1;33m甲\n\x1b[34m乙\n丙\x1b[22;39m\n丁")
	want := []string{"\x1b[1;33m甲", "\x1b[1;33m\x1b[34m乙", "\x1b[1;34m丙\x1b[22;39m", "丁"}
	if !slices.Equal(got, want) {
		t.Fatalf("樣式 %q，預期 %q", got, want)
	}
}

func TestAdditionalStyleContinuesAcrossLines(t *testing.T) {
	got := termutil.ArticleLines("\x1b[11;51;53m甲\n乙\x1b[10;54;55m\n丙")
	want := []string{"\x1b[11;51;53m甲", "\x1b[11;51;53m乙\x1b[10;54;55m", "丙"}
	if !slices.Equal(got, want) {
		t.Fatalf("樣式 %q，預期 %q", got, want)
	}
}

func TestDecimalExtendedColorsContinueAcrossLines(t *testing.T) {
	got := termutil.ArticleLines("\x1b[38;05;120m甲\n乙\x1b[48;02;1;2;3m\n丙")
	want := []string{"\x1b[38;05;120m甲", "\x1b[38;5;120m乙\x1b[48;02;1;2;3m", "\x1b[38;5;120;48;2;1;2;3m丙"}
	if !slices.Equal(got, want) {
		t.Fatalf("色彩 %q，預期 %q", got, want)
	}
}

func TestVariableWidthKeepsWideCharactersAndStyle(t *testing.T) {
	got := termutil.ArticleLinesWidth("\x1b[33m甲乙A丙\x1b[0m", 5)
	want := []string{"\x1b[33m甲乙A", "\x1b[33m丙\x1b[0m"}
	if !slices.Equal(got, want) {
		t.Fatalf("雙欄字元：%q，預期 %q", got, want)
	}
}
