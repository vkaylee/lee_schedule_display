package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestDeviceManageMutations(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('viewer',X'01',X'02',0); INSERT INTO devices(name,public_id) VALUES('original','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("v", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES(?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body, csrf string) int {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	cases := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/devices", `{"name":"new"}`, 201},
		{"PUT", "/api/devices/1/name", `{"name":"renamed"}`, 204},
		{"PUT", "/api/devices/1/language", `{"language":"en"}`, 204},
		{"POST", "/api/devices/1/revoke", "", 204},
		{"POST", "/api/devices/1/reactivate", "", 204},
	}
	for _, c := range cases {
		if got := request(c.method, c.path, c.body, "csrf"); got != http.StatusForbidden {
			t.Fatalf("%s without permission=%d", c.path, got)
		}
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'devices.manage')"); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := request(c.method, c.path, c.body, "wrong"); got != http.StatusForbidden {
			t.Fatalf("%s wrong csrf=%d", c.path, got)
		}
		if got := request(c.method, c.path, c.body, "csrf"); got != c.want {
			t.Fatalf("%s with permission=%d want=%d", c.path, got, c.want)
		}
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE permission='devices.manage'"); err != nil {
		t.Fatal(err)
	}
	if got := request("PUT", "/api/devices/1/name", `{"name":"denied"}`, "csrf"); got != http.StatusForbidden {
		t.Fatalf("revoked=%d", got)
	}
	var name string
	if err := db.QueryRow("SELECT name FROM devices WHERE id=1").Scan(&name); err != nil || name != "renamed" {
		t.Fatalf("name=%q err=%v", name, err)
	}
}
