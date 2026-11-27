package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"athena-go/internal/administration"
	"athena-go/internal/archive"
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/communication"
	"athena-go/internal/identity"
	"athena-go/internal/mail"
	"athena-go/internal/reading"
)

type MemberBackend interface {
	archive.Manager
	administration.Moderation
	board.Manager
	SetStaff(context.Context, identity.Principal, string, bool) error
	article.Writer
	mail.Mailbox
	reading.Library
	board.Catalog
	Authenticate(context.Context, string, string) (identity.Principal, error)
	CheckSession(context.Context, identity.Principal) error
	Open(identity.Principal, time.Time) func()
	OnlineMembers(context.Context, identity.Principal) ([]string, error)
	communication.Messenger
}

type memberContextKey struct{}
type memberContext struct {
	principal  identity.Principal
	reader     board.Reader
	library    reading.Library
	moderation administration.Moderation
	terminal   *browserTerminal
	secure     bool
}

type loginSession struct {
	principal identity.Principal
	expires   time.Time
	close     func()
	terminal  *browserTerminal
}

type sessions struct {
	mu      sync.Mutex
	entries map[string]loginSession
	open    func(identity.Principal, time.Time) func()
}

const cookieName = "athena_session"
const sessionLifetime = 12 * time.Hour
const maxSessions = 4096

func (s *sessions) create(p identity.Principal, now time.Time) (string, bool) {
	return s.createWithLimits(p, now, sessionLifetime, maxSessions)
}

func (s *sessions) createWithLimits(p identity.Principal, now time.Time, lifetime time.Duration, limit int) (string, bool) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", false
	}
	token := hex.EncodeToString(bytes[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, entry := range s.entries {
		if !now.Before(entry.expires) {
			if entry.close != nil {
				entry.close()
			}
			delete(s.entries, key)
		}
	}
	if len(s.entries) >= limit {
		return "", false
	}
	entry := loginSession{principal: p, expires: now.Add(lifetime), terminal: &browserTerminal{}}
	if s.open != nil {
		entry.close = s.open(p, entry.expires)
	}
	s.entries[token] = entry
	return token, true
}
func (s *sessions) get(token string, now time.Time) (loginSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[token]
	if ok && !now.Before(entry.expires) {
		if entry.close != nil {
			entry.close()
		}
		delete(s.entries, token)
		return loginSession{}, false
	}
	return entry, ok
}
func (s *sessions) remove(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.entries[token]; ok && entry.close != nil {
		entry.close()
	}
	delete(s.entries, token)
}
func memberCookie(token string, secure bool, maxAge int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: maxAge}
}

// MemberHandler is enabled only on HTTPS or an explicitly selected local HTTP demo.
// Sessions are process-local, expire after twelve hours and are checked against
// the shared account generation on every request.
func MemberHandler(backend MemberBackend, secure bool, origin ...string) http.Handler {
	store := &sessions{entries: make(map[string]loginSession), open: backend.Open}
	routes := http.NewServeMux()
	routes.Handle("/", Handler(backend.GuestReader(), origin...))
	routes.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		showPage(w, r, webPage{Title: "會員登入", Login: true})
	})
	routes.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "登入資料不合法", http.StatusBadRequest)
			return
		}
		p, err := backend.Authenticate(r.Context(), r.PostForm.Get("name"), r.PostForm.Get("password"))
		if err != nil {
			showPage(w, r, webPage{Title: "會員登入", Login: true, Status: http.StatusUnauthorized, LoginError: "帳號或認證資料無效"})
			return
		}
		if old, err := r.Cookie(cookieName); err == nil {
			store.remove(old.Value)
		}
		token, ok := store.create(p, time.Now())
		if !ok {
			http.Error(w, "暫時無法登入", http.StatusServiceUnavailable)
			return
		}
		http.SetCookie(w, memberCookie(token, secure, int(sessionLifetime.Seconds())))
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	routes.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		if old, err := r.Cookie(cookieName); err == nil {
			store.remove(old.Value)
		}
		http.SetCookie(w, memberCookie("", secure, -1))
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	routes.HandleFunc("GET /online", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		names, err := backend.OnlineMembers(r.Context(), p)
		if err != nil {
			writingError(w, r, err)
			return
		}
		showPage(w, r, webPage{Title: "在線會員", Online: true, OnlineNames: names})
	}))
	if secure {
		registerBrowserTerminal(routes)
	}
	registerCommunication(routes, backend)
	registerWriting(routes, backend)
	registerReading(routes, backend)
	registerManagement(routes, backend)
	registerArchiveWrites(routes, backend)
	protected := http.NewCrossOriginProtection().Handler(routes)
	return withHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state := memberContext{}
		if cookie, err := r.Cookie(cookieName); err == nil {
			if entry, ok := store.get(cookie.Value, time.Now()); ok && backend.CheckSession(r.Context(), entry.principal) == nil {
				state.terminal = entry.terminal
				state.secure = secure
				state.principal = entry.principal
				state.reader = backend.MemberReader(entry.principal)
				state.library = backend
				state.moderation = backend
			} else {
				store.remove(cookie.Value)
				http.SetCookie(w, memberCookie("", secure, -1))
			}
		}
		protected.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), memberContextKey{}, state)))
	}))
}
