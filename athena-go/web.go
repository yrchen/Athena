package main

import (
	contentpkg "athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/storage/sqlite"
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"regexp"
	"strconv"
)

var webANSI = regexp.MustCompile("\x1b\\[[0-9;]*m")

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="zh-Hant-TW">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · 雅典娜 BBS</title>
<style>
:root { color-scheme: dark; background:#11151a; color:#e8ebf0; font: 1rem/1.65 system-ui,sans-serif }
body { max-width: 48rem; margin: 3rem auto; padding: 0 1.25rem }
nav { display:flex; flex-wrap:wrap; gap:1rem; border-bottom:1px solid #42505f; padding-bottom:.75rem }
a { color:#9de1cd; text-underline-offset:.18em }
a:focus-visible { outline:2px solid #fcd080; outline-offset:4px }
h1 { line-height:1.25; overflow-wrap:anywhere; margin-top:2rem }
ul { padding:0; list-style:none }
li a { display:block; padding:.7rem 0; border-bottom:1px solid #42505f; overflow-wrap:anywhere }
pre { white-space:pre-wrap; overflow-wrap:anywhere; font:inherit; padding:1rem; background:#1a2028 }
small { color:#c1cbd8 }
</style>
</head>
<body>
<nav aria-label="站內導覽"><a href="/">雅典娜 BBS</a>{{if .Board}}<a href="/boards/{{.Board}}">返回看板</a>{{end}}</nav>
<main>
<h1>{{.Title}}</h1>
{{if .Article}}<article>{{if .Byline}}<small>{{.Byline}}</small>{{end}}<pre>{{.Body}}</pre></article>
{{else}}<ul>{{range .Links}}<li><a href="{{.URL}}">{{.Title}}</a></li>{{else}}<li>目前沒有項目。</li>{{end}}</ul>{{end}}
</main>
</body>
</html>`))

type webLink struct {
	URL   string
	Title string
}

type webPage struct {
	Title   string
	Board   int64
	Article bool
	Byline  string
	Body    string
	Links   []webLink
}

func publicWeb(c *sqlite.Catalog) http.Handler {
	routes := http.NewServeMux()
	reader := c.Reader(board.GuestAccess)
	routes.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		items, err := reader.Boards(r.Context())
		showList(w, "公開看板", "/boards/", items, err)
	})
	routes.HandleFunc("GET /boards/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := positiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		entry, err := reader.Board(r.Context(), id)
		if errors.Is(err, board.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "暫時無法取得看板", http.StatusInternalServerError)
			return
		}
		items, err := reader.Articles(r.Context(), entry.ID)
		showList(w, entry.Title, "/articles/", items, err)
	})
	routes.HandleFunc("GET /articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := positiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		article, err := reader.Article(r.Context(), id)
		if errors.Is(err, board.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "暫時無法取得文章", http.StatusInternalServerError)
			return
		}
		showPage(w, webPage{
			Title: contentpkg.PlainText(article.Title), Board: article.BoardID, Article: true,
			Byline: article.Byline(), Body: contentpkg.PlainText(webANSI.ReplaceAllString(article.Body, "")),
		})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		routes.ServeHTTP(w, r)
	})
}

func showList(w http.ResponseWriter, title, prefix string, entries []contentpkg.Entry, err error) {
	if err != nil {
		http.Error(w, "暫時無法取得清單", http.StatusInternalServerError)
		return
	}
	page := webPage{Title: contentpkg.PlainText(title)}
	for _, entry := range entries {
		page.Links = append(page.Links, webLink{URL: prefix + strconv.FormatInt(entry.ID, 10), Title: contentpkg.PlainText(entry.Title)})
	}
	showPage(w, page)
}

func showPage(w http.ResponseWriter, page webPage) {
	var output bytes.Buffer
	if err := pageTemplate.Execute(&output, page); err != nil {
		http.Error(w, "暫時無法顯示頁面", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(output.Bytes())
}
