package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

var sgr = regexp.MustCompile("^\x1b\\[[0-9;]*m")

func runeColumns(char rune) int {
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

func clipTitle(text string, limit int) string {
	var line strings.Builder
	for _, char := range text {
		if unicode.IsControl(char) {
			continue
		}
		size := runeColumns(char)
		if size > limit {
			break
		}
		line.WriteRune(char)
		limit -= size
	}
	return line.String()
}

func articleLines(text string) []string {
	var lines []string
	var line strings.Builder
	activeStyle := ""
	used := 0
	text = strings.TrimSuffix(text, "\n")
	nextLine := func() {
		lines = append(lines, line.String())
		line.Reset()
		line.WriteString(activeStyle)
		used = 0
	}

	for len(text) > 0 {
		if text[0] == 27 {
			if style := sgr.FindString(text); style != "" {
				if style == resetStyle || style == "\x1b[m" {
					activeStyle = ""
				} else {
					activeStyle += style
				}
				line.WriteString(style)
				text = text[len(style):]
				continue
			}
		}
		char, size := utf8.DecodeRuneInString(text)
		text = text[size:]
		if char == '\n' {
			nextLine()
			continue
		}
		if char == '\t' {
			char = ' '
		}
		if unicode.IsControl(char) {
			continue
		}
		cells := runeColumns(char)
		if used+cells > columns {
			nextLine()
		}
		line.WriteRune(char)
		used += cells
	}
	return append(lines, line.String())
}
