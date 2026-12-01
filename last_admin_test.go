package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConcurrentLDAPAdminRevocationsPreserveLastAdmin(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "admins.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin,ldap_subject) VALUES ('first',X'01',X'02',1,'first-subject'),('second',X'01',X'02',1,'second-subject')`); err != nil {
		t.Fatal(err)
	}
	tokens := []string{strings.Repeat("a", 43), strings.Repeat("b", 43)}
	for i, token := range tokens {
		if _, err := db.Exec("INSERT INTO sessions VALUES (?,?,'csrf',?)", tokenHash(token), i+1, time.Now().Add(time.Hour).Unix()); err != nil {
			t.Fatal(err)
		}
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	start := make(chan struct{})
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for i, path := range []string{"/api/users/2/admin", "/api/users/1/admin"} {
		wg.Go(func() {
			<-start
			r := httptest.NewRequest("POST", "https://example.test"+path, strings.NewReader(`{"is_admin":false}`))
			r.Header.Set("Origin", "https://example.test")
			r.Header.Set("X-CSRF-Token", "csrf")
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: tokens[i]})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			statuses <- w.Code
		})
	}
	close(start)
	wg.Wait()
	close(statuses)
	var success int
	for status := range statuses {
		switch status {
		case http.StatusNoContent:
			success++
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict:
		default:
			t.Fatalf("unexpected status %d", status)
		}
	}
	var admins, audit int
	if err := db.QueryRow("SELECT count(*) FROM users WHERE active=1 AND is_admin=1").Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM account_audit WHERE action='revoke_admin'").Scan(&audit); err != nil {
		t.Fatal(err)
	}
	if admins != 1 || success != 1 || audit != 1 {
		t.Fatalf("admins=%d success=%d audit=%d", admins, success, audit)
	}
}

func TestRevokeLastLDAPAdmin(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin,ldap_subject) VALUES ('ldap-admin',X'01',X'02',1,'ldap-subject'),('viewer',X'01',X'02',0,'')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "https://example.test/api/users/1/admin", strings.NewReader(`{"is_admin":false}`))
	r.Header.Set("Origin", "https://example.test")
	r.Header.Set("X-CSRF-Token", "csrf")
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w := httptest.NewRecorder()
	handlerWithAuth(db, "https://example.test", netip.Addr{}).ServeHTTP(w, r)
	if w.Code != http.StatusConflict {
		t.Fatalf("last LDAP admin revoke: got %d, want 409", w.Code)
	}
	var isAdmin, sessions, audit int
	if err := db.QueryRow(`SELECT is_admin, (SELECT count(*) FROM sessions WHERE user_id=1), (SELECT count(*) FROM account_audit) FROM users WHERE id=1`).Scan(&isAdmin, &sessions, &audit); err != nil || isAdmin != 1 || sessions != 1 || audit != 0 {
		t.Fatalf("is_admin=%d sessions=%d audit=%d err=%v", isAdmin, sessions, audit, err)
	}
	if _, err := db.Exec("UPDATE users SET is_admin=1 WHERE username='viewer'"); err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest("POST", "https://example.test/api/users/1/admin", strings.NewReader(`{"is_admin":false}`))
	r.Header.Set("Origin", "https://example.test")
	r.Header.Set("X-CSRF-Token", "csrf")
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w = httptest.NewRecorder()
	handlerWithAuth(db, "https://example.test", netip.Addr{}).ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("revoke with another admin: got %d, want 204", w.Code)
	}
	if err := db.QueryRow(`SELECT is_admin, (SELECT count(*) FROM sessions WHERE user_id=1), (SELECT count(*) FROM account_audit WHERE action='revoke_admin') FROM users WHERE id=1`).Scan(&isAdmin, &sessions, &audit); err != nil || isAdmin != 0 || sessions != 0 || audit != 1 {
		t.Fatalf("is_admin=%d sessions=%d audit=%d err=%v", isAdmin, sessions, audit, err)
	}
}
