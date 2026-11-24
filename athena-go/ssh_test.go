package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testSSH(t *testing.T, c *catalog) func(string, ssh.AuthMethod) (*ssh.Client, error) {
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
	config := sshConfig(ctx, c, signer)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveSSH(ctx, conn, config, c)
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
	t      *testing.T
	input  io.WriteCloser
	output *bufio.Reader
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
	term := &testConsole{t: t, input: in, output: bufio.NewReader(out)}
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
	c, err := openCatalog(ctx, "", fixtures, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	op, err := c.bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	dial := testSSH(t, c)
	code, err := c.issueCode(ctx, op, "", time.Now())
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
	reset, err := c.issueCode(ctx, op, "reader", time.Now())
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
