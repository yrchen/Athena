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

func TestWebBoardManagement(t *testing.T) {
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
	server := httptest.NewTLSServer(web.MemberHandler(c, true))
	defer server.Close()
	client := server.Client()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar = jar
	guestClient := &http.Client{Transport: client.Transport}
	post := func(path string, form url.Values, want string) {
		t.Helper()
		response, err := client.PostForm(server.URL+path, form)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), want) {
			t.Fatalf("POST %s status %d expected %q: %v", path, response.StatusCode, want, err)
		}
	}
	read := func(path, want string) string {
		t.Helper()
		response, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), want) {
			t.Fatalf("GET %s status %d expected %q: %v", path, response.StatusCode, want, err)
		}
		return string(body)
	}
	post("/login", url.Values{"name": {"operator"}, "password": {"synthetic administrator password"}}, "會員看板")
	post("/manage/board", url.Values{"title": {"合成看板"}, "visibility": {"public"}}, "合成看板")
	post("/boards/1/manage/metadata", url.Values{"name": {"Discussion"}, "title": {"合成新版看板"}, "category": {"合成分類"}, "description": {"合成說明"}, "status": {"active"}}, "合成新版看板")
	post("/boards/1/manage/moderator", url.Values{"name": {"reader"}, "action": {"on"}}, "合成新版看板")
	id, err := c.Post(ctx, member, 1, 0, "合成主文", "合成內文")
	if err != nil || id != 1 {
		t.Fatalf("post %d %v", id, err)
	}
	post("/logout", url.Values{}, "公開看板")
	post("/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, "會員看板")
	for _, tc := range []struct {
		action, reason string
		available      bool
	}{{"hide", "合成隱藏", false}, {"restore", "合成恢復", true}, {"delete", "合成刪除", false}, {"undelete", "合成復原", true}} {
		post("/articles/1/moderate", url.Values{"action": {tc.action}, "reason": {tc.reason}}, "合成主文")
		entries, err := c.GuestReader().Articles(ctx, 1)
		if err != nil || (len(entries) > 0) != tc.available {
			t.Fatalf("guest list after %s: %+v %v", tc.action, entries, err)
		}
		response, err := guestClient.Get(server.URL + "/boards/1")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), "合成新版看板") || strings.Contains(string(body), "合成主文") != tc.available {
			t.Fatalf("public web list after %s: HTTP %d %v", tc.action, response.StatusCode, err)
		}

	}
	audit := read("/articles/1/audit", "合成復原")
	if !strings.Contains(audit, "復原刪除") || !strings.Contains(audit, " UTC") {
		t.Fatal("audit display missing localized action or time")
	}
	events, err := c.ModerationLog(ctx, member, 1)
	if err != nil || len(events) != 4 {
		t.Fatalf("audit %+v %v", events, err)
	}
	post("/logout", url.Values{}, "公開看板")
	post("/login", url.Values{"name": {"operator"}, "password": {"synthetic administrator password"}}, "會員看板")
	post("/boards/1/manage/moderator", url.Values{"name": {"reader"}, "action": {"off"}}, "合成新版看板")
	post("/manage/staff", url.Values{"name": {"reader"}, "action": {"on"}}, "站務管理")
	post("/logout", url.Values{}, "公開看板")
	post("/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, "會員看板")
	read("/manage", "建立看板")
	page := read("/articles/1", "合成主文")
	if strings.Contains(page, `action="/articles/1/moderate"`) {
		t.Fatal("staff without board assignment should see audit, not moderation form")
	}
	read("/articles/1/audit", "合成復原")
	post("/logout", url.Values{}, "公開看板")
	post("/login", url.Values{"name": {"operator"}, "password": {"synthetic administrator password"}}, "會員看板")
	post("/manage/staff", url.Values{"name": {"reader"}, "action": {"off"}}, "站務管理")
	post("/logout", url.Values{}, "公開看板")
	post("/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, "會員看板")
	page = read("/articles/1", "合成主文")
	if strings.Contains(page, `href="/manage"`) || strings.Contains(page, `href="/articles/1/audit"`) {
		t.Fatal("ordinary member UI should omit management links")
	}
}
