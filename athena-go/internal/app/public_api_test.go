package app

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"athena-go/internal/transport/web"
)

func TestPublicAPI(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateBoard(ctx, op, "Synthetic public", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateBoard(ctx, op, "Synthetic members", false); err != nil {
		t.Fatal(err)
	}
	handler := web.Handler(c.GuestReader())
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "https://example.org/api/v1/boards", nil))
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	var response struct {
		Entries []struct {
			ID         int64
			Title, URL string
		}
		Page int64
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Page != 1 || len(response.Entries) != 1 || response.Entries[0].Title != "Synthetic public" || response.Entries[0].URL != "/boards/1" {
		t.Fatalf("list %+v", response)
	}
}

func TestPublicFeeds(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	boardID, err := c.CreateBoard(ctx, op, "Synthetic public", true)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 21; i++ {
		if _, err := c.Post(ctx, op, boardID, 0, "Synthetic article", "Synthetic body"); err != nil {
			t.Fatal(err)
		}
	}
	handler := web.Handler(c.GuestReader())
	for _, format := range []string{"atom", "rss"} {
		for _, page := range []string{"1", "2"} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", "https://example.org/boards/1/"+format+".xml?page="+page, nil))
			if w.Code != 200 {
				t.Fatalf("%s page %s: %d", format, page, w.Code)
			}
			var document struct {
				Entries []struct {
					ID string `xml:"id"`
				} `xml:"entry"`
				Channel struct {
					Items []struct {
						Link string `xml:"link"`
					} `xml:"item"`
				} `xml:"channel"`
			}
			if err := xml.Unmarshal(w.Body.Bytes(), &document); err != nil {
				t.Fatal(err)
			}
			count := len(document.Entries) + len(document.Channel.Items)
			want := 20
			if page == "2" {
				want = 1
			}
			if count != want {
				t.Fatalf("%s page %s: %d", format, page, count)
			}
			if !strings.Contains(w.Body.String(), "https://example.org/articles/") {
				t.Fatal("missing stable article links")
			}
		}
	}
}

func TestPublicFeedOriginAndPageBounds(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	boardID, err := c.CreateBoard(ctx, op, "Synthetic public", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, op, boardID, 0, "Synthetic article", "Synthetic body"); err != nil {
		t.Fatal(err)
	}
	handler := web.Handler(c.GuestReader(), "https://public.example.org")
	for _, path := range []string{"/boards/1/atom.xml", "/boards/1/rss.xml"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://backend.example.org"+path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "https://public.example.org/articles/1") || strings.Contains(w.Body.String(), "backend.example.org") {
			t.Fatalf("origin %s: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/api/v1/boards?page=2", "/api/v1/boards/1/articles?page=2", "/boards/1/atom.xml?page=2", "/boards/1/rss.xml?page=2"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "https://example.org"+path, nil))
		if w.Code != 404 {
			t.Fatalf("page bounds %s: %d", path, w.Code)
		}
	}
}

func TestPublicAPIArticleAndMemberView(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	addTestMember(t, c, op, "reader")
	boardID, err := c.CreateBoard(ctx, op, "Synthetic public", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateBoard(ctx, op, "Synthetic members", false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, op, boardID, 0, "Synthetic article", "Synthetic body"); err != nil {
		t.Fatal(err)
	}
	handler := web.MemberHandler(c, true)
	request := func(method, path string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.org"+path, strings.NewReader(form.Encode()))
		if form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	login := request("POST", "/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, nil)
	if login.Code != 303 {
		t.Fatalf("login %d", login.Code)
	}
	cookie := login.Result().Cookies()[0]
	guest := request("GET", "/api/v1/boards", nil, nil)
	member := request("GET", "/api/v1/boards", nil, cookie)
	if guest.Code != 200 || member.Code != 200 || guest.Body.String() != member.Body.String() {
		t.Fatal("public list changed on login")
	}
	detail := request("GET", "/api/v1/articles/1", nil, cookie)
	if detail.Code != 200 {
		t.Fatalf("article %d", detail.Code)
	}
	var article struct {
		ID                int64
		URL, Body, Author string
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &article); err != nil || article.ID != 1 || article.URL != "/articles/1" || article.Body != "Synthetic body" || article.Author != "operator" {
		t.Fatalf("article %+v %v", article, err)
	}
	page := request("GET", "/boards/2", nil, cookie)
	if page.Code != 200 || strings.Contains(page.Body.String(), "/boards/2/atom.xml") {
		t.Fatal("member board feed link")
	}
}
