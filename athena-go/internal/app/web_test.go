package app

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/transport/web"
)

func TestWebUsesPublicReadRules(t *testing.T) {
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
	public, err := c.CreateBoard(ctx, op, "公開版面", true)
	if err != nil {
		t.Fatal(err)
	}
	private, err := c.CreateBoard(ctx, op, "會員專用", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AssignModerator(ctx, op, public, op.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, op, public, 0, "公開主文", "<script>合成資料</script>"); err != nil {
		t.Fatal(err)
	}
	hidden, err := c.Post(ctx, op, public, 0, "隱藏主文", "合成隱藏資料")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Moderate(ctx, op, hidden, true, "測試"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, op, private, 0, "會員主文", "合成會員資料"); err != nil {
		t.Fatal(err)
	}
	handler := web.Handler(c.GuestReader())
	for _, tc := range []struct {
		path     string
		status   int
		contains string
		excludes string
	}{
		{"/", http.StatusOK, "公開版面", "會員專用"},
		{"/boards/1", http.StatusOK, "公開主文", "隱藏主文"},
		{"/boards/2", http.StatusNotFound, "", "會員專用"},
		{"/articles/1", http.StatusOK, "&lt;script&gt;", "<script>"},
		{"/articles/2", http.StatusNotFound, "", "合成隱藏資料"},
		{"/articles/3", http.StatusNotFound, "", "合成會員資料"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			body := response.Body.String()
			if response.Code != tc.status || !strings.Contains(body, tc.contains) || strings.Contains(body, tc.excludes) {
				t.Fatalf("HTTP %d: %s", response.Code, body)
			}
		})
	}
}

func TestWebPublicNavigation(t *testing.T) {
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
	id, err := c.CreateBoard(ctx, op, "合成看板", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, op, id, 0, "合成文章", "繁體中文內文"); err != nil {
		t.Fatal(err)
	}
	handler := web.Handler(c.GuestReader())
	for _, tc := range []struct {
		path     string
		expected []string
	}{
		{"/", []string{`href="#main"`, `id="main"`, `href="/boards/1"`, "合成看板"}},
		{"/boards/1", []string{`aria-current="page"`, `href="/articles/1"`, "合成看板"}},
		{"/articles/1", []string{`href="/boards/1"`, "合成看板", "合成文章", "繁體中文內文"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("HTTP %d", w.Code)
			}
			for _, expected := range tc.expected {
				if !strings.Contains(w.Body.String(), expected) {
					t.Errorf("missing %q", expected)
				}
			}
		})
	}
}

func TestWebArticlePresentation(t *testing.T) {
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
	id, err := c.CreateBoard(ctx, op, "合成看板", true)
	if err != nil {
		t.Fatal(err)
	}
	post, err := c.Post(ctx, op, id, 0, "合成文章", "\x1b[31;1m紅色中文\x1b[0m\n普通文字 https://example.org/read。接續中文 https://example.org/topic_(guide) https://example.org/\x1b[32mcolor\x1b[0m/path")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		kind article.Evaluation
		body string
	}{{article.Push, "合成推文"}, {article.Boo, "合成噓文"}, {article.Comment, "合成留言"}} {
		if _, err := c.React(ctx, op, post, item.kind, item.body); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	web.Handler(c.GuestReader()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP %d", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{`<span style="color:#ef7777;font-weight:700;"><span class="double-cell" style="--cells:8">紅色中文</span></span><span>` + "\n" + `<span class="double-cell" style="--cells:8">普通文字</span>`, `href="https://example.org/read"`, `href="https://example.org/topic_%28guide%29"`, `href="https://example.org/color/path"`, "operator", " UTC", "推文", "合成推文", "合成噓文", "合成留言", "<strong>推</strong>", "<strong>噓</strong>", "<strong>留言</strong>"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, "\x1b") {
		t.Error("raw ANSI in rendered page")
	}
	if strings.Index(body, "</pre>") > strings.Index(body, "合成留言") {
		t.Error("reaction rendered in original text")
	}
}

func TestWebArticleKeepsTerminalArt(t *testing.T) {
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
	id, err := c.CreateBoard(ctx, op, "合成圖案看板", true)
	if err != nil {
		t.Fatal(err)
	}
	art := "+--------+\n|  中文  |\n+--------+"
	styledArt := art + "\n\x1b[4m底線\x1b[0m　\x1b[9m刪除線\x1b[0m"
	if _, err := c.Post(ctx, op, id, 0, "合成圖案", styledArt); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	web.Handler(c.GuestReader()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/1", nil))
	body := html.UnescapeString(w.Body.String())
	for _, want := range []string{`<pre class="article-art">`, `<span class="double-cell" style="--cells:4">中文</span>`, `.article-art { white-space:pre; overflow-wrap:normal; overflow-x:auto;`, `monospace`, `text-decoration:inherit;`, `<span style="text-decoration:underline ;"><span class="double-cell" style="--cells:4">底線</span></span>`, `<span style="text-decoration:line-through;"><span class="double-cell" style="--cells:6">刪除線</span></span>`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if text := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(body, ""); !strings.Contains(text, art) || !strings.Contains(text, "底線　刪除線") {
		t.Error("article visual text changed")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}

func TestWebBoundedPagination(t *testing.T) {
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
	for i := 1; i <= 21; i++ {
		if _, err := c.CreateBoard(ctx, op, fmt.Sprintf("合成看板%02d", i), true); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 41; i++ {
		if _, err := c.Post(ctx, op, 1, 0, fmt.Sprintf("合成文章%02d", i), "合成內文"); err != nil {
			t.Fatal(err)
		}
	}
	reader := c.GuestReader()
	for n := int64(1); n <= 3; n++ {
		page, err := reader.ArticlesPage(ctx, 1, n)
		if err != nil {
			t.Fatal(err)
		}
		wantCount := 20
		if n == 3 {
			wantCount = 1
		}
		if len(page.Entries) != wantCount || page.HasNext != (n < 3) {
			t.Fatalf("page %d: %+v", n, page)
		}
		for i, entry := range page.Entries {
			if entry.ID != (n-1)*20+int64(i)+1 {
				t.Fatalf("page %d out of order: %+v", n, entry)
			}
		}
	}
	handler := web.Handler(reader)
	for _, tc := range []struct {
		path               string
		code               int
		contains, excludes []string
	}{
		{"/", 200, []string{"合成看板01", "合成看板20", `href="/?page=2"`}, []string{"合成看板21", "上一頁"}},
		{"/?page=2", 200, []string{"合成看板21", "上一頁"}, []string{"合成看板20", "下一頁"}},
		{"/?page=3", 404, nil, nil},
		{"/boards/1?page=2", 200, []string{"合成文章21", "合成文章40", "上一頁", "下一頁"}, []string{"合成文章20", "合成文章41"}},
		{"/boards/1?page=3", 200, []string{"合成文章41", `href="/articles/41"`}, []string{"下一頁", "合成文章40"}},
		{"/boards/1?page=4", 404, nil, nil},
		{"/boards/2", 200, []string{"目前沒有項目"}, []string{"下一頁", "上一頁"}},
		{"/articles/41", 200, []string{"合成文章41"}, nil},
		{"/?page=0", 400, nil, nil},
		{"/?page=abc", 400, nil, nil},
		{"/?page=%ZZ", 400, nil, nil},
		{"/?page=9223372036854775807", 400, nil, nil},
		{"/?page=2&page=3", 400, nil, nil},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != tc.code {
				t.Errorf("HTTP %d want %d", w.Code, tc.code)
			}
			body := w.Body.String()
			for _, want := range tc.contains {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, bad := range tc.excludes {
				if strings.Contains(body, bad) {
					t.Errorf("unexpected %q", bad)
				}
			}
		})
	}
}

func TestWebSharedSearch(t *testing.T) {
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
	id, err := c.CreateBoard(ctx, op, "繁中討論", true)
	if err != nil {
		t.Fatal(err)
	}
	post, err := c.Post(ctx, op, id, 0, "春日合成標題", "海邊合成內文")
	if err != nil {
		t.Fatal(err)
	}
	entry, err := c.GuestReader().Article(ctx, post)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Unix(*entry.CreatedAt, 0).UTC().Format("2006-01-02")
	handler := web.Handler(c.GuestReader())
	for _, tc := range []struct{ field, q, expected string }{{"board", "繁中", "繁中討論"}, {"board", "board-1", "繁中討論"}, {"title", "春日", "春日合成標題"}, {"author", "operator", "春日合成標題"}, {"body", "海邊", "春日合成標題"}, {"date", day, "春日合成標題"}, {"body", "找不到", "目前沒有項目"}} {
		t.Run(tc.field+tc.q, func(t *testing.T) {
			w := httptest.NewRecorder()
			path := "/search?" + url.Values{"field": {tc.field}, "q": {tc.q}}.Encode()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != 200 || !strings.Contains(w.Body.String(), tc.expected) {
				t.Fatalf("HTTP %d: expected %q", w.Code, tc.expected)
			}
		})
	}
}

func TestSharedSearchPages(t *testing.T) {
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
	public, err := c.CreateBoard(ctx, op, "公開討論", true)
	if err != nil {
		t.Fatal(err)
	}
	members, err := c.CreateBoard(ctx, op, "會員討論", false)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 21; i++ {
		if _, err := c.Post(ctx, op, public, 0, fmt.Sprintf("合成公開%02d", i), "合成關鍵字"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Post(ctx, op, members, 0, "合成會員文章", "合成關鍵字"); err != nil {
		t.Fatal(err)
	}
	search := board.Search{Field: "body", Query: "合成關鍵字"}
	for _, tc := range []struct {
		reader board.Reader
		want   int
	}{{c.GuestReader(), 1}, {c.MemberReader(op), 2}} {
		first, err := tc.reader.SearchPage(ctx, search, 1)
		if err != nil || len(first.Entries) != 20 || !first.HasNext {
			t.Fatalf("first: %+v %v", first, err)
		}
		second, err := tc.reader.SearchPage(ctx, search, 2)
		if err != nil || len(second.Entries) != tc.want || second.HasNext {
			t.Fatalf("second: %+v %v", second, err)
		}
		if second.Entries[0].Title != "合成公開21" {
			t.Fatalf("order: %+v", second)
		}
	}
	handler := web.Handler(c.GuestReader())
	q := url.Values{"field": {"body"}, "q": {"合成關鍵字"}}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/search?"+q.Encode(), nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "下一頁") {
		t.Fatalf("first page %d", w.Code)
	}
	q.Set("page", "2")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/search?"+q.Encode(), nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "合成公開21") || !strings.Contains(w.Body.String(), "上一頁") {
		t.Fatalf("second page %d", w.Code)
	}
}
