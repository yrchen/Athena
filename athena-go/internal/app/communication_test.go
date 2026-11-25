package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"athena-go/internal/transport/web"
	"golang.org/x/crypto/ssh"
)

func TestCommunicationAcrossTransports(t *testing.T) {
	c, err := openStation(t.Context(), "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(t.Context(), "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	addTestMember(t, c, op, "reader")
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
		t.Fatalf("login: %d", login.Code)
	}
	cookie := login.Result().Cookies()[0]
	dial := testSSH(t, c)
	client, err := dial("operator", ssh.Password("synthetic administrator password"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	term := openTestConsole(t, client)
	term.send("waterball reader synthetic hello")
	term.through("> ")
	action := func(form url.Values) *httptest.ResponseRecorder {
		return request("POST", "/communication", form, cookie)
	}
	received := action(url.Values{"action": {"receive"}})
	if received.Code != 200 || !strings.Contains(received.Body.String(), "synthetic hello") {
		t.Fatal("waterball not received in Web")
	}
	if r := action(url.Values{"action": {"talk"}, "recipient": {"operator"}, "text": {"synthetic reply"}}); r.Code != 303 {
		t.Fatalf("talk: %d", r.Code)
	}
	term.send("messages")
	if got := term.through("> "); !strings.Contains(got, "talk reader: synthetic reply") {
		t.Fatalf("SSH receive: %q", got)
	}
	term.send("room join")
	term.through("> ")
	if r := action(url.Values{"action": {"join"}}); r.Code != 303 {
		t.Fatalf("join: %d", r.Code)
	}
	term.send("chat synthetic group")
	term.through("> ")
	received = action(url.Values{"action": {"receive"}})
	if received.Code != 200 || !strings.Contains(received.Body.String(), "synthetic group") {
		t.Fatal("chat not received in Web")
	}
	term.send("quit")
}
