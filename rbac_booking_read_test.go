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

func TestBookingReadPermissions(t *testing.T) {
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
	check := func(token string, want int) {
		t.Helper()
		for _, path := range []string{"/api/bookings", "/api/series"} {
			r := httptest.NewRequest("GET", "https://example.test"+path, nil)
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("%s got=%d want=%d", path, w.Code, want)
			}
		}
		r := httptest.NewRequest("POST", "https://example.test/api/series/preview", strings.NewReader("{}"))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if want == 403 && w.Code != 403 {
			t.Fatalf("preview missing read permission=%d", w.Code)
		}
		if want == 200 && w.Code != 400 {
			t.Fatalf("preview should reach input validation: %d", w.Code)
		}
	}
	check(viewer, 200)
	check(admin, 200)
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='bookings.read'"); err != nil {
		t.Fatal(err)
	}
	check(viewer, 403)
	check(admin, 200)
	for _, p := range []string{"bookings.private.read", "bookings.manage"} {
		if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,?)", p); err != nil {
			t.Fatal(err)
		}
		check(viewer, 200)
		if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission=?", p); err != nil {
			t.Fatal(err)
		}
	}
	check(viewer, 403)
}
