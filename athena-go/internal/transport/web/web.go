package web

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"

	contentpkg "athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/communication"
	"athena-go/internal/reading"
	"athena-go/internal/transport"
)

//go:embed page.html
var pageHTML string

var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{"terminalCells": terminalCellRuns}).Parse(pageHTML))

type webLink struct {
	URL   string
	Title string
}

type webPage struct {
	PublicFeed                                                                             bool
	Terminal, TerminalAvailable, Retro                                                     bool
	TerminalPath                                                                           string
	Columns, Rows                                                                          int
	Communication                                                                          bool
	Messages                                                                               []communication.Message
	Online                                                                                 bool
	OnlineNames                                                                            []string
	Archive                                                                                bool
	ArchiveFolder, ArchiveParent                                                           int64
	ArchiveFolders                                                                         []webLink
	Title                                                                                  string
	Board                                                                                  int64
	BoardTitle                                                                             string
	Article                                                                                bool
	ArticleID                                                                              int64
	CanReply, CanReact                                                                     bool
	Inbox, MailView                                                                        bool
	Home, MailSent                                                                         bool
	MailBody, MailByline                                                                   string
	Byline                                                                                 string
	Body                                                                                   []articleRun
	Reactions                                                                              []webReaction
	Links                                                                                  []webLink
	Number                                                                                 int64
	Previous, Next                                                                         string
	Search                                                                                 bool
	SearchField, SearchQuery                                                               string
	Members, Login                                                                         bool
	Account, LoginError                                                                    string
	Status                                                                                 int
	Personal                                                                               bool
	Favorites, Collections                                                                 []webLink
	Reading                                                                                reading.State
	Staff, SystemAdmin, Manage, BoardManage, Audit, CanModerate, CanAudit, Hidden, Deleted bool
	Metadata                                                                               board.Metadata
	Events                                                                                 []auditEvent
}

func Handler(guest board.Reader, origin ...string) http.Handler {
	readerFor := func(r *http.Request) board.Reader {
		if state, ok := r.Context().Value(memberContextKey{}).(memberContext); ok && state.reader != nil {
			return state.reader
		}
		return guest
	}
	routes := http.NewServeMux()
	routes.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if _, err := guest.BoardsPage(r.Context(), 1); err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	registerPublicAPI(routes, guest)
	registerFeeds(routes, guest, origin)
	registerArchiveRead(routes, readerFor)
	registerGuestRetro(routes, guest)
	routes.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		number, ok := pageNumber(w, r)
		if !ok {
			return
		}
		items, err := readerFor(r).BoardsPage(r.Context(), number)
		showList(w, r, webPage{Title: "公開看板", Home: true, Number: number}, "/boards/", items, err)
	})
	routes.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		params, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			http.Error(w, "搜尋條件不合法", http.StatusBadRequest)
			return
		}
		page := webPage{Title: "搜尋", Search: true, SearchField: params.Get("field"), SearchQuery: params.Get("q")}
		if !params.Has("q") {
			showPage(w, r, page)
			return
		}
		search, err := (board.Search{Field: page.SearchField, Query: page.SearchQuery}).Validate()
		if err != nil {
			http.Error(w, "搜尋條件不合法", http.StatusBadRequest)
			return
		}
		number, ok := pageNumber(w, r)
		if !ok {
			return
		}
		page.Number = number
		items, err := readerFor(r).SearchPage(r.Context(), search, number)
		prefix := "/articles/"
		if search.Field == "board" {
			prefix = "/boards/"
		}
		showList(w, r, page, prefix, items, err)
	})
	routes.HandleFunc("GET /boards/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		entry, err := readerFor(r).Board(r.Context(), id)
		if errors.Is(err, board.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "暫時無法取得看板", http.StatusInternalServerError)
			return
		}
		number, ok := pageNumber(w, r)
		if !ok {
			return
		}
		items, err := readerFor(r).ArticlesPage(r.Context(), entry.ID, number)
		_, publicErr := guest.Board(r.Context(), id)
		showList(w, r, webPage{Title: contentpkg.PlainText(entry.Title), Board: entry.ID, Number: number, PublicFeed: publicErr == nil}, "/articles/", items, err)
	})
	routes.HandleFunc("GET /articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		article, err := readerFor(r).Article(r.Context(), id)
		if errors.Is(err, board.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "暫時無法取得文章", http.StatusInternalServerError)
			return
		}
		entry, err := readerFor(r).Board(r.Context(), article.BoardID)
		if errors.Is(err, board.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "暫時無法取得看板", http.StatusInternalServerError)
			return
		}
		reactions, err := readerFor(r).Reactions(r.Context(), id)
		if errors.Is(err, board.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "暫時無法取得推文", http.StatusInternalServerError)
			return
		}
		showPage(w, r, webPage{
			Reactions:  renderReactions(reactions),
			BoardTitle: contentpkg.PlainText(entry.Title),
			Title:      contentpkg.PlainText(article.Title), Board: article.BoardID, Article: true,
			Byline: article.Byline(), Body: renderArticle(article.Body), ArticleID: article.ID, CanReply: article.ReplyTo == nil && !article.Deleted && !article.Hidden, CanReact: !article.Deleted, Hidden: article.Hidden, Deleted: article.Deleted,
		})
	})
	return withHeaders(routes)
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func pageNumber(w http.ResponseWriter, r *http.Request) (int64, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "頁碼不合法", http.StatusBadRequest)
		return 0, false
	}
	values, exists := query["page"]
	if !exists {
		return 1, true
	}
	if len(values) == 1 {
		number, err := strconv.ParseInt(values[0], 10, 64)
		if err == nil {
			if _, err := board.PageOffset(number); err == nil {
				return number, true
			}
		}
	}
	http.Error(w, "頁碼不合法", http.StatusBadRequest)
	return 0, false
}

func pageURL(r *http.Request, number int64) string {
	query := r.URL.Query()
	query.Set("page", strconv.FormatInt(number, 10))
	return r.URL.Path + "?" + query.Encode()
}

func showList(w http.ResponseWriter, r *http.Request, page webPage, prefix string, items board.Page, err error) {
	if err != nil {
		http.Error(w, "暫時無法取得清單", http.StatusInternalServerError)
		return
	}
	if page.Number > 1 && len(items.Entries) == 0 {
		http.NotFound(w, r)
		return
	}
	if page.Number > 1 {
		page.Previous = pageURL(r, page.Number-1)
	}
	if items.HasNext {
		page.Next = pageURL(r, page.Number+1)
	}
	for _, entry := range items.Entries {
		page.Links = append(page.Links, webLink{URL: prefix + strconv.FormatInt(entry.ID, 10), Title: contentpkg.PlainText(entry.Title)})
	}
	showPage(w, r, page)
}

func showPage(w http.ResponseWriter, r *http.Request, page webPage) {
	if state, ok := r.Context().Value(memberContextKey{}).(memberContext); ok {
		page.Members = true
		page.TerminalAvailable = state.secure
		page.Account = state.principal.Name
		page.Staff = state.principal.Staff
		page.SystemAdmin = state.principal.SystemAdmin
		if (page.Article || page.Archive) && state.moderation != nil {
			can, err := state.moderation.CanModerate(r.Context(), state.principal, page.Board)
			if err != nil {
				writingError(w, r, err)
				return
			}
			page.CanModerate = can
			page.CanAudit = can || page.Staff
		}
		if page.Article && state.library != nil {
			readingState, err := state.library.ReadingState(r.Context(), state.principal, page.ArticleID)
			if err != nil {
				writingError(w, r, err)
				return
			}
			page.Reading = readingState
		}
		if page.Account != "" && page.Home {
			page.Title = "會員看板"
		}
	}
	var output bytes.Buffer
	if err := pageTemplate.Execute(&output, page); err != nil {
		http.Error(w, "暫時無法顯示頁面", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if page.Status != 0 {
		w.WriteHeader(page.Status)
	}
	w.Write(output.Bytes())
}
