package app

import (
	"io"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"athena-go/internal/reading"
	"athena-go/internal/transport/web"

	"golang.org/x/crypto/ssh"
)

func TestPersonalReadingPersists(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "reading.sqlite")
	c, err := openStation(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	member := addTestMember(t, c, op, "reader")
	id, err := c.CreateBoard(ctx, op, "合成看板", true)
	if err != nil {
		t.Fatal(err)
	}
	post, err := c.Post(ctx, op, id, 0, "合成文章", "合成內文")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetSaved(ctx, member, reading.Favorite, id, true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSaved(ctx, member, reading.Collection, post, true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetRead(ctx, member, post, true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetProgress(ctx, member, post, 42); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c, err = openStation(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, kind := range []reading.Kind{reading.Favorite, reading.Collection} {
		items, err := c.Saved(ctx, member, kind)
		if err != nil || len(items) != 1 {
			t.Fatalf("saved %s: %+v %v", kind, items, err)
		}
		own, err := c.Saved(ctx, op, kind)
		if err != nil || len(own) != 0 {
			t.Fatalf("new member's %s list: %+v %v", kind, own, err)
		}
	}
	state, err := c.ReadingState(ctx, member, post)
	if err != nil || state != (reading.State{Read: true, Progress: 42}) {
		t.Fatalf("state %+v %v", state, err)
	}
	own, err := c.ReadingState(ctx, op, post)
	if err != nil || own != (reading.State{}) {
		t.Fatalf("new reading state %+v %v", own, err)
	}
}

func TestPersonalReadingAcrossSSHAndWeb(t *testing.T) {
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
	id, err := c.CreateBoard(ctx, op, "合成看板", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, op, id, 0, "合成文章", "合成內文"); err != nil {
		t.Fatal(err)
	}
	sshClient, err := testSSH(t, c)("reader", ssh.Password("synthetic member password"))
	if err != nil {
		t.Fatal(err)
	}
	defer sshClient.Close()
	term := openTestConsole(t, sshClient)
	command := func(cmd, want string) {
		t.Helper()
		term.send(cmd)
		if got := term.through("> "); !strings.Contains(got, want) {
			t.Fatalf("SSH %s: %q", cmd, got)
		}
	}
	command("favorite 1 on", "已更新個人閱讀")
	command("collect 1 on", "已更新個人閱讀")
	command("progress 1 42", "已更新閱讀進度")
	server := httptest.NewTLSServer(web.MemberHandler(c, true))
	defer server.Close()
	client := server.Client()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar = jar
	post := func(path string, form url.Values, want string) {
		t.Helper()
		response, err := client.PostForm(server.URL+path, form)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), want) {
			t.Fatalf("POST %s status %d, want %q: %v", path, response.StatusCode, want, err)
		}
	}
	read := func(path string, wants ...string) {
		t.Helper()
		response, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("GET %s status %d: %v", path, response.StatusCode, err)
		}
		for _, want := range wants {
			if !strings.Contains(string(body), want) {
				t.Errorf("missing %q", want)
			}
		}
	}
	post("/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, "會員看板")
	read("/reading", "合成看板", "合成文章")
	read("/articles/1", "未讀 · 閱讀進度 42%")
	post("/articles/1/reading", url.Values{"action": {"read"}}, "已讀 · 閱讀進度 42%")
	post("/articles/1/reading", url.Values{"action": {"progress"}, "progress": {"75"}}, "已讀 · 閱讀進度 75%")
	command("reading 1", "已讀 · 閱讀進度 75%")
	post("/articles/1/collect", url.Values{"action": {"off"}}, "合成文章")
	read("/reading", "目前沒有文章收藏")
	post("/articles/1/collect", url.Values{"action": {"on"}}, "合成文章")
	command("collections", "合成文章")
	command("favorite 1 off", "已更新個人閱讀")
	read("/reading", "目前沒有我的最愛看板")
	post("/boards/1/favorite", url.Values{"action": {"on"}}, "合成看板")
	command("favorites", "合成看板")
	command("markread 1 off", "已更新個人閱讀")
	read("/articles/1", "未讀 · 閱讀進度 75%")
}
