package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSeriesCreatePermission(t *testing.T) {
	db, token, handler := previewTestDB(t)
	if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"room_id":1,"title":"meeting","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":1}`, time.Now().AddDate(0, 0, 2).Unix())
	request := func(csrf string) int {
		r := httptest.NewRequest(http.MethodPost, "https://example.test/api/series", strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if got := request("csrf"); got != http.StatusForbidden {
		t.Fatalf("viewer create=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request("wrong"); got != http.StatusForbidden {
		t.Fatalf("wrong csrf=%d", got)
	}
	if got := request("csrf"); got != http.StatusCreated {
		t.Fatalf("authorized create=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='bookings.manage'"); err != nil {
		t.Fatal(err)
	}
	if got := request("csrf"); got != http.StatusForbidden {
		t.Fatalf("revoked create=%d", got)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM booking_series").Scan(&count); err != nil || count != 1 {
		t.Fatalf("series count=%d err=%v", count, err)
	}
}
