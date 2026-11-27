package web

import (
	_ "embed"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"athena-go/internal/board"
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
		if renderBrowserTerminal(w, r, state.terminal, state.reader, "/terminal", "會員看板", "瀏覽器 BBS 終端") {
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
	})
	routes.HandleFunc("GET /terminal", handle)
	routes.HandleFunc("POST /terminal", handle)
}

const (
	retroCookieName  = "athena_retro"
	retroLifetime    = 30 * time.Minute
	maxRetroSessions = 256
)

// Guest sessions have their own bounded store and never carry a member reader.
func registerGuestRetro(routes *http.ServeMux, guest board.Reader) {
	store := &sessions{entries: make(map[string]loginSession)}
	handle := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		var token string
		var entry loginSession
		var ok bool
		if cookie, err := r.Cookie(retroCookieName); err == nil {
			token = cookie.Value
			entry, ok = store.get(token, now)
		}
		if !ok {
			if r.Method == http.MethodPost {
				http.Redirect(w, r, "/retro", http.StatusSeeOther)
				return
			}
			token, ok = store.createWithLimits(identity.Principal{}, now, retroLifetime, maxRetroSessions)
			if !ok {
				http.Error(w, "暫時無法開啟復古閱讀", http.StatusServiceUnavailable)
				return
			}
			entry, _ = store.get(token, now)
			http.SetCookie(w, retroCookie(token, r.TLS != nil, int(retroLifetime.Seconds())))
		}
		if renderBrowserTerminal(w, r, entry.terminal, guest, "/retro", "公開看板", "復古閱讀") {
			store.remove(token)
			http.SetCookie(w, retroCookie("", r.TLS != nil, -1))
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
	})
	protected := http.NewCrossOriginProtection().Handler(handle)
	routes.Handle("GET /retro", protected)
	routes.Handle("POST /retro", protected)
	routes.HandleFunc("GET /terminal.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write([]byte(terminalScript))
	})
}

func retroCookie(token string, secure bool, maxAge int) *http.Cookie {
	return &http.Cookie{Name: retroCookieName, Value: token, Path: "/retro", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: maxAge}
}

func renderBrowserTerminal(w http.ResponseWriter, r *http.Request, t *browserTerminal, reader board.Reader, path, heading, title string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	input := ""
	if r.Method == http.MethodPost {
		if !parseWritingForm(w, r) {
			return false
		}
		columns, e1 := strconv.Atoi(r.PostForm.Get("columns"))
		rows, e2 := strconv.Atoi(r.PostForm.Get("rows"))
		if e1 != nil || e2 != nil {
			http.Error(w, "尺寸不合法", http.StatusBadRequest)
			return false
		}
		t.size = terminal.Size{Columns: columns, Rows: rows}.Normalized()
		keys := map[string]string{"up": "\x1b[A", "down": "\x1b[B", "open": "\n", "back": "\x1b[D", "next": "\x1b[6~", "prev": "\x1b[5~", "categories": "c", "archive": "a", "quit": "q", "resize": "", "search": "s", "searchnext": "n", "searchprev": "p"}
		var ok bool
		input, ok = keys[r.PostForm.Get("key")]
		if !ok {
			http.Error(w, "按鍵不合法", http.StatusBadRequest)
			return false
		}
		if input == "s" {
			field, query := r.PostForm.Get("field"), r.PostForm.Get("query")
			if len(field) != 1 || !strings.Contains("12345", field) || !utf8.ValidString(query) || strings.ContainsAny(query, "\r\n") {
				http.Error(w, "搜尋條件不合法", http.StatusBadRequest)
				return false
			}
			input += field + "\n" + query + "\n"
		}
	}
	if t.browser == nil {
		var err error
		t.browser, err = browse.NewBrowser(r.Context(), reader, heading)
		if err != nil {
			writingError(w, r, err)
			return false
		}
	}
	t.size = t.size.Normalized()
	screen, done, err := t.browser.Step(r.Context(), input, t.size)
	if err != nil {
		writingError(w, r, err)
		return false
	}
	if done {
		t.browser = nil
		return true
	}
	screen = strings.TrimPrefix(screen, "\x1b[0m\x1b[2J\x1b[H")
	if path == "/retro" {
		if last := strings.LastIndexByte(screen, '\n'); last >= 0 {
			padding := max(0, t.size.Rows-1-strings.Count(screen, "\n"))
			screen = screen[:last] + strings.Repeat("\n", padding) + screen[last:]
		}
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	showPage(w, r, webPage{Title: title, Terminal: true, TerminalPath: path, Retro: path == "/retro", Columns: t.size.Columns, Rows: t.size.Rows, Body: renderArticle(screen)})
	return false
}
