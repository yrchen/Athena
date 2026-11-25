package web

import (
	"encoding/xml"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/transport"
)

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
}
type atomEntry struct {
	ID      string   `xml:"id"`
	Title   string   `xml:"title"`
	Updated string   `xml:"updated"`
	Link    atomLink `xml:"link"`
	Author  string   `xml:"author>name"`
}
type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	XMLNS   string      `xml:"xmlns,attr"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated string      `xml:"updated"`
	Links   []atomLink  `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}
type rssItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	GUID    string `xml:"guid"`
	PubDate string `xml:"pubDate,omitempty"`
}
type rssChannel struct {
	Title       string     `xml:"title"`
	Link        string     `xml:"link"`
	Description string     `xml:"description"`
	Items       []rssItem  `xml:"item"`
	Links       []atomLink `xml:"atom:link"`
}
type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	AtomNS  string     `xml:"xmlns:atom,attr"`
	Channel rssChannel `xml:"channel"`
}

func feedURL(r *http.Request, path string, origin []string) string {
	if len(origin) > 0 && origin[0] != "" {
		return origin[0] + path
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: r.Host, Path: path}).String()
}
func registerFeeds(routes *http.ServeMux, guest board.Reader, origin []string) {
	for _, format := range []string{"atom", "rss"} {
		routes.HandleFunc("GET /boards/{id}/"+format+".xml", func(w http.ResponseWriter, r *http.Request) {
			id, err := transport.PositiveID(r.PathValue("id"))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			n, ok := pageNumber(w, r)
			if !ok {
				return
			}
			b, err := guest.Board(r.Context(), id)
			if err != nil {
				writingError(w, r, err)
				return
			}
			page, err := guest.ArticlesPage(r.Context(), id, n)
			if err != nil {
				writingError(w, r, err)
				return
			}
			if n > 1 && len(page.Entries) == 0 {
				http.NotFound(w, r)
				return
			}
			title := article.PlainText(b.Title)
			base := feedURL(r, "/boards/"+strconv.FormatInt(id, 10), origin)
			self := feedURL(r, r.URL.Path, origin) + "?page=" + strconv.FormatInt(n, 10)
			atom := atomFeed{XMLNS: "http://www.w3.org/2005/Atom", ID: base, Title: title, Updated: time.Unix(0, 0).UTC().Format(time.RFC3339), Links: []atomLink{{base, "alternate"}, {self, "self"}}}
			if page.HasNext {
				atom.Links = append(atom.Links, atomLink{feedURL(r, r.URL.Path, origin) + "?page=" + strconv.FormatInt(n+1, 10), "next"})
			}
			if n > 1 {
				atom.Links = append(atom.Links, atomLink{feedURL(r, r.URL.Path, origin) + "?page=" + strconv.FormatInt(n-1, 10), "previous"})
			}
			rss := rssFeed{Version: "2.0", AtomNS: "http://www.w3.org/2005/Atom", Channel: rssChannel{Title: title, Link: base, Description: "雅典娜 BBS 公開文章", Links: atom.Links[1:]}}
			for _, entry := range page.Entries {
				item, err := guest.Article(r.Context(), entry.ID)
				if err != nil {
					writingError(w, r, err)
					return
				}
				link := feedURL(r, "/articles/"+strconv.FormatInt(item.ID, 10), origin)
				updated := time.Unix(0, 0).UTC()
				date := ""
				if item.CreatedAt != nil {
					updated = time.Unix(*item.CreatedAt, 0).UTC()
					date = updated.Format(time.RFC1123Z)
				}
				stamp := updated.Format(time.RFC3339)
				if stamp > atom.Updated {
					atom.Updated = stamp
				}
				atom.Entries = append(atom.Entries, atomEntry{link, article.PlainText(item.Title), stamp, atomLink{link, "alternate"}, article.PlainText(item.Author)})
				rss.Channel.Items = append(rss.Channel.Items, rssItem{article.PlainText(item.Title), link, link, date})
			}
			var value any = atom
			contentType := "application/atom+xml"
			if format == "rss" {
				value = rss
				contentType = "application/rss+xml"
			}
			data, err := xml.Marshal(value)
			if err != nil {
				writingError(w, r, err)
				return
			}
			w.Header().Set("Content-Type", contentType+"; charset=utf-8")
			_, _ = w.Write(append([]byte(xml.Header), data...))
		})
	}
}
