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

func TestDeviceReadPermission(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0),('admin',X'01',X'02',1); INSERT INTO devices(name,public_id) VALUES('screen','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatal(err)
	}
	viewer, admin := strings.Repeat("v", 43), strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(viewer), time.Now().Add(time.Hour).Unix(), tokenHash(admin), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	check := func(token string, want int) {
		t.Helper()
		for _, path := range []string{"/api/devices", "/api/devices/1/display"} {
			r := httptest.NewRequest("GET", "https://example.test"+path, nil)
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("%s status=%d want=%d body=%s", path, w.Code, want, w.Body.String())
			}
		}
	}
	check(viewer, 200)
	check(admin, 200)
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='devices.read'"); err != nil {
		t.Fatal(err)
	}
	check(viewer, 403)
	check(admin, 200)
	for _, permission := range []string{"devices.link.read", "devices.manage", "displays.manage"} {
		if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,?)", permission); err != nil {
			t.Fatal(err)
		}
		check(viewer, 200)
		if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission=?", permission); err != nil {
			t.Fatal(err)
		}
	}
	check(viewer, 403)
}
