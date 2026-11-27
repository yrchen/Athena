package app

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"athena-go/internal/transport/web"
)

func TestBrowserTerminal(t *testing.T) {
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
	member := addTestMember(t, c, op, "reader")
	board, err := c.CreateBoard(ctx, op, "合成終端看板", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, member, board, 0, "合成終端文章", strings.Repeat("合成閱讀內容\n", 30)); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(web.MemberHandler(c, true))
	defer server.Close()
	client := server.Client()
	client.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	read := func(response *http.Response, err error, want int) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("status %d want %d: %v", response.StatusCode, want, err)
		}
		return string(body)
	}
	response, err := client.PostForm(server.URL+"/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}})
	read(response, err, 200)
	response, err = client.Get(server.URL + "/retro")
	if body := read(response, err, 200); strings.Contains(body, "合成終端看板") || !strings.Contains(body, "公開看板") || strings.Contains(body, `href="/terminal" aria-current="page"`) {
		t.Fatal("retro mode must use guest visibility even with member login")
	}
	response, err = client.Get(server.URL + "/terminal")
	if body := read(response, err, 200); !strings.Contains(body, "合成終端看板") {
		t.Fatal("missing board")
	}
	step := func(key string) string {
		t.Helper()
		r, e := client.PostForm(server.URL+"/terminal", url.Values{"key": {key}, "columns": {"40"}, "rows": {"10"}})
		return read(r, e, 200)
	}
	if body := step("open"); !strings.Contains(body, "合成終端文章") {
		t.Fatal("missing article")
	}
	if body := step("open"); !strings.Contains(body, "合成閱讀內容") || !strings.Contains(body, `value="40"`) || !strings.Contains(body, `value="10"`) {
		t.Fatal("missing content or size")
	}
	if body := step("next"); !strings.Contains(body, `>第</span> 2/`) {
		t.Fatal("missing next page")
	}
	if body := step("back"); !strings.Contains(body, "合成終端文章") {
		t.Fatal("missing return")
	}
}

func TestGuestRetroReading(t *testing.T) {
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
	public, err := c.CreateBoard(ctx, op, "合成公開看板", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateBoard(ctx, op, "合成會員限定看板", false); err != nil {
		t.Fatal(err)
	}
	post, err := c.Post(ctx, op, public, 0, "合成公開文章", strings.Repeat("合成閱讀內容\n", 40))
	if err != nil {
		t.Fatal(err)
	}
	late, err := c.Post(ctx, op, public, 0, "合成稍後隱藏文章", "合成稍後隱藏內容")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := c.Post(ctx, op, public, 0, "合成隱藏文章", "合成隱藏內容")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AssignModerator(ctx, op, public, op.Name); err != nil {
		t.Fatal(err)
	}
	folder, err := c.CreateFolder(ctx, op, public, 0, "合成精華分類")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetArchivedArticle(ctx, op, public, folder, post, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Moderate(ctx, op, hidden, true, "合成驗收"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(web.Handler(c.GuestReader()))
	defer server.Close()
	newClient := func() *http.Client {
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Client{Jar: jar}
	}
	client, other := newClient(), newClient()
	read := func(response *http.Response, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("status %d: %s (%v)", response.StatusCode, body, err)
		}
		return string(body)
	}
	check := func(body string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("missing %q", want)
			}
		}
		for _, forbidden := range []string{"合成會員限定看板", "合成隱藏文章", "合成隱藏內容"} {
			if strings.Contains(body, forbidden) {
				t.Errorf("unexpected %q", forbidden)
			}
		}
	}
	check(read(client.Get(server.URL+"/")), `href="/retro"`)
	check(read(client.Get(server.URL+"/retro")), "公開看板", "合成公開看板", `value="80"`, `value="24"`, `action="/retro"`, `id="terminal-screen"`, `class="retro"`, `--columns:80;--rows:24`, `href="/">現代閱讀`)
	step := func(key string) string {
		return read(client.PostForm(server.URL+"/retro", url.Values{"key": {key}, "columns": {"80"}, "rows": {"24"}}))
	}
	check(step("open"), "合成公開文章", "合成稍後隱藏文章")
	if err := c.Moderate(ctx, op, late, true, "合成驗收"); err != nil {
		t.Fatal(err)
	}
	if body := read(client.Get(server.URL + "/retro")); strings.Contains(body, "合成稍後隱藏文章") {
		t.Fatal("hidden title retained in guest list")
	}
	check(read(other.Get(server.URL+"/retro")), "合成公開看板")
	check(step("open"), "合成閱讀內容", `>第</span> 1/`)
	check(step("next"), `>第</span> 2/`)
	check(step("back"), "合成公開文章")
	check(step("archive"), "合成精華分類")
	check(step("open"), "合成公開文章")
	check(step("back"), "合成精華分類")
	check(step("back"), "合成公開文章")
	check(step("back"), "合成公開看板")
	check(step("categories"), "全部看板")
	check(step("open"), "合成公開看板")
	check(read(client.PostForm(server.URL+"/retro", url.Values{"key": {"search"}, "field": {"2"}, "query": {"合成公開文章"}, "columns": {"80"}, "rows": {"24"}})), "合成公開文章", "搜尋結果")
	check(step("quit"), `href="/retro"`, "公開看板")
	check(read(client.Get(server.URL+"/retro")), "合成公開看板")
}
