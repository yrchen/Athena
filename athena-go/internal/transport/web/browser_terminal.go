package web

import (
	_ "embed"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"athena-go/internal/identity"
	"athena-go/internal/terminal"
	"athena-go/internal/transport/browse"
)

//go:embed browser_terminal.js
var terminalScript string

type browserTerminal struct {
	mu      sync.Mutex
	browser *browse.Browser
	size    terminal.Size
}

func registerBrowserTerminal(routes *http.ServeMux) {
	handle := memberOnly(func(w http.ResponseWriter, r *http.Request, _ identity.Principal) {
		if r.TLS == nil {
			http.Error(w, "瀏覽器終端需要 HTTPS", http.StatusForbidden)
			return
		}
		state := r.Context().Value(memberContextKey{}).(memberContext)
		t := state.terminal
		t.mu.Lock()
		defer t.mu.Unlock()
		input := ""
		if r.Method == http.MethodPost {
			if !parseWritingForm(w, r) {
				return
			}
			columns, e1 := strconv.Atoi(r.PostForm.Get("columns"))
			rows, e2 := strconv.Atoi(r.PostForm.Get("rows"))
			if e1 != nil || e2 != nil {
				http.Error(w, "尺寸不合法", http.StatusBadRequest)
				return
			}
			t.size = terminal.Size{Columns: columns, Rows: rows}.Normalized()
			keys := map[string]string{"up": "\x1b[A", "down": "\x1b[B", "open": "\n", "back": "\x1b[D", "next": "\x1b[6~", "prev": "\x1b[5~", "categories": "c", "archive": "a", "quit": "q", "resize": "", "search": "s", "searchnext": "n", "searchprev": "p"}
			var ok bool
			input, ok = keys[r.PostForm.Get("key")]
			if !ok {
				http.Error(w, "按鍵不合法", http.StatusBadRequest)
				return
			}
			if input == "s" {
				field, query := r.PostForm.Get("field"), r.PostForm.Get("query")
				if len(field) != 1 || !strings.Contains("12345", field) || !utf8.ValidString(query) || strings.ContainsAny(query, "\r\n") {
					http.Error(w, "搜尋條件不合法", http.StatusBadRequest)
					return
				}
				input += field + "\n" + query + "\n"
			}
		}
		if t.browser == nil {
			var err error
			t.browser, err = browse.NewBrowser(r.Context(), state.reader)
			if err != nil {
				writingError(w, r, err)
				return
			}
		}
		t.size = t.size.Normalized()
		screen, done, err := t.browser.Step(r.Context(), input, t.size)
		if err != nil {
			writingError(w, r, err)
			return
		}
		if done {
			t.browser = nil
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		screen = strings.TrimPrefix(screen, "\x1b[0m\x1b[2J\x1b[H")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		showPage(w, r, webPage{Title: "瀏覽器 BBS 終端", Terminal: true, Columns: t.size.Columns, Rows: t.size.Rows, Body: renderArticle(screen)})
	})
	routes.HandleFunc("GET /terminal.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write([]byte(terminalScript))
	})
	routes.HandleFunc("GET /terminal", handle)
	routes.HandleFunc("POST /terminal", handle)
}
