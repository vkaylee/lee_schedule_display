package main

import (
	"net/http"
	"testing"
	"time"
)

func TestSeriesScopeWritePermission(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2).Unix()
	create := map[string]any{"room_id": 1, "title": "meeting", "organizer": "host", "starts": start, "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2}
	if w := doSeriesReq(t, h, "POST", "/api/series", token, csrf, create, nil); w.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", w.Code, w.Body.String())
	}
	if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	update := map[string]any{"scope": "all", "version": 1, "room_id": 1, "title": "changed", "organizer": "host", "starts": start, "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2}
	request := func(path, csrf string, body any, headers map[string]string) int {
		return doSeriesReq(t, h, "POST", path, token, csrf, body, headers).Code
	}
	if got := request("/api/series/1", csrf, update, nil); got != 403 {
		t.Fatalf("viewer update=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/series/1", "wrong", update, nil); got != 403 {
		t.Fatalf("wrong csrf=%d", got)
	}
	if got := request("/api/series/1", csrf, update, nil); got != 204 {
		t.Fatalf("authorized update=%d", got)
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='bookings.manage'"); err != nil {
		t.Fatal(err)
	}
	cancel := map[string]any{"scope": "all"}
	headers := map[string]string{"If-Match": "2"}
	if got := request("/api/series/1/cancel", csrf, cancel, headers); got != 403 {
		t.Fatalf("revoked cancel=%d", got)
	}
	var canceled, version int
	if err := db.QueryRow("SELECT canceled,version FROM booking_series WHERE id=1").Scan(&canceled, &version); err != nil || canceled != 0 || version != 2 {
		t.Fatalf("after revoke: canceled=%d version=%d err=%v", canceled, version, err)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if got := request("/api/series/1/cancel", csrf, cancel, headers); got != 204 {
		t.Fatalf("authorized cancel=%d", got)
	}
	if err := db.QueryRow("SELECT canceled,version FROM booking_series WHERE id=1").Scan(&canceled, &version); err != nil || canceled != 1 || version != 3 {
		t.Fatalf("after cancel: canceled=%d version=%d err=%v", canceled, version, err)
	}
}

func TestSeriesFromScopeWritePermission(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	create := map[string]any{"room_id": 1, "title": "meeting", "organizer": "host", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 4}
	if w := doSeriesReq(t, h, "POST", "/api/series", token, csrf, create, nil); w.Code != 201 {
		t.Fatalf("create=%d %s", w.Code, w.Body.String())
	}
	if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	day2 := start.AddDate(0, 0, 1).Unix()
	update := map[string]any{"scope": "from", "original_starts": day2, "version": 1, "room_id": 1, "title": "changed", "organizer": "host", "starts": day2, "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3}
	if w := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, update, nil); w.Code != 403 {
		t.Fatalf("viewer split=%d", w.Code)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if w := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, update, nil); w.Code != 204 {
		t.Fatalf("authorized split=%d %s", w.Code, w.Body.String())
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='bookings.manage'"); err != nil {
		t.Fatal(err)
	}
	day3 := start.AddDate(0, 0, 2).Unix()
	cancel := map[string]any{"scope": "from", "original_starts": day3}
	headers := map[string]string{"If-Match": "1"}
	if w := doSeriesReq(t, h, "POST", "/api/series/2/cancel", token, csrf, cancel, headers); w.Code != 403 {
		t.Fatalf("revoked cancel=%d", w.Code)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=2").Scan(&count); err != nil || count != 3 {
		t.Fatalf("after revoke: occurrences=%d err=%v", count, err)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	if w := doSeriesReq(t, h, "POST", "/api/series/2/cancel", token, csrf, cancel, headers); w.Code != 204 {
		t.Fatalf("authorized cancel=%d %s", w.Code, w.Body.String())
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=2").Scan(&count); err != nil || count != 1 {
		t.Fatalf("after cancel: occurrences=%d err=%v", count, err)
	}
}
