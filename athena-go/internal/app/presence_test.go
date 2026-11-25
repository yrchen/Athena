package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"athena-go/internal/transport/web"
	"golang.org/x/crypto/ssh"
)

func TestOnlineAcrossTransports(t *testing.T) {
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
	if login.Code != http.StatusSeeOther {
		t.Fatalf("login: %d", login.Code)
	}
	cookie := login.Result().Cookies()[0]
	done := make(chan struct{}, 3)
	dial := testSSH(t, c, done)
	waitDone := func() {
		t.Helper()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("SSH server did not close")
		}
	}
	client, err := dial("operator", ssh.Password("synthetic administrator password"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	term := openTestConsole(t, client)
	term.send("online")
	if got := term.through("> "); !strings.Contains(got, "operator、reader") {
		t.Fatalf("SSH online: %q", got)
	}
	page := request("GET", "/online", nil, cookie)
	if page.Code != 200 || !strings.Contains(page.Body.String(), "<li>operator</li>") || !strings.Contains(page.Body.String(), "<li>reader</li>") {
		t.Fatal("Web online list incomplete")
	}
	if r := request("POST", "/logout", nil, cookie); r.Code != 303 {
		t.Fatalf("logout: %d", r.Code)
	}
	term.send("online")
	if got := term.through("> "); !strings.Contains(got, "在線會員：operator") || strings.Contains(got, "reader") {
		t.Fatalf("after logout: %q", got)
	}
	reader, err := dial("reader", ssh.Password("synthetic member password"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	readerTerm := openTestConsole(t, reader)
	secondLogin := request("POST", "/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, nil)
	if secondLogin.Code != 303 {
		t.Fatalf("login: %d", secondLogin.Code)
	}
	secondCookie := secondLogin.Result().Cookies()[0]
	page = request("GET", "/online", nil, secondCookie)
	if strings.Count(page.Body.String(), "<li>reader</li>") != 1 {
		t.Fatal("duplicate online member")
	}
	readerTerm.send("quit")
	waitDone()
	page = request("GET", "/online", nil, secondCookie)
	if !strings.Contains(page.Body.String(), "<li>reader</li>") {
		t.Fatal("remaining Web session lost")
	}
	if r := request("POST", "/logout", nil, secondCookie); r.Code != 303 {
		t.Fatalf("logout: %d", r.Code)
	}
	term.send("online")
	if got := term.through("> "); strings.Contains(got, "reader") {
		t.Fatalf("closed reader retained: %q", got)
	}
	secondLogin = request("POST", "/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, nil)
	if secondLogin.Code != 303 {
		t.Fatalf("login: %d", secondLogin.Code)
	}
	secondCookie = secondLogin.Result().Cookies()[0]
	client.Close()
	waitDone()
	page = request("GET", "/online", nil, secondCookie)
	if strings.Contains(page.Body.String(), "<li>operator</li>") {
		t.Fatal("disconnected SSH member retained")
	}
	if page := request("GET", "/online", nil, nil); strings.Contains(page.Body.String(), "<li>reader</li>") {
		t.Fatal("guest online list")
	}

}
