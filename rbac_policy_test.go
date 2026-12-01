package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSessionAndLoginEffectivePermissions(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	pass := "long-password-123"
	hash, err := pbkdf2.Key(sha256.New, pass, salt, passwordIterations, 32)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('admin',?,?,1),('viewer',?,?,0),('custom',?,?,0)`, salt, hash, salt, hash, salt, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO roles(id,name) VALUES(2,'Scheduler'); INSERT INTO role_permissions(role_id,permission) VALUES(2,'bookings.manage'); UPDATE user_roles SET role_id=2 WHERE user_id=3`); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})

	type sessionPayload struct {
		Username    string   `json:"username"`
		CSRFToken   string   `json:"csrf_token"`
		Language    string   `json:"language"`
		IsAdmin     bool     `json:"is_admin"`
		RoleID      int64    `json:"role_id"`
		RoleName    string   `json:"role_name"`
		Permissions []string `json:"permissions"`
	}

	loginAndCheck := func(username string) sessionPayload {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "https://example.test/api/login", strings.NewReader(`{"username":"`+username+`","password":"`+pass+`"}`))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", "https://example.test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("login %s status=%d body=%s", username, w.Code, w.Body.String())
		}
		var loginOut sessionPayload
		if err := json.Unmarshal(w.Body.Bytes(), &loginOut); err != nil {
			t.Fatalf("login %s decode: %v", username, err)
		}
		var cookieVal string
		for _, c := range w.Result().Cookies() {
			if c.Name == "__Host-session" {
				cookieVal = c.Value
			}
		}
		if cookieVal == "" {
			t.Fatalf("login %s missing session cookie", username)
		}
		sr := httptest.NewRequest(http.MethodGet, "https://example.test/api/session", nil)
		sr.AddCookie(&http.Cookie{Name: "__Host-session", Value: cookieVal})
		sw := httptest.NewRecorder()
		h.ServeHTTP(sw, sr)
		if sw.Code != http.StatusOK {
			t.Fatalf("session %s status=%d body=%s", username, sw.Code, sw.Body.String())
		}
		var sessOut sessionPayload
		if err := json.Unmarshal(sw.Body.Bytes(), &sessOut); err != nil {
			t.Fatalf("session %s decode: %v", username, err)
		}
		if !reflect.DeepEqual(loginOut.Permissions, sessOut.Permissions) || loginOut.RoleID != sessOut.RoleID || loginOut.RoleName != sessOut.RoleName {
			t.Fatalf("login vs session mismatch for %s: login=%+v session=%+v", username, loginOut, sessOut)
		}
		return sessOut
	}

	adminSess := loginAndCheck("admin")
	wantAll := []string{
		"alerts.acknowledge", "alerts.read",
		"bookings.manage", "bookings.private.read", "bookings.read",
		"devices.link.read", "devices.manage", "devices.read", "displays.manage",
		"rooms.manage", "rooms.read",
	}
	if !reflect.DeepEqual(adminSess.Permissions, wantAll) {
		t.Fatalf("admin permissions=%v want=%v", adminSess.Permissions, wantAll)
	}

	viewerSess := loginAndCheck("viewer")
	wantViewer := []string{"alerts.read", "bookings.read", "devices.read", "rooms.read"}
	if viewerSess.RoleID != 1 || viewerSess.RoleName != "Viewer" || !reflect.DeepEqual(viewerSess.Permissions, wantViewer) {
		t.Fatalf("viewer session=%+v want role=1/Viewer perms=%v", viewerSess, wantViewer)
	}

	customSess := loginAndCheck("custom")
	wantCustom := []string{"bookings.manage", "bookings.private.read", "bookings.read"}
	if customSess.RoleID != 2 || customSess.RoleName != "Scheduler" || !reflect.DeepEqual(customSess.Permissions, wantCustom) {
		t.Fatalf("custom session=%+v want role=2/Scheduler perms=%v", customSess, wantCustom)
	}
}

func TestRoutePolicyDenyByDefaultAndHead(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0),('admin',X'01',X'02',1)`); err != nil {
		t.Fatal(err)
	}
	viewer, admin := strings.Repeat("v", 43), strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(viewer), time.Now().Add(time.Hour).Unix(), tokenHash(admin), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	req := func(method, path, token string) int {
		r := httptest.NewRequest(method, "https://example.test"+path, nil)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	// Admin-only routes must reject non-admin for GET and HEAD.
	for _, path := range []string{"/api/users", "/api/admin/ldap", "/api/admin/token-lifetime"} {
		if got := req(http.MethodGet, path, viewer); got != http.StatusForbidden {
			t.Fatalf("GET %s viewer=%d", path, got)
		}
		if got := req(http.MethodHead, path, viewer); got != http.StatusForbidden {
			t.Fatalf("HEAD %s viewer=%d", path, got)
		}
		if got := req(http.MethodHead, path, admin); got != http.StatusOK {
			t.Fatalf("HEAD %s admin=%d", path, got)
		}
	}

	// HEAD matches GET permissions for resource routes.
	if got := req(http.MethodHead, "/api/rooms", viewer); got != http.StatusOK {
		t.Fatalf("HEAD /api/rooms viewer=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='rooms.read'"); err != nil {
		t.Fatal(err)
	}
	if got := req(http.MethodHead, "/api/rooms", viewer); got != http.StatusForbidden {
		t.Fatalf("HEAD /api/rooms revoked=%d", got)
	}

	// Unknown API route returns 404.
	if got := req(http.MethodGet, "/api/does-not-exist", admin); got != http.StatusNotFound {
		t.Fatalf("unknown route=%d", got)
	}

	// Fail-closed routePolicy check for undeclared pattern.
	if routeAllowed("GET /api/undeclared", false) {
		t.Fatalf("undeclared route should be denied for non-admin")
	}
	if routeAllowed("GET /api/undeclared", true) {
		t.Fatalf("undeclared route should be denied even for admin")
	}
}
