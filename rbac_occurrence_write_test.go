package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lee_schedule_display/recurrence"
)

func TestOccurrenceWritePermission(t *testing.T) {
	db, token, handler := previewTestDB(t)
	start := time.Now().AddDate(0, 0, 2).Unix()
	raw, err := json.Marshal(storedSeriesRule{Rule: recurrence.Rule{Start: time.Unix(start, 0), Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Count: 1, Duration: 30 * time.Minute}, Location: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id) VALUES(1,'meeting','host',0,?,1)", string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(1,?,?,?)", start, start, start+1800); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/series/1/occurrences/%d", start)
	body := fmt.Sprintf(`{"room_id":1,"title":"changed","organizer":"host","starts":%d,"ends":%d,"version":1}`, start, start+1800)
	request := func(path, body, csrf, version string) int {
		r := httptest.NewRequest(http.MethodPost, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("If-Match", version)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if got := request(path, body, "csrf", ""); got != 403 {
		t.Fatalf("viewer update=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request(path, body, "wrong", ""); got != 403 {
		t.Fatalf("wrong csrf=%d", got)
	}
	if got := request(path, body, "csrf", ""); got != 204 {
		t.Fatalf("authorized update=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='bookings.manage'"); err != nil {
		t.Fatal(err)
	}
	if got := request(path+"/cancel", "", "csrf", "2"); got != 403 {
		t.Fatalf("revoked cancel=%d", got)
	}
	var canceled, version, audit int
	if err := db.QueryRow("SELECT canceled,version,(SELECT COUNT(*) FROM occurrence_audit) FROM series_occurrences WHERE series_id=1").Scan(&canceled, &version, &audit); err != nil || canceled != 0 || version != 2 || audit != 1 {
		t.Fatalf("after revoke: canceled=%d version=%d audit=%d err=%v", canceled, version, audit, err)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request(path+"/cancel", "", "csrf", "2"); got != 204 {
		t.Fatalf("authorized cancel=%d", got)
	}
	if err := db.QueryRow("SELECT canceled,version,(SELECT COUNT(*) FROM occurrence_audit) FROM series_occurrences WHERE series_id=1").Scan(&canceled, &version, &audit); err != nil || canceled != 1 || version != 3 || audit != 2 {
		t.Fatalf("after cancel: canceled=%d version=%d audit=%d err=%v", canceled, version, audit, err)
	}
}
