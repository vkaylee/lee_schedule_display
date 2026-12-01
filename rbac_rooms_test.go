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

func TestRoomPermissions(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0),('admin',X'01',X'02',1); INSERT INTO rooms(name) VALUES('room')`); err != nil {
		t.Fatal(err)
	}
	viewer, admin := strings.Repeat("v", 43), strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(viewer), time.Now().Add(time.Hour).Unix(), tokenHash(admin), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body, token, csrf string) int {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := request("GET", "/api/rooms", "", viewer, ""); got != 200 {
		t.Fatalf("viewer read=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='rooms.read'"); err != nil {
		t.Fatal(err)
	}
	if got := request("GET", "/api/rooms", "", viewer, ""); got != 403 {
		t.Fatalf("read revoked=%d", got)
	}
	if got := request("GET", "/api/rooms", "", admin, ""); got != 200 {
		t.Fatalf("admin read=%d", got)
	}
	body := `{"name":"new","active":true,"show_title":true,"show_organizer":true}`
	if got := request("POST", "/api/rooms", body, viewer, "csrf"); got != 403 {
		t.Fatalf("viewer create=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'rooms.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request("GET", "/api/rooms", "", viewer, ""); got != 200 {
		t.Fatalf("manage implies read=%d", got)
	}
	if got := request("POST", "/api/rooms", body, viewer, "wrong"); got != 403 {
		t.Fatalf("csrf=%d", got)
	}
	if got := request("POST", "/api/rooms", body, viewer, "csrf"); got != 201 {
		t.Fatalf("create=%d", got)
	}
	if got := request("POST", "/api/rooms/1", `{"name":"changed","active":false}`, viewer, "csrf"); got != 204 {
		t.Fatalf("update=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='rooms.manage'"); err != nil {
		t.Fatal(err)
	}
	if got := request("POST", "/api/rooms/1", `{"name":"denied","active":true}`, viewer, "csrf"); got != 403 {
		t.Fatalf("revoked=%d", got)
	}
	var name string
	if err := db.QueryRow("SELECT name FROM rooms WHERE id=1").Scan(&name); err != nil || name != "changed" {
		t.Fatalf("name=%q err=%v", name, err)
	}
}
