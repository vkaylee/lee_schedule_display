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

func TestPreviewRedactsInheritedPrivateFields(t *testing.T) {
	db, token, handler := previewTestDB(t)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	raw, err := json.Marshal(storedSeriesRule{Rule: recurrence.Rule{Start: start, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Count: 1, Duration: time.Hour}, Location: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE users SET is_admin=0 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id) VALUES(1,'secret parent','secret host',1,?,1)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO series_occurrences(series_id,original_starts,starts,ends,private,title,organizer) VALUES(1,?,?,?,0,NULL,'public host')`, start.Unix(), start.Unix(), start.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"room_id":1,"title":"candidate","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":1}`, start.Unix())
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview=%d body=%s", w.Code, w.Body.String())
	}
	assertProjection := func(label, payload string) {
		t.Helper()
		if strings.Contains(payload, "secret parent") || strings.Contains(payload, "secret host") || !strings.Contains(payload, "public host") {
			t.Fatalf("%s incorrect privacy projection: %s", label, payload)
		}
	}
	assertProjection("preview", w.Body.String())
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	create := func() *httptest.ResponseRecorder {
		createBody := fmt.Sprintf(`{"room_id":1,"title":"candidate","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":1,"exceptions":[{"original_starts":%d,"action":"override","room_id":1,"starts":%d,"ends":%d}]}`, start.Unix(), start.Unix(), start.Unix(), start.Add(30*time.Minute).Unix())
		r := httptest.NewRequest(http.MethodPost, "https://example.test/api/series", strings.NewReader(createBody))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	w = create()
	if w.Code != http.StatusConflict {
		t.Fatalf("create conflict=%d body=%s", w.Code, w.Body.String())
	}
	assertProjection("create conflict", w.Body.String())
	selfBody := fmt.Sprintf(`{"room_id":1,"title":"candidate","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":2,"exceptions":[{"original_starts":%d,"action":"override","room_id":1,"starts":%d,"ends":%d}]}`, start.Unix(), start.AddDate(0, 0, 1).Unix(), start.Unix(), start.Add(30*time.Minute).Unix())
	selfReq := httptest.NewRequest(http.MethodPost, "https://example.test/api/series", strings.NewReader(selfBody))
	selfReq.Header.Set("Origin", "https://example.test")
	selfReq.Header.Set("X-CSRF-Token", "csrf")
	selfReq.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, selfReq)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"kind":"self"`) {
		t.Fatalf("self conflict=%d body=%s", w.Code, w.Body.String())
	}
	assertProjection("self conflict", w.Body.String())
	if _, err := db.Exec(`INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id) VALUES(1,'other','other host',0,?,1)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(2,?,?,?)`, start.Unix(), start.Unix(), start.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO conflict_alerts(series_a,original_a,series_b,original_b) VALUES(1,?,2,?)`, start.Unix(), start.Unix()); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "https://example.test/api/alerts", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("alerts=%d body=%s", w.Code, w.Body.String())
	}
	assertProjection("alerts", w.Body.String())
	config := defaultDisplayConfig()
	config.Blocks[2].RoomID = 1
	configRaw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE rooms SET show_title=1,show_organizer=1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO devices(name,public_id,display_config) VALUES('screen','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',?)`, string(configRaw)); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://example.test/api/display/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("display=%d body=%s", w.Code, w.Body.String())
	}
	assertProjection("display", w.Body.String())
	if _, err := db.Exec(`UPDATE series_occurrences SET title='public title', organizer=NULL WHERE series_id=1`); err != nil {
		t.Fatal(err)
	}
	w = previewRequest(handler, token, body)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "secret host") || !strings.Contains(w.Body.String(), "public title") {
		t.Fatalf("preview organizer inheritance: %d %s", w.Code, w.Body.String())
	}
	w = create()
	if w.Code != http.StatusConflict || strings.Contains(w.Body.String(), "secret host") || !strings.Contains(w.Body.String(), "public title") {
		t.Fatalf("create conflict organizer inheritance: %d %s", w.Code, w.Body.String())
	}
	r = httptest.NewRequest(http.MethodGet, "https://example.test/api/alerts", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "secret host") || !strings.Contains(w.Body.String(), "public title") {
		t.Fatalf("alerts organizer inheritance: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://example.test/api/display/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", nil))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "secret host") || !strings.Contains(w.Body.String(), "public title") {
		t.Fatalf("display organizer inheritance: %d %s", w.Code, w.Body.String())
	}
}
