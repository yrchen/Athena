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

func TestWebMemberWriting(t *testing.T) {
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
	if _, err := c.CreateBoard(ctx, op, "合成看板", true); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(web.MemberHandler(c, true))
	defer server.Close()
	client := server.Client()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar = jar
	post := func(path string, form url.Values, expected string) {
		t.Helper()
		response, err := client.PostForm(server.URL+path, form)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != http.StatusOK || !strings.Contains(string(body), expected) {
			t.Fatalf("%s status %d, expected %q: %v", path, response.StatusCode, expected, err)
		}
	}
	read := func(path string) string {
		t.Helper()
		response, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("read %s: %d %v", path, response.StatusCode, err)
		}
		return string(body)
	}
	if strings.Contains(read("/boards/1"), `action="/boards/1/post"`) {
		t.Fatal("guest should have read-only UI")
	}
	post("/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, "會員看板")
	if !strings.Contains(read("/boards/1"), `action="/boards/1/post"`) {
		t.Fatal("missing member post form")
	}
	invalid, err := client.PostForm(server.URL+"/boards/1/post", url.Values{"title": {""}, "body": {"合成內文"}})
	if err != nil {
		t.Fatal(err)
	}
	invalid.Body.Close()
	if invalid.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid title status %d", invalid.StatusCode)
	}
	post("/boards/1/post", url.Values{"title": {"合成主文"}, "body": {"合成原文"}}, "合成原文")
	post("/articles/1/reply", url.Values{"body": {"合成回覆"}}, "合成回覆")
	for _, item := range []struct{ kind, body string }{{"push", "合成推文"}, {"boo", "合成噓文"}, {"comment", "合成留言"}} {
		post("/articles/1/react", url.Values{"kind": {item.kind}, "body": {item.body}}, item.body)
	}
	reactions, err := c.MemberReader(member).Reactions(ctx, 1)
	if err != nil || len(reactions) != 3 {
		t.Fatalf("reactions %+v %v", reactions, err)
	}
	post("/mail/send", url.Values{"recipient": {"operator"}, "subject": {"合成信件"}, "body": {"合成信內文"}}, "站內信已寄送。")
	items, err := c.MemberReader(member).Articles(ctx, 1)
	if err != nil || len(items) != 2 {
		t.Fatalf("articles %+v %v", items, err)
	}
	inbox, err := c.Inbox(ctx, op)
	if err != nil || len(inbox) != 1 || inbox[0].Title != "合成信件" {
		t.Fatalf("inbox %+v %v", inbox, err)
	}
	post("/logout", url.Values{}, "公開看板")
	post("/login", url.Values{"name": {"operator"}, "password": {"synthetic administrator password"}}, "會員看板")
	if err := c.AssignModerator(ctx, op, 1, op.Name); err != nil {
		t.Fatal(err)
	}
	if err := c.Moderate(ctx, op, 1, true, "合成隱藏原因"); err != nil {
		t.Fatal(err)
	}
	hidden := read("/articles/1")
	if strings.Contains(hidden, `action="/articles/1/reply"`) {
		t.Error("hidden article should not offer reply")
	}
	if err := c.Moderate(ctx, op, 1, false, "合成恢復原因"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteArticle(ctx, op, 1, true, "合成刪除原因"); err != nil {
		t.Fatal(err)
	}
	deleted := read("/articles/1")
	if strings.Contains(deleted, `action="/articles/1/react"`) {
		t.Error("deleted article should not offer reaction")
	}
	response, err := client.Get(server.URL + "/mail/1")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), "合成信內文") {
		t.Fatalf("mail %d %v", response.StatusCode, err)
	}
}
