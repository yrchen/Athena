package app

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"athena-go/internal/board"
	"athena-go/internal/transport/ssh"

	"golang.org/x/crypto/ssh"
)

func testSSH(t *testing.T, c *station, completed ...chan<- struct{}) func(string, ssh.AuthMethod) (*ssh.Client, error) {
	t.Helper()
	_, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(secret)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	ctx := t.Context()
	config := sshtransport.Config(ctx, c, signer)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				sshtransport.Serve(ctx, conn, config, c)
				if len(completed) > 0 {
					completed[0] <- struct{}{}
				}
			}()
		}
	}()
	return func(name string, method ssh.AuthMethod) (*ssh.Client, error) {
		cfg := &ssh.ClientConfig{User: name, Auth: []ssh.AuthMethod{method}, HostKeyCallback: ssh.FixedHostKey(signer.PublicKey())}
		conn, err := net.DialTimeout("tcp", listener.Addr().String(), 5*time.Second)
		if err != nil {
			return nil, err
		}
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		cc, channels, requests, err := ssh.NewClientConn(conn, listener.Addr().String(), cfg)
		if err != nil {
			conn.Close()
			return nil, err
		}
		return ssh.NewClient(cc, channels, requests), nil
	}
}

type testConsole struct {
	session *ssh.Session
	t       *testing.T
	input   io.WriteCloser
	output  *bufio.Reader
}

func openTestConsole(t *testing.T, client *ssh.Client) *testConsole {
	t.Helper()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	in, err := session.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := session.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.RequestPty("vt100", 24, 80, ssh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	term := &testConsole{t: t, input: in, output: bufio.NewReader(out), session: session}
	term.through("> ")
	return term
}

func (term *testConsole) through(marker string) string {
	term.t.Helper()
	var chars []byte
	for !strings.HasSuffix(string(chars), marker) {
		char, err := term.output.ReadByte()
		if err != nil {
			term.t.Fatalf("SSH: 等待 %q，收到 %q (%v)", marker, chars, err)
		}
		chars = append(chars, char)
	}
	return string(chars)
}

func (term *testConsole) send(text string) {
	term.t.Helper()
	if _, err := io.WriteString(term.input, text+"\r"); err != nil {
		term.t.Fatal(err)
	}
}

func TestSSHInviteResetAndMemberConsole(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", fixtures, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	dial := testSSH(t, c)
	code, err := c.IssueCode(ctx, op, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	challenge := func(code, password string) ssh.AuthMethod {
		return ssh.KeyboardInteractive(func(string, string, []string, []bool) ([]string, error) {
			return []string{"reader", code, password}, nil
		})
	}
	reader, err := dial("register", challenge(code, "synthetic member password"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	term := openTestConsole(t, reader)
	term.send("boards")
	if output := term.through("> "); !strings.Contains(output, "站務專用看板") {
		t.Fatalf("members-only board missing: %q", output)
	}
	if again, err := dial("register", challenge(code, "synthetic member password")); err == nil {
		again.Close()
		t.Fatal("invite reused")
	}
	reset, err := c.IssueCode(ctx, op, "reader", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	changed, err := dial("reset", challenge(reset, "replacement synthetic password"))
	if err != nil {
		t.Fatal(err)
	}
	changed.Close()
	term.send("boards")
	term.through("登入已失效。\r\n")
	newLogin, err := dial("reader", ssh.Password("replacement synthetic password"))
	if err != nil {
		t.Fatal(err)
	}
	defer newLogin.Close()
	newTerm := openTestConsole(t, newLogin)
	newTerm.send("invite")
	newTerm.through("權限不足\r\n")
}

func TestSSHBoardAndMailCommands(t *testing.T) {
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
	dial := testSSH(t, c)
	connect := func(user, password string) *testConsole {
		t.Helper()
		client, err := dial(user, ssh.Password(password))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { client.Close() })
		return openTestConsole(t, client)
	}
	admin := connect("operator", "synthetic administrator password")
	admin.send("mkboard public")
	admin.through("看板名稱: ")
	admin.send("社群看板")
	admin.through("已建立看板 1")
	admin.through("> ")
	admin.send("moderator 1 operator")
	admin.through("已指派板主。")
	admin.through("> ")

	reader := connect("reader", "synthetic member password")
	reader.send("post 1")
	reader.through("主旨: ")
	reader.send("合成主文")
	reader.through("句點。")
	reader.send("公開測試內文")
	reader.send(".")
	reader.through("已發表 1")
	reader.through("> ")
	reader.send("reply 1")
	reader.through("句點。")
	reader.send("合成回覆")
	reader.send(".")
	reader.through("已發表 2")
	reader.through("> ")

	admin.send("hide 1")
	admin.through("原因: ")
	admin.send("測試原因")
	admin.through("板務狀態已更新。")
	admin.through("> ")
	reader.send("read 2")
	reader.through("找不到可用項目")
	reader.through("> ")

	reader.send("send operator")
	reader.through("主旨: ")
	reader.send("測試站內信")
	reader.through("句點。")
	reader.send("合成私人內文")
	reader.send(".")
	reader.through("已寄出站內信。")
	reader.through("> ")
	reader.send("mail 1")
	reader.through("找不到可用項目")
	admin.send("mail 1")
	admin.through("合成私人內文")
}

func TestSSHRoleManagementCommands(t *testing.T) {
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
	addTestMember(t, c, op, "manager")
	addTestMember(t, c, op, "reader")
	dial := testSSH(t, c)
	connect := func(name, password string) *testConsole {
		t.Helper()
		client, err := dial(name, ssh.Password(password))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { client.Close() })
		return openTestConsole(t, client)
	}
	admin := connect("operator", "synthetic administrator password")
	admin.send("staff manager on")
	admin.through("已更新站務角色。")
	admin.through("> ")
	manager := connect("manager", "synthetic member password")
	manager.send("mkboard public")
	manager.through("看板名稱: ")
	manager.send("合成看板")
	manager.through("已建立看板 1")
	manager.through("> ")
	manager.send("moderator 1 reader")
	manager.through("已指派板主。")
	manager.through("> ")
	manager.send("unmoderator 1 reader")
	manager.through("已取消板主。")
	manager.through("> ")
	admin.send("staff manager off")
	admin.through("已更新站務角色。")
	admin.through("> ")
}

func TestSSHReactionCommands(t *testing.T) {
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
	_, err = c.Post(ctx, member, id, 0, "合成文章", "原文")
	if err != nil {
		t.Fatal(err)
	}
	client, err := testSSH(t, c)("reader", ssh.Password("synthetic member password"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	term := openTestConsole(t, client)
	term.send("push 1")
	term.through("推文: ")
	term.send("合成推文")
	term.through("已新增推文。")
	term.through("> ")
	term.send("reactions 1")
	term.through("推 reader: 合成推文")
	term.through("> ")
}

func TestSSHSharedBrowseCategory(t *testing.T) {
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
	if err := c.UpdateMetadata(ctx, op, id, board.Metadata{Name: "Discussion", Title: "合成看板", Category: "合成分類", Status: board.Active}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Post(ctx, member, id, 0, "合成主文", "合成內文"); err != nil {
		t.Fatal(err)
	}
	client, err := testSSH(t, c)("reader", ssh.Password("synthetic member password"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	term := openTestConsole(t, client)
	term.send("browse")
	term.through("C 分類")
	change := struct{ Columns, Rows, Width, Height uint32 }{50, 14, 0, 0}
	ok, err := term.session.SendRequest("window-change", true, ssh.Marshal(change))
	if err != nil || !ok {
		t.Fatalf("調整尺寸：%v", err)
	}
	key := func(k string) {
		t.Helper()
		if _, err := io.WriteString(term.input, k); err != nil {
			t.Fatal(err)
		}
	}
	key("\x1b[A")
	if got := term.through("C 分類"); !strings.Contains(got, "↑↓ Enter ←") {
		t.Fatalf("窄版選單：%q", got)
	}
	key("s")
	term.through("欄位：")
	key("4\r")
	term.through("關鍵字：")
	key("合成內文\r")
	term.through("合成主文")
	term.through("搜尋頁 1")
	key("\r")
	term.through("合成內文")
	term.through("Q 返回指令")
	key("\x1b[D")
	term.through("搜尋頁 1")
	key("\x1b[D")
	term.through("C 分類")
	key("c")
	term.through("合成分類")
	term.through("Q 返回指令")
	key("\x1b[B")
	term.through("Q 返回指令")
	key("\r")
	term.through("合成看板")
	term.through("C 分類")
	key("\r")
	term.through("合成主文")
	term.through("Q 返回指令")
	key("\r")
	term.through("合成內文")
	term.through("Q 返回指令")
	key("q")
	term.through("\r\n> ")
	term.send("boards")
	term.through("合成看板")
}
