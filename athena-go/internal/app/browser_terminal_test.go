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
	if body := step("next"); !strings.Contains(body, "第 2/") {
		t.Fatal("missing next page")
	}
	if body := step("back"); !strings.Contains(body, "合成終端文章") {
		t.Fatal("missing return")
	}
}
