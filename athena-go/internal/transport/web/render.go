package web

import (
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"athena-go/internal/article"
	"athena-go/internal/terminal"
)

var sgrPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")
var linkPattern = regexp.MustCompile(`https?://[^\s\p{Z}<>"\x00-\x1f，。！？、（）【】]+`)

type articleSpan struct {
	Text  string
	Style template.CSS
}

// Cell runs reserve two monospace columns for each fullwidth/wide character.
// Text remains the original text (including combining marks), not padded bytes.
type cellRun struct {
	Text  string
	Cells int
}

func terminalCellRuns(text string) []cellRun {
	var runs []cellRun
	start, cells := 0, 0
	wide := false
	for pos, r := range text {
		columns := terminal.RuneColumns(r)
		if columns == 0 {
			continue
		}
		nextWide := columns == 2
		if pos > start && nextWide != wide {
			runs = append(runs, cellRun{Text: text[start:pos], Cells: cells})
			start, cells = pos, 0
		}
		wide = nextWide
		if wide {
			cells += columns
		}
	}
	if start < len(text) {
		runs = append(runs, cellRun{Text: text[start:], Cells: cells})
	}
	return runs
}

type ansiStyle struct {
	foreground, background                   string
	bold, italic, underline, strike, inverse bool
}

var palette = [...]string{"#000000", "#ef7777", "#8ad48a", "#e5d080", "#8daaff", "#df9ee6", "#85d8de", "#e8ebf0", "#787f88", "#ff9999", "#aafa9a", "#fff0a0", "#b0caff", "#f4baff", "#acf9ff", "#ffffff"}

func indexedColor(n int) string {
	if n < 16 {
		return palette[n]
	}
	if n >= 232 {
		v := 8 + 10*(n-232)
		return fmt.Sprintf("#%02x%02x%02x", v, v, v)
	}
	n -= 16
	levels := [...]int{0, 95, 135, 175, 215, 255}
	return fmt.Sprintf("#%02x%02x%02x", levels[n/36], levels[n/6%6], levels[n%6])
}

func (s *ansiStyle) apply(sequence string) {
	parts := strings.Split(sequence[2:len(sequence)-1], ";")
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		if part == "" {
			part = "0"
		}
		n, err := strconv.ParseUint(part, 10, 8)
		if err != nil {
			continue
		}
		switch {
		case n == 0:
			*s = ansiStyle{}
		case n == 1:
			s.bold = true
		case n == 3:
			s.italic = true
		case n == 4:
			s.underline = true
		case n == 7:
			s.inverse = true
		case n == 9:
			s.strike = true
		case n == 22:
			s.bold = false
		case n == 23:
			s.italic = false
		case n == 24:
			s.underline = false
		case n == 27:
			s.inverse = false
		case n == 29:
			s.strike = false
		case n >= 30 && n <= 37:
			s.foreground = palette[n-30]
		case n >= 40 && n <= 47:
			s.background = palette[n-40]
		case n >= 90 && n <= 97:
			s.foreground = palette[n-90+8]
		case n >= 100 && n <= 107:
			s.background = palette[n-100+8]
		case n == 39:
			s.foreground = ""
		case n == 49:
			s.background = ""
		case n == 38 || n == 48 || n == 58:
			if i+1 >= len(parts) {
				break
			}
			mode := parts[i+1]
			count := 0
			switch mode {
			case "5":
				count = 2
			case "2":
				count = 4
			}
			if count == 0 || i+count >= len(parts) {
				i = len(parts)
				break
			}
			values := make([]int, 0, count-1)
			for _, p := range parts[i+2 : i+count+1] {
				v, e := strconv.ParseUint(p, 10, 8)
				if e != nil {
					break
				}
				values = append(values, int(v))
			}
			i += count
			if len(values) != count-1 || n == 58 {
				break
			}
			var color string
			if mode == "5" {
				color = indexedColor(values[0])
			} else {
				color = fmt.Sprintf("#%02x%02x%02x", values[0], values[1], values[2])
			}
			if n == 38 {
				s.foreground = color
			} else {
				s.background = color
			}
		}
	}
}

// CSS contains only fixed declarations and palette or bounded numeric colors.
func (s ansiStyle) css() template.CSS {
	fg, bg := s.foreground, s.background
	if s.inverse {
		if fg == "" {
			fg = "#e8ebf0"
		}
		if bg == "" {
			bg = "#1a2028"
		}
		fg, bg = bg, fg
	}
	var b strings.Builder
	if fg != "" {
		b.WriteString("color:" + fg + ";")
	}
	if bg != "" {
		b.WriteString("background-color:" + bg + ";")
	}
	if s.bold {
		b.WriteString("font-weight:700;")
	}
	if s.italic {
		b.WriteString("font-style:italic;")
	}
	if s.underline || s.strike {
		b.WriteString("text-decoration:")
		if s.underline {
			b.WriteString("underline ")
		}
		if s.strike {
			b.WriteString("line-through")
		}
		b.WriteString(";")
	}
	return template.CSS(b.String())
}

type articleRun struct {
	URL   string
	Spans []articleSpan
}

func trimLink(text string) string {
	for {
		before := text
		text = strings.TrimRight(text, ".,;!?")
		for _, pair := range []struct{ open, close string }{{"(", ")"}, {"[", "]"}, {"{", "}"}} {
			if strings.HasSuffix(text, pair.close) && strings.Count(text, pair.close) > strings.Count(text, pair.open) {
				text = strings.TrimSuffix(text, pair.close)
			}
		}
		if text == before {
			return text
		}
	}
}

func renderArticle(body string) []articleRun {
	var spans []articleSpan
	var plain strings.Builder
	var style ansiStyle
	appendText := func(text string) {
		text = strings.Map(func(r rune) rune {
			if r == '\n' || r == '\t' || unicode.IsPrint(r) || unicode.Is(unicode.Zs, r) {
				return r
			}
			return -1
		}, text)
		if text == "" {
			return
		}
		spans = append(spans, articleSpan{Text: text, Style: style.css()})
		plain.WriteString(text)
	}
	start := 0
	for _, m := range sgrPattern.FindAllStringIndex(body, -1) {
		appendText(body[start:m[0]])
		style.apply(body[m[0]:m[1]])
		start = m[1]
	}
	appendText(body[start:])
	text := plain.String()
	// Consume each styled span in source order so a URL crossing SGR changes
	// remains one link, while the visible text retains its original style.
	var runs []articleRun
	pos, spanIndex, spanOffset := 0, 0, 0
	consume := func(end int, target string) {
		if end == pos {
			return
		}
		run := articleRun{URL: target}
		for pos < end {
			span := spans[spanIndex]
			n := min(end-pos, len(span.Text)-spanOffset)
			run.Spans = append(run.Spans, articleSpan{Text: span.Text[spanOffset : spanOffset+n], Style: span.Style})
			pos += n
			spanOffset += n
			if spanOffset == len(span.Text) {
				spanIndex++
				spanOffset = 0
			}
		}
		runs = append(runs, run)
	}
	for _, m := range linkPattern.FindAllStringIndex(text, -1) {
		candidate := trimLink(text[m[0]:m[1]])
		u, err := url.Parse(candidate)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		consume(m[0], "")
		consume(m[0]+len(candidate), candidate)
	}
	consume(len(text), "")
	return runs
}

type webReaction struct{ Kind, Author, Body, Time string }

func renderReactions(items []article.Reaction) []webReaction {
	var result []webReaction
	for _, r := range items {
		label := "留言"
		switch r.Kind {
		case article.Push:
			label = "推"
		case article.Boo:
			label = "噓"
		}
		result = append(result, webReaction{Kind: label, Author: article.PlainText(r.Author), Body: article.PlainText(r.Body), Time: time.Unix(r.CreatedAt, 0).UTC().Format("2006-01-02 15:04 UTC")})
	}
	return result
}
