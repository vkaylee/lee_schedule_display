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

func TestAlertReadPermission(t *testing.T) {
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
		for _, path := range []string{"/api/alerts", "/api/alerts/status"} {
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
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='alerts.read'"); err != nil {
		t.Fatal(err)
	}
	check(viewer, 403)
	check(admin, 200)
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'alerts.acknowledge')"); err != nil {
		t.Fatal(err)
	}
	check(viewer, 200)
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='alerts.acknowledge'"); err != nil {
		t.Fatal(err)
	}
	check(viewer, 403)
	if _, err := db.Exec("UPDATE sessions SET expires=? WHERE user_id=1", time.Now().Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	check(viewer, 401)
	if _, err := db.Exec("UPDATE sessions SET expires=? WHERE user_id=1; UPDATE users SET active=0 WHERE id=1", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	check(viewer, 401)
}
