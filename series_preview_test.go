package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lee_schedule_display/recurrence"
)

func TestSeriesPreviewFindsAndRedactsConflictsWithoutWriting(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "preview.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO rooms(name) VALUES('room'); INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("p", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 7)
	if _, err = db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'single secret','organizer secret',1,?,?)", start.Unix(), start.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	body := fmt.Sprintf(`{"room_id":1,"title":"preview title","organizer":"preview host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":2}`, start.Unix())
	req := httptest.NewRequest(http.MethodPost, "https://example.test/api/series/preview", strings.NewReader(body))
	req.Header.Set("Origin", "https://example.test")
	req.Header.Set("X-CSRF-Token", "csrf")
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	for _, secret := range []string{"single secret", "organizer secret", `"id":1`} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("private data leaked (%q): %s", secret, w.Body.String())
		}
	}
	if !strings.Contains(w.Body.String(), `"kind":"booking"`) || !strings.Contains(w.Body.String(), `"checked_from"`) || !strings.Contains(w.Body.String(), `"checked_through"`) {
		t.Fatalf("incomplete result: %s", w.Body.String())
	}
	var bookings, series, occurrences, coverage int
	for table, target := range map[string]*int{"bookings": &bookings, "booking_series": &series, "series_occurrences": &occurrences, "materialization_coverage": &coverage} {
		if err = db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	if bookings != 1 || series != 0 || occurrences != 0 || coverage != 0 {
		t.Fatalf("preview wrote database: bookings=%d series=%d occurrences=%d coverage=%d", bookings, series, occurrences, coverage)
	}
	var result seriesPreviewResult
	if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.CheckedFrom != start.Unix() || result.CheckedThrough != start.Add(24*time.Hour+30*time.Minute).Unix() || len(result.Occurrences) != 1 || len(result.Occurrences[0].Conflicts) != 1 {
		t.Fatalf("finite preview scope/conflict incorrect: %+v", result)
	}
}

func TestSeriesPreviewReportsConflictAfterOccurrenceOutputLimit(t *testing.T) {
	db, token, handler := previewTestDB(t)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	late := start.Add(150 * 24 * time.Hour)
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'late conflict','organizer',0,?,?)", late.Unix(), late.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"room_id":1,"title":"candidate","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":200}`, start.Unix())
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	found := false
	for _, occurrence := range result.Occurrences {
		for _, conflict := range occurrence.Conflicts {
			if conflict.Starts == late.Unix() {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("late conflict omitted despite full recurrence check: truncated=%t occurrences=%d", result.Truncated, len(result.Occurrences))
	}
}

func TestSeriesPreviewMaterializesDurationOverlapBeforeStart(t *testing.T) {
	db, token, handler := previewTestDB(t)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	existingStart := start.Add(-time.Hour)
	rule := recurrence.Rule{Start: existingStart, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Duration: 2 * time.Hour}
	raw, err := json.Marshal(storedSeriesRule{Rule: rule, Location: time.UTC.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'overlap','host',0,?,1,?)", string(raw), start.Add(-24*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"room_id":1,"title":"candidate","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":1}`, start.Unix())
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	if len(result.Occurrences) != 1 || len(result.Occurrences[0].Conflicts) != 1 {
		t.Fatalf("overlapping series occurrence before requested start omitted: %+v", result)
	}
	var stored int
	if err = db.QueryRow("SELECT COUNT(*) FROM series_occurrences").Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("materialization persisted: %d %v", stored, err)
	}
}

func TestSeriesPreviewChecksThroughHorizonExclusiveNotBeyond(t *testing.T) {
	db, token, handler := previewTestDB(t)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	horizon := start.AddDate(1, 0, 0)
	lateStart := horizon.Add(-24 * time.Hour)
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'last overlap','host',0,?,?)", lateStart.Unix(), lateStart.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'past horizon','host',0,?,?)", horizon.Add(24*time.Hour).Unix(), horizon.Add(25*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"room_id":1,"title":"unbounded","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1}`, start.Unix())
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	if result.CheckedThrough != horizon.Unix() {
		t.Fatalf("claimed coverage exceeds exclusive horizon: got %d want %d", result.CheckedThrough, horizon.Unix())
	}
	var materialized int
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences").Scan(&materialized); err != nil {
		t.Fatal(err)
	}
	if materialized != 0 {
		t.Fatalf("preview persisted materialization: count=%d", materialized)
	}
	found := false
	for _, occurrence := range result.Occurrences {
		for _, conflict := range occurrence.Conflicts {
			if conflict.Starts == lateStart.Unix() {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("last in-range occurrence conflict omitted: %+v", result)
	}
}

func TestSeriesPreviewUnboundedLastOccurrenceExtendsBeyondHorizon(t *testing.T) {
	db, token, handler := previewTestDB(t)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	weekday := int(start.Weekday())
	body := fmt.Sprintf(`{"room_id":1,"title":"long","organizer":"host","starts":%d,"duration_seconds":604800,"frequency":2,"interval":1,"weekdays":[%d]}`, start.Unix(), weekday)
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	if result.CheckedThrough != start.AddDate(1, 0, 0).Unix() {
		t.Fatalf("last occurrence end not included in checked coverage: %+v", result)
	}
	var stored int
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences").Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("materialization persisted: %d %v", stored, err)
	}
}

func TestSeriesPreviewIgnoresUnrelatedRoomDSTFailure(t *testing.T) {
	db, token, handler := previewTestDB(t)
	if _, err := db.Exec("INSERT INTO rooms(name) VALUES('unrelated')"); err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	bad := recurrence.Rule{Start: time.Date(2024, 3, 9, 7, 30, 0, 0, time.UTC), Location: zone, Frequency: recurrence.Daily, Interval: 1, Duration: time.Hour}
	raw, err := json.Marshal(storedSeriesRule{Rule: bad, Location: zone.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(2,'bad','host',0,?,1,0)", string(raw)); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 10)
	body := fmt.Sprintf(`{"room_id":1,"title":"valid","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":2}`, start.Unix())
	w := previewRequest(handler, token, body)
	if w.Code != http.StatusOK {
		t.Fatalf("unrelated DST failure blocked preview: %d %s", w.Code, w.Body.String())
	}
}

func TestSeriesPreviewFiniteDetectsUnmaterializedUnboundedConflictAfterHorizon(t *testing.T) {
	db, token, handler := previewTestDB(t)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	storedRule := recurrence.Rule{Start: start, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Duration: time.Hour}
	raw, err := json.Marshal(storedSeriesRule{Rule: storedRule, Location: time.UTC.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'existing','host',0,?,1,?)", string(raw), time.Now().AddDate(0, 1, 0).Unix()); err != nil {
		t.Fatal(err)
	}
	conflictAt := start.Add(400 * 24 * time.Hour)
	body := fmt.Sprintf(`{"room_id":1,"title":"finite","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":1}`, conflictAt.Unix())
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	found := false
	for _, item := range result.Occurrences {
		for _, conflict := range item.Conflicts {
			if conflict.Kind == "series" && conflict.Starts == conflictAt.Unix() {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("unbounded conflict outside one-year materialization range omitted: truncated=%t occurrences=%d", result.Truncated, len(result.Occurrences))
	}
	var materialized int
	if err = db.QueryRow("SELECT COUNT(*) FROM series_occurrences").Scan(&materialized); err != nil || materialized != 0 {
		t.Fatalf("materialization persisted: %d %v", materialized, err)
	}
}

func TestSeriesPreviewDetectsUnmaterializedUnboundedConflictBeyondHorizon(t *testing.T) {
	db, token, handler := previewTestDB(t)
	base := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	unboundedStart := base.Add(100 * 24 * time.Hour)
	storedRule := recurrence.Rule{Start: unboundedStart, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Duration: time.Hour}
	raw, err := json.Marshal(storedSeriesRule{Rule: storedRule, Location: time.UTC.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'existing','host',0,?,1,?)", string(raw), time.Now().AddDate(0, 1, 0).Unix()); err != nil {
		t.Fatal(err)
	}
	finiteStart := unboundedStart.Add(400 * 24 * time.Hour)
	body := fmt.Sprintf(`{"room_id":1,"title":"finite","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":1}`, finiteStart.Unix())
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	found := false
	for _, item := range result.Occurrences {
		for _, conflict := range item.Conflicts {
			if conflict.Kind == "series" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("unmaterialized existing series conflict omitted: %+v", result)
	}
	var materialized int
	if err = db.QueryRow("SELECT COUNT(*) FROM series_occurrences").Scan(&materialized); err != nil || materialized != 0 {
		t.Fatalf("preview materialization persisted: %d %v", materialized, err)
	}
}

func TestSeriesPreviewOverrideMovedRoomOutsideWindowFailsClosed(t *testing.T) {
	db, token, handler := previewTestDB(t)
	if _, err := db.Exec("INSERT INTO rooms(name) VALUES('other')"); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	storedRule := recurrence.Rule{Start: base, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Duration: time.Hour}
	raw, err := json.Marshal(storedSeriesRule{Rule: storedRule, Location: time.UTC.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'moved','host',0,?,1,?)", string(raw), time.Now().AddDate(0, 1, 0).Unix()); err != nil {
		t.Fatal(err)
	}
	moved := base.AddDate(1, 0, 0)
	if _, err = db.Exec("INSERT INTO series_occurrences(series_id,original_starts,starts,ends,room_id) VALUES(1,?,?,?,2)", base.Unix(), moved.Unix(), moved.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	finiteStart := moved
	body := fmt.Sprintf(`{"room_id":2,"title":"finite","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":1}`, finiteStart.Unix())
	w := previewRequest(handler, token, body)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("moved override preview: %d %s", w.Code, w.Body.String())
	}
	if len(result.Occurrences) != 1 || len(result.Occurrences[0].Conflicts) != 1 || result.Occurrences[0].Conflicts[0].RoomID != 2 {
		t.Fatalf("moved override outside base room window omitted: %+v", result)
	}
}

func TestSeriesPreviewFinitePastDoesNotMaterializeBeyondLastOccurrence(t *testing.T) {
	_, token, handler := previewTestDB(t)
	past := time.Now().UTC().Truncate(time.Second).AddDate(0, -2, 0)
	body := fmt.Sprintf(`{"room_id":1,"title":"past","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":2}`, past.Unix())
	w := previewRequest(handler, token, body)
	if w.Code != http.StatusOK {
		t.Fatalf("past finite preview: %d %s", w.Code, w.Body.String())
	}
	var result seriesPreviewResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	wantThrough := past.Add(24*time.Hour + 30*time.Minute).Unix()
	if result.CheckedThrough != wantThrough {
		t.Fatalf("finite checked_through: got %d want %d", result.CheckedThrough, wantThrough)
	}
}

func TestSeriesPreviewRejectsEmptyFiniteSeries(t *testing.T) {
	_, token, handler := previewTestDB(t)
	starts := time.Now().UTC().Truncate(time.Second).AddDate(0, -2, 0)
	body := fmt.Sprintf(`{"room_id":1,"title":"empty","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"until":"2020-01-01"}`, starts.Unix())
	w := previewRequest(handler, token, body)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty finite series returned success: %d %s", w.Code, w.Body.String())
	}
}

func previewTestDB(t *testing.T) (*sql.DB, string, http.Handler) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "preview-extra.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO rooms(name) VALUES('room'); INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("r", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	return db, token, handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
}

func previewRequest(handler http.Handler, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "https://example.test/api/series/preview", strings.NewReader(body))
	req.Header.Set("Origin", "https://example.test")
	req.Header.Set("X-CSRF-Token", "csrf")
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func TestSeriesPreviewBoundsUnboundedHorizon(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "unbounded-preview.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO rooms(name) VALUES('room'); INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("u", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 2)
	body := fmt.Sprintf(`{"room_id":1,"title":"unbounded","organizer":"host","starts":%d,"duration_seconds":1800,"frequency":1,"interval":1}`, start.Unix())
	req := httptest.NewRequest(http.MethodPost, "https://example.test/api/series/preview", strings.NewReader(body))
	req.Header.Set("Origin", "https://example.test")
	req.Header.Set("X-CSRF-Token", "csrf")
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var result seriesPreviewResult
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	if result.CheckedFrom != start.Unix() || result.CheckedThrough != start.AddDate(1, 0, 0).Unix() || len(result.Occurrences) != 0 || result.Truncated {
		t.Fatalf("unbounded preview scope/limit incorrect: %+v", result)
	}
	var materialized int
	if err = db.QueryRow("SELECT COUNT(*) FROM series_occurrences").Scan(&materialized); err != nil || materialized != 0 {
		t.Fatalf("materialization escaped rollback: %d %v", materialized, err)
	}
}

func TestSeriesPreviewRequiresSessionAndCSRF(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "auth-preview.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	for _, tc := range []struct {
		name         string
		cookie, csrf string
		want         int
	}{{"session", "", "csrf", 401}, {"csrf", token, "wrong", 403}} {
		req := httptest.NewRequest(http.MethodPost, "https://example.test/api/series/preview", strings.NewReader(`{}`))
		req.Header.Set("Origin", "https://example.test")
		req.Header.Set("X-CSRF-Token", tc.csrf)
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: "__Host-session", Value: tc.cookie})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.name, w.Code, tc.want)
		}
	}
}
