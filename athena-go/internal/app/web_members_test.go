package app

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"athena-go/internal/transport/web"
)

func TestWebMemberLoginLogout(t *testing.T) {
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
	if _, err := c.CreateBoard(ctx, op, "合成公開看板", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateBoard(ctx, op, "合成會員看板", false); err != nil {
		t.Fatal(err)
	}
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
	guest := request("GET", "/", nil, nil)
	if guest.Code != 200 || !strings.Contains(guest.Body.String(), "合成公開看板") {
		t.Fatal("guest reading unavailable")
	}
	login := request("POST", "/login", url.Values{"name": {"reader"}, "password": {"synthetic member password"}}, nil)
	if login.Code != http.StatusSeeOther {
		t.Fatalf("login %d", login.Code)
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("invalid session cookie attributes")
	}
	member := request("GET", "/", nil, cookies[0])
	if member.Code != 200 || !strings.Contains(member.Body.String(), "合成會員看板") || !strings.Contains(member.Body.String(), "reader") {
		t.Fatal("member reading unavailable")
	}
	logout := request("POST", "/logout", nil, cookies[0])
	if logout.Code != http.StatusSeeOther {
		t.Fatalf("logout %d", logout.Code)
	}
	if len(logout.Result().Cookies()) != 1 || logout.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("missing logout cookie expiration")
	}
}

func TestWebMemberAccountLifecycle(t *testing.T) {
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
	if _, err := c.CreateBoard(ctx, op, "合成公開看板", true); err != nil {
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
	readHome := func(expected string) {
		t.Helper()
		response, err := client.Get(server.URL + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), "<h1>"+expected+"</h1>") {
			t.Fatalf("home status %d, expected %q, error %v", response.StatusCode, expected, err)
		}
	}
	login := func(password string) {
		t.Helper()
		response, err := client.PostForm(server.URL+"/login", url.Values{"name": {"reader"}, "password": {password}})
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != 200 {
			t.Fatalf("login status %d", response.StatusCode)
		}
		readHome("會員看板")
	}
	readHome("公開看板")
	login("synthetic member password")
	// A routine account password change invalidates the previous login generation.
	now := time.Now()
	code, err := c.IssueCode(ctx, op, "reader", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Redeem(ctx, true, "reader", "synthetic changed password", code, now); err != nil {
		t.Fatal(err)
	}
	readHome("公開看板")
	login("synthetic changed password")
	if err := c.SetStaff(ctx, op, "reader", true); err != nil {
		t.Fatal(err)
	}
	readHome("公開看板")
	login("synthetic changed password")
	response, err := client.PostForm(server.URL+"/logout", url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	readHome("公開看板")
}
