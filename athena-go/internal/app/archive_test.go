package app

import (
	"bytes"
	"errors"
	"io"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"athena-go/internal/archive"
	"athena-go/internal/transport/telnet"
	"athena-go/internal/transport/web"

	"golang.org/x/crypto/ssh"
	"golang.org/x/text/encoding/traditionalchinese"
)

func TestTreeArchiveFollowsSource(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "archive.sqlite")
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
	if err := c.AssignModerator(ctx, op, id, member.Name); err != nil {
		t.Fatal(err)
	}
	post, err := c.Post(ctx, member, id, 0, "合成主文", "合成內文")
	if err != nil {
		t.Fatal(err)
	}
	root, err := c.CreateFolder(ctx, member, id, 0, "合成分類")
	if err != nil {
		t.Fatal(err)
	}
	child, err := c.CreateFolder(ctx, member, id, root, "合成子分類")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetArchivedArticle(ctx, member, id, child, post, true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetArchivedArticle(ctx, member, id, child, post, true); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameFolder(ctx, member, id, child, "合成新分類"); err != nil {
		t.Fatal(err)
	}
	guest := c.GuestReader()
	folders, err := guest.ArchiveFolders(ctx, id, root)
	if err != nil || len(folders) != 1 || folders[0].Title != "合成新分類" {
		t.Fatalf("folders %+v %v", folders, err)
	}
	items, err := guest.ArchiveItems(ctx, id, child)
	if err != nil || len(items) != 1 || items[0].ID != post {
		t.Fatalf("items %+v %v", items, err)
	}
	if err := c.RemoveFolder(ctx, member, id, root); !errors.Is(err, archive.ErrNotEmpty) {
		t.Fatalf("nonempty removal: %v", err)
	}
	if err := c.Moderate(ctx, member, post, true, "合成隱藏"); err != nil {
		t.Fatal(err)
	}
	items, err = guest.ArchiveItems(ctx, id, child)
	if err != nil || len(items) != 0 {
		t.Fatalf("hidden items %+v %v", items, err)
	}
	if err := c.Moderate(ctx, member, post, false, "合成恢復"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteArticle(ctx, member, post, true, "合成刪除"); err != nil {
		t.Fatal(err)
	}
	items, err = guest.ArchiveItems(ctx, id, child)
	if err != nil || len(items) != 0 {
		t.Fatalf("deleted items %+v %v", items, err)
	}
	if err := c.DeleteArticle(ctx, member, post, false, "合成復原"); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	restored, err := openStation(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	items, err = restored.GuestReader().ArchiveItems(ctx, id, child)
	if err != nil || len(items) != 1 || items[0].ID != post {
		t.Fatalf("restored items %+v %v", items, err)
	}
	if err := restored.SetArchivedArticle(ctx, member, id, child, post, false); err != nil {
		t.Fatal(err)
	}
	if source, err := restored.GuestReader().Article(ctx, post); err != nil || source.Body != "合成內文" {
		t.Fatalf("original after detach %+v %v", source, err)
	}
	if err := restored.RemoveFolder(ctx, member, id, child); err != nil {
		t.Fatal(err)
	}
	if err := restored.RemoveFolder(ctx, member, id, root); err != nil {
		t.Fatal(err)
	}
	replacement, err := restored.CreateFolder(ctx, member, id, 0, "合成替代分類")
	if err != nil {
		t.Fatal(err)
	}
	if replacement <= child {
		t.Fatalf("folder identity reused: %d", replacement)
	}
}

func TestArchiveAcrossInterfaces(t *testing.T) {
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
	id, err := c.CreateBoard(ctx, op, "合成看板", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AssignModerator(ctx, op, id, member.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, member, id, 0, "合成文章", "合成精華內文"); err != nil {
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
	post("/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, "會員看板")
	post("/boards/1/archive/folder", url.Values{"parent": {"0"}, "title": {"合成分類"}}, "合成分類")
	post("/boards/1/archive/folder", url.Values{"parent": {"1"}, "title": {"合成子分類"}}, "合成子分類")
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
			t.Fatalf("SSH %s missing %q", cmd, want)
		}
	}
	command("archive 1 1", "合成子分類")
	command("archive-add 1 2 1", "精華區已更新")
	command("archive 1 2", "合成文章")
	post("/logout", url.Values{}, "公開看板")
	response, err := client.Get(server.URL + "/boards/1/archive/2")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), "合成文章") {
		t.Fatalf("public archive %d %v", response.StatusCode, err)
	}
	for _, mode := range []struct {
		choice string
		big5   bool
	}{{"1", true}, {"2", false}} {
		var output bytes.Buffer
		input := strings.NewReader(mode.choice + "\rguest\r\ra\r\r\r\x1b[D\x1b[D\x1b[D\x1b[Dq")
		wire := struct {
			io.Reader
			io.Writer
		}{input, &output}
		if err := telnet.RunSession(ctx, wire, c.GuestReader(), t.Logf); err != nil {
			t.Fatal(err)
		}
		decoded := output.String()
		if mode.big5 {
			decoded, err = traditionalchinese.Big5.NewDecoder().String(decoded)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, want := range []string{"精華區", "合成分類", "合成子分類", "合成精華內文"} {
			if !strings.Contains(decoded, want) {
				t.Fatalf("Telnet mode %s missing %q", mode.choice, want)
			}
		}
	}
}
