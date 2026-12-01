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

func TestViewerCannotCloneDevice(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0);
INSERT INTO devices(name,public_id) VALUES('source','0123456789abcdef0123456789abcdef');`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("v", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "https://example.test/api/devices/1/clone", strings.NewReader(`{"name":"copy"}`))
	r.Header.Set("Origin", "https://example.test")
	r.Header.Set("X-CSRF-Token", "csrf")
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w := httptest.NewRecorder()
	handlerWithAuth(db, "https://example.test", netip.Addr{}).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "public_id") {
		t.Fatalf("viewer clone status=%d body=%s", w.Code, w.Body.String())
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM devices").Scan(&count); err != nil || count != 1 {
		t.Fatalf("device count=%d err=%v", count, err)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'devices.manage')"); err != nil {
		t.Fatal(err)
	}
	clone := func(csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://example.test/api/devices/1/clone", strings.NewReader(`{"name":"copy"}`))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		handlerWithAuth(db, "https://example.test", netip.Addr{}).ServeHTTP(w, r)
		return w
	}
	if w := clone("wrong"); w.Code != http.StatusForbidden {
		t.Fatalf("clone with wrong CSRF: %d", w.Code)
	}
	w = clone("csrf")
	var result struct {
		PublicID string `json:"public_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusCreated || len(result.PublicID) != 32 {
		t.Fatalf("authorized clone status=%d body=%s err=%v", w.Code, w.Body.String(), err)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='devices.manage'"); err != nil {
		t.Fatal(err)
	}
	if w := clone("csrf"); w.Code != http.StatusForbidden {
		t.Fatalf("clone after revoke: %d", w.Code)
	}
	if err := db.QueryRow("SELECT count(*) FROM devices").Scan(&count); err != nil || count != 2 {
		t.Fatalf("device count=%d err=%v", count, err)
	}
}

func TestDeviceLinkRequiresPermission(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0),('admin',X'01',X'02',1);
INSERT INTO devices(name,public_id) VALUES('screen','0123456789abcdef0123456789abcdef');`); err != nil {
		t.Fatal(err)
	}
	viewer, admin := strings.Repeat("v", 43), strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(viewer), time.Now().Add(time.Hour).Unix(), tokenHash(admin), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	check := func(token string, hasLink bool) {
		t.Helper()
		r := httptest.NewRequest("GET", "https://example.test/api/devices", nil)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var devices []map[string]any
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &devices) != nil || len(devices) != 1 {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		id, present := devices[0]["public_id"]
		if present != hasLink || (hasLink && id != "0123456789abcdef0123456789abcdef") {
			t.Fatalf("link=%v, got=%v body=%s", hasLink, id, w.Body.String())
		}
	}
	check(viewer, false)
	check(admin, true)
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'devices.link.read')"); err != nil {
		t.Fatal(err)
	}
	check(viewer, true)
	if _, err := db.Exec("DELETE FROM role_permissions WHERE permission='devices.link.read'"); err != nil {
		t.Fatal(err)
	}
	check(viewer, false)
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'devices.manage')"); err != nil {
		t.Fatal(err)
	}
	check(viewer, true)
}
