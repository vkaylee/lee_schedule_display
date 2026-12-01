package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestDisplayWritePermission(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0); INSERT INTO devices(name,public_id) VALUES ('screen','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("v", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	c := defaultDisplayConfig()
	c.Blocks[1].Organization = "updated"
	body, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(csrf string) int {
		r := httptest.NewRequest("POST", "https://example.test/api/devices/1/display", strings.NewReader(string(body)))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := request("csrf"); got != 403 {
		t.Fatalf("viewer status=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'displays.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request("wrong"); got != 403 {
		t.Fatalf("invalid csrf status=%d", got)
	}
	if got := request("csrf"); got != 204 {
		t.Fatalf("authorized status=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='displays.manage'"); err != nil {
		t.Fatal(err)
	}
	c.Blocks[1].Organization = "denied"
	body, err = json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := request("csrf"); got != 403 {
		t.Fatalf("revoked status=%d", got)
	}
	var raw string
	if err := db.QueryRow("SELECT display_config FROM devices WHERE id=1").Scan(&raw); err != nil || !strings.Contains(raw, "updated") || strings.Contains(raw, "denied") {
		t.Fatalf("config=%q err=%v", raw, err)
	}
}
