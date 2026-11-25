package terminal

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

const (
	Columns    = 80
	ResetStyle = "\x1b[0m"
)

var sgr = regexp.MustCompile("^\x1b\\[[0-9;]*m")

func RuneColumns(char rune) int {
	if unicode.Is(unicode.M, char) || unicode.Is(unicode.Cf, char) {
		return 0
	}
	switch width.LookupRune(char).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	default:
		return 1
	}
}

func ClipTitle(text string, limit int) string {
	var line strings.Builder
	for _, char := range text {
		if unicode.IsControl(char) {
			continue
		}
		size := RuneColumns(char)
		if size > limit {
			break
		}
		line.WriteRune(char)
		limit -= size
	}
	return line.String()
}

func ArticleLines(text string) []string { return ArticleLinesWidth(text, Columns) }

func ArticleLinesWidth(text string, columns int) []string {
	lines, _ := ArticleLayout(text, columns)
	return lines
}

// ArticleLayout returns rendered lines and their original byte offsets.
func ArticleLayout(text string, columns int) ([]string, []int) {
	columns = max(2, columns)
	var lines []string
	var line strings.Builder
	var activeStyle styleState
	used := 0
	text = strings.TrimSuffix(text, "\n")
	total := len(text)
	offsets := []int{0}
	nextLine := func(offset int) {
		offsets = append(offsets, offset)
		lines = append(lines, line.String())
		line.Reset()
		line.WriteString(activeStyle.prefix())
		used = 0
	}

	for len(text) > 0 {
		if text[0] == 27 {
			if style := sgr.FindString(text); style != "" {
				activeStyle.apply(style)
				line.WriteString(style)
				text = text[len(style):]
				continue
			}
		}
		char, size := utf8.DecodeRuneInString(text)
		text = text[size:]
		if char == '\n' {
			nextLine(total - len(text))
			continue
		}
		if char == '\t' {
			char = ' '
		}
		if unicode.IsControl(char) {
			continue
		}
		cells := RuneColumns(char)
		if used+cells > columns {
			nextLine(total - len(text) - size)
		}
		line.WriteRune(char)
		used += cells
	}
	return append(lines, line.String()), offsets
}
