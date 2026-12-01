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

func TestBookingWritePermission(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('viewer',X'01',X'02',0); INSERT INTO rooms(name) VALUES('room')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("v", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(path, body, csrf, version string) int {
		r := httptest.NewRequest("POST", "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("If-Match", version)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	body := `{"room_id":1,"title":"meeting","organizer":"host","private":true,"starts":2000000000,"ends":2000003600}`
	if got := request("/api/bookings", body, "csrf", ""); got != 403 {
		t.Fatalf("viewer create=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/bookings", body, "wrong", ""); got != 403 {
		t.Fatalf("wrong csrf=%d", got)
	}
	if got := request("/api/bookings", body, "csrf", ""); got != 201 {
		t.Fatalf("authorized create=%d", got)
	}
	updated := `{"room_id":1,"title":"changed","organizer":"host","private":true,"starts":2000000000,"ends":2000003600,"version":1}`
	if got := request("/api/bookings/1", updated, "csrf", ""); got != 204 {
		t.Fatalf("update=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='bookings.manage'"); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/bookings/1/cancel", "", "csrf", "2"); got != 403 {
		t.Fatalf("revoked cancel=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/bookings/1/cancel", "", "csrf", "2"); got != 204 {
		t.Fatalf("authorized cancel=%d", got)
	}
	var canceled, audit int
	if err := db.QueryRow("SELECT canceled,(SELECT count(*) FROM booking_audit) FROM bookings WHERE id=1").Scan(&canceled, &audit); err != nil || canceled != 1 || audit != 3 {
		t.Fatalf("canceled=%d audit=%d err=%v", canceled, audit, err)
	}
}
