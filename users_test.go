package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUserManagement(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1234"
		r.Header.Set("Origin", "https://example.test")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/api/users", "", nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/api/admin/ldap", "", nil, ""); w.Code != 401 {
		t.Fatalf("unauthenticated LDAP settings status = %d", w.Code)
	}
	login := request("POST", "/api/login", `{"username":"admin","password":"long-password-123"}`, nil, "")
	if login.Code != 200 {
		t.Fatal(login.Code, login.Body.String())
	}
	var session struct {
		CSRF  string `json:"csrf_token"`
		Admin bool   `json:"is_admin"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if !session.Admin {
		t.Fatal("bootstrap account is not admin")
	}
	cookie := login.Result().Cookies()[0]
	if w := request("GET", "/api/admin/ldap", "", cookie, ""); w.Code != 200 || strings.Contains(w.Body.String(), "bind_password") {
		t.Fatalf("LDAP settings response status=%d body=%q", w.Code, w.Body.String())
	}
	if w := request("PUT", "/api/admin/ldap", `{"url":"ldap://directory.example:389","bind_dn":"cn=service","bind_password":"secret","base_dn":"dc=example"}`, cookie, session.CSRF); w.Code != 204 {
		t.Fatalf("LDAP settings status=%d", w.Code)
	}
	if w := request("POST", "/api/admin/ldap/test", `{"url":"ldap://directory.invalid:389","bind_dn":"cn=service","bind_password":"secret","base_dn":"dc=example"}`, cookie, session.CSRF); w.Code != 502 || !strings.Contains(w.Body.String(), "dns_failed") {
		t.Fatalf("DNS test status=%d body=%q", w.Code, w.Body.String())
	}
	if w := request("PUT", "/api/admin/ldap", `{"url":"ldaps://directory.example:636","bind_dn":"cn=service","bind_password":"service-secret","base_dn":"dc=example"}`, cookie, session.CSRF); w.Code != 204 {
		t.Fatalf("save LDAP settings status=%d body=%q", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/admin/ldap", "", cookie, ""); w.Code != 200 || strings.Contains(w.Body.String(), "service-secret") || !strings.Contains(w.Body.String(), `"configured":true`) {
		t.Fatalf("LDAP settings leaked or missing status=%d body=%q", w.Code, w.Body.String())
	}
	if err := loadLDAPSettings(&ReadDB{db}); err != nil || currentLDAPSettings().bindPassword != "service-secret" {
		t.Fatalf("LDAP settings reload failed: %v", err)
	}
	crossOrigin := httptest.NewRequest("PUT", "https://example.test/api/session/language", strings.NewReader(`{"language":"en"}`))
	crossOrigin.Header.Set("Origin", "https://evil.test")
	crossOrigin.Header.Set("X-CSRF-Token", session.CSRF)
	crossOrigin.AddCookie(cookie)
	blocked := httptest.NewRecorder()
	h.ServeHTTP(blocked, crossOrigin)
	if blocked.Code != 403 {
		t.Fatal(blocked.Code)
	}
	if w := request("PUT", "/api/session/language", `{"language":"en"}`, nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("PUT", "/api/session/language", `{"language":"en"}`, cookie, "wrong"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := request("PUT", "/api/session/language", `{"language":"fr"}`, cookie, session.CSRF); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := request("PUT", "/api/session/language", `{"language":"zh-CN"}`, cookie, session.CSRF); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("GET", "/api/session", "", cookie, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"language":"zh-CN"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/api/users", `{"username":"other","password":"long-password-456"}`, cookie, "wrong"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/users/1/disable", "", cookie, session.CSRF); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/users", `{"username":"other","password":"long-password-456"}`, cookie, session.CSRF); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/api/users", `{"username":"other","password":"long-password-456"}`, cookie, session.CSRF); w.Code != 409 {
		t.Fatal(w.Code)
	}
	other := request("POST", "/api/login", `{"username":"other","password":"long-password-456"}`, nil, "")
	if other.Code != 200 {
		t.Fatal(other.Code)
	}
	var otherSession struct {
		Admin bool `json:"is_admin"`
	}
	if err := json.Unmarshal(other.Body.Bytes(), &otherSession); err != nil || otherSession.Admin {
		t.Fatalf("new local account must not be admin: session=%+v err=%v", otherSession, err)
	}
	var role string
	if err := db.QueryRow("SELECT roles.name FROM users JOIN user_roles ON user_roles.user_id=users.id JOIN roles ON roles.id=user_roles.role_id WHERE users.username=?", "other").Scan(&role); err != nil || role != "Viewer" {
		t.Fatalf("new local account role=%q err=%v", role, err)
	}
	otherCookie := other.Result().Cookies()[0]
	if w := request("POST", "/api/users/1/disable", "", cookie, session.CSRF); w.Code != http.StatusConflict {
		t.Fatalf("last admin disabled while viewer active: %d", w.Code)
	}
	if w := request("GET", "/api/users", "", otherCookie, ""); w.Code != http.StatusForbidden {
		t.Fatalf("new account can list users: %d", w.Code)
	}
	if w := request("POST", "/api/users/2/password", `{"password":"new-password-789"}`, cookie, session.CSRF); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("GET", "/api/session", "", otherCookie, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/users/2/disable", "", cookie, session.CSRF); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/api/users/1/disable", "", cookie, session.CSRF); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/login", `{"username":"other","password":"new-password-789"}`, nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM account_audit").Scan(&count); err != nil || count != 3 {
		t.Fatalf("audit count %d, %v", count, err)
	}
}

func TestConcurrentDisablePreservesLastAccount(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO users (username, salt, password_hash) VALUES ('first', X'01', X'02'), ('second', X'01', X'02')"); err != nil {
		t.Fatal(err)
	}
	for i, token := range []string{strings.Repeat("a", 43), strings.Repeat("b", 43)} {
		if _, err := db.Exec("INSERT INTO sessions VALUES (?, ?, ?, ?)", tokenHash(token), i+1, "csrf", time.Now().Add(time.Hour).Unix()); err != nil {
			t.Fatal(err)
		}
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	start := make(chan struct{})
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for _, item := range []struct{ token, path string }{{strings.Repeat("a", 43), "/api/users/2/disable"}, {strings.Repeat("b", 43), "/api/users/1/disable"}} {
		wg.Go(func() {
			<-start
			r := httptest.NewRequest("POST", "https://example.test"+item.path, nil)
			r.Header.Set("Origin", "https://example.test")
			r.Header.Set("X-CSRF-Token", "csrf")
			// Session tokens have a fixed encoded length.
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: item.token})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			codes <- w.Code
		})
	}
	close(start)
	wg.Wait()
	close(codes)
	var success int
	for code := range codes {
		if code == http.StatusNoContent {
			success++
		} else if code != http.StatusUnauthorized && code != http.StatusConflict {
			t.Fatalf("unexpected status %d", code)
		}
	}
	var active int
	if err := db.QueryRow("SELECT COUNT(*) FROM users WHERE active = 1").Scan(&active); err != nil || active != 1 || success != 1 {
		t.Fatalf("active=%d success=%d err=%v", active, success, err)
	}
}

func TestDisplayNameInSessionAndUsers(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "jdoe", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE users SET display_name = ? WHERE username = ?`, "Jane Doe", "jdoe"); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	req := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1234"
		r.Header.Set("Origin", "https://example.test")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := req("POST", "/api/login", `{"username":"jdoe","password":"long-password-123"}`, nil)
	if login.Code != 200 {
		t.Fatalf("login=%d %s", login.Code, login.Body.String())
	}
	if !strings.Contains(login.Body.String(), `"display_name":"Jane Doe"`) {
		t.Fatalf("login body missing display_name: %s", login.Body.String())
	}
	cookie := login.Result().Cookies()[0]
	if sess := req("GET", "/api/session", "", cookie); sess.Code != 200 || !strings.Contains(sess.Body.String(), `"display_name":"Jane Doe"`) {
		t.Fatalf("session=%d %s", sess.Code, sess.Body.String())
	}
	if users := req("GET", "/api/users", "", cookie); users.Code != 200 || !strings.Contains(users.Body.String(), `"display_name":"Jane Doe"`) {
		t.Fatalf("users=%d %s", users.Code, users.Body.String())
	}
}

