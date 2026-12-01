package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lee_schedule_display/recurrence"
)

func setupSeriesExceptionsDB(t *testing.T, loc *time.Location) (*sql.DB, http.Handler, string, string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "series-exc.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO rooms(name) VALUES('Room 1'),('Room 2');
INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02'),('other',X'03',X'04')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("e", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, loc)
	return db, h, token, "csrf"
}

func postJSON(t *testing.T, h http.Handler, path, token, csrf string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "https://example.test"+path, &buf)
	req.Header.Set("Origin", "https://example.test")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestPreviewSeriesWithExceptionsAndOverrideRooms(t *testing.T) {
	db, h, token, csrf := setupSeriesExceptionsDB(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(48 * time.Hour)
	day2 := start.Add(24 * time.Hour)
	day3 := start.Add(48 * time.Hour)
	// Room 1 occupied on day 1 and day 2; Room 2 occupied (private) at shifted slot on day 2.
	if _, err := db.Exec(`INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES
		(1,'Block 1','host',0,?,?),
		(1,'Block 2','host',0,?,?),
		(2,'Secret Room 2','Secret Org',1,?,?)`,
		start.Unix(), start.Add(time.Hour).Unix(),
		day2.Unix(), day2.Add(time.Hour).Unix(),
		day2.Add(2*time.Hour).Unix(), day2.Add(3*time.Hour).Unix(),
	); err != nil {
		t.Fatal(err)
	}
	// Skip day 1, override day 2 to Room 2 overlapping the private booking, plus override day 3 onto day 2's override slot? Let's test override conflict + self overlap separately.
	w := postJSON(t, h, "/api/series/preview", token, csrf, map[string]any{
		"room_id": 1, "title": "Daily", "organizer": "host", "starts": start.Unix(),
		"duration_seconds": 3600, "frequency": 1, "interval": 1, "count": 3,
		"exceptions": []map[string]any{
			{"original_starts": start.Unix(), "action": "skip"},
			{"original_starts": day2.Unix(), "action": "override", "room_id": 2, "starts": day2.Add(2 * time.Hour).Unix(), "ends": day2.Add(3 * time.Hour).Unix()},
		},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("preview with exceptions: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "Secret Room 2") || strings.Contains(w.Body.String(), "Secret Org") {
		t.Fatalf("private conflict leaked: %s", w.Body.String())
	}
	var res seriesPreviewResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.TotalOccurrences != 3 || res.Unbounded {
		t.Fatalf("unexpected totals: %+v", res)
	}
	if len(res.Occurrences) != 1 || res.Occurrences[0].OriginalStarts != day2.Unix() || len(res.Occurrences[0].Conflicts) != 1 || !res.Occurrences[0].Conflicts[0].Private {
		t.Fatalf("expected only day2 override conflict, got %+v", res.Occurrences)
	}

	// Self-overlap caused by moving day 3 onto day 2's free slot on Room 1 (if day 2 wasn't moved) or moving day 1 onto day 3 on Room 1.
	w = postJSON(t, h, "/api/series/preview", token, csrf, map[string]any{
		"room_id": 1, "title": "Daily", "organizer": "host", "starts": start.Unix(),
		"duration_seconds": 3600, "frequency": 1, "interval": 1, "count": 3,
		"exceptions": []map[string]any{
			{"original_starts": start.Unix(), "action": "override", "room_id": 1, "starts": day3.Unix(), "ends": day3.Add(time.Hour).Unix()},
			{"original_starts": day2.Unix(), "action": "skip"},
		},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("preview self-overlap: %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	foundSelf := false
	for _, occ := range res.Occurrences {
		for _, c := range occ.Conflicts {
			if c.Kind == "self" {
				foundSelf = true
			}
		}
	}
	if !foundSelf {
		t.Fatalf("expected self conflict in preview, got %+v", res.Occurrences)
	}
}

func TestCreateSeriesWithSkipAndOverrideExceptions(t *testing.T) {
	db, h, token, csrf := setupSeriesExceptionsDB(t, time.UTC)
	pub1 := strings.Repeat("1", 32)
	pub2 := strings.Repeat("2", 32)
	insertTestDisplay(t, db, 1, pub1)
	insertTestDisplay(t, db, 2, pub2)
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	day2 := start.Add(24 * time.Hour)
	day3 := start.Add(48 * time.Hour)
	if _, err := db.Exec(`INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES
		(1,'Occupied 1','other',0,?,?),
		(1,'Occupied 2','other',0,?,?)`,
		start.Unix(), start.Add(time.Hour).Unix(),
		day2.Unix(), day2.Add(time.Hour).Unix(),
	); err != nil {
		t.Fatal(err)
	}

	basePayload := map[string]any{
		"room_id": 1, "title": "Standup", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 3600, "frequency": 1, "interval": 1, "count": 3,
	}
	// Legacy client without exceptions gets plain 409 and creates nothing.
	if w := postJSON(t, h, "/api/series", token, csrf, basePayload); w.Code != http.StatusConflict {
		t.Fatalf("expected 409 without exceptions, got %d %s", w.Code, w.Body.String())
	}
	var seriesCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM booking_series").Scan(&seriesCount); err != nil || seriesCount != 0 {
		t.Fatalf("partial series created: %d %v", seriesCount, err)
	}

	// Create with skip day 1 and override day 2 -> Room 2 (+2h).
	movedStart := day2.Add(2 * time.Hour).Unix()
	movedEnd := day2.Add(3 * time.Hour).Unix()
	withExc := map[string]any{
		"room_id": 1, "title": "Standup", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 3600, "frequency": 1, "interval": 1, "count": 3,
		"exceptions": []map[string]any{
			{"original_starts": start.Unix(), "action": "skip"},
			{"original_starts": day2.Unix(), "action": "override", "room_id": 2, "starts": movedStart, "ends": movedEnd},
		},
	}
	if w := postJSON(t, h, "/api/series", token, csrf, withExc); w.Code != http.StatusCreated {
		t.Fatalf("create with exceptions: %d %s", w.Code, w.Body.String())
	}

	// Verify DB state of occurrences and audit.
	var canceled, skipped bool
	if err := db.QueryRow("SELECT canceled,skipped FROM series_occurrences WHERE series_id=1 AND original_starts=?", start.Unix()).Scan(&canceled, &skipped); err != nil || !canceled || !skipped {
		t.Fatalf("day1 skip flags canceled=%t skipped=%t err=%v", canceled, skipped, err)
	}
	var occRoom int64
	var occStarts, occEnds int64
	if err := db.QueryRow("SELECT COALESCE(room_id,0),starts,ends,canceled,skipped FROM series_occurrences WHERE series_id=1 AND original_starts=?", day2.Unix()).Scan(&occRoom, &occStarts, &occEnds, &canceled, &skipped); err != nil || occRoom != 2 || occStarts != movedStart || occEnds != movedEnd || canceled || skipped {
		t.Fatalf("day2 override state room=%d starts=%d ends=%d c=%t s=%t err=%v", occRoom, occStarts, occEnds, canceled, skipped, err)
	}
	var skipAudit, ovAudit int
	_ = db.QueryRow("SELECT COUNT(*) FROM occurrence_audit WHERE series_id=1 AND original_starts=? AND action='skip'", start.Unix()).Scan(&skipAudit)
	_ = db.QueryRow("SELECT COUNT(*) FROM occurrence_audit WHERE series_id=1 AND original_starts=? AND action='override'", day2.Unix()).Scan(&ovAudit)
	if skipAudit != 1 || ovAudit != 1 {
		t.Fatalf("expected audit rows skip=%d override=%d", skipAudit, ovAudit)
	}

	// GET /api/series exposes skipped flag.
	getReq := httptest.NewRequest(http.MethodGet, "https://example.test/api/series", nil)
	getReq.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), `"skipped":true`) {
		t.Fatalf("GET /api/series missing skipped flag: %d %s", getRec.Code, getRec.Body.String())
	}

	// Slot originally occupied on Room 1 day 2 is free once single booking is removed.
	if _, err := db.Exec("DELETE FROM bookings"); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []struct {
		room  int64
		start int64
		end   int64
		want  int
	}{
		{1, start.Unix(), start.Add(time.Hour).Unix(), http.StatusCreated},       // skipped slot free
		{1, day2.Unix(), day2.Add(time.Hour).Unix(), http.StatusCreated},         // original slot of moved occurrence free
		{2, movedStart, movedEnd, http.StatusConflict},                           // moved slot on Room 2 blocked
		{1, day3.Unix(), day3.Add(time.Hour).Unix(), http.StatusConflict},        // day3 normal occurrence blocked
	} {
		w := postJSON(t, h, "/api/bookings", token, csrf, map[string]any{
			"room_id": slot.room, "title": "Probe", "organizer": "admin", "private": false,
			"starts": slot.start, "ends": slot.end,
		})
		if w.Code != slot.want {
			t.Fatalf("booking probe %+v: got %d want %d (%s)", slot, w.Code, slot.want, w.Body.String())
		}
	}
}

func TestCreateSeriesWithExceptionsValidationAndStaleConflict(t *testing.T) {
	db, h, token, csrf := setupSeriesExceptionsDB(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	day2 := start.Add(24 * time.Hour)

	badPayloads := []map[string]any{
		// Duplicate original_starts
		{
			"room_id": 1, "title": "S", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
			"exceptions": []map[string]any{
				{"original_starts": start.Unix(), "action": "skip"},
				{"original_starts": start.Unix(), "action": "skip"},
			},
		},
		// Non-matching original_starts
		{
			"room_id": 1, "title": "S", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
			"exceptions": []map[string]any{{"original_starts": start.Add(time.Hour).Unix(), "action": "skip"}},
		},
		// Skip all occurrences
		{
			"room_id": 1, "title": "S", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
			"exceptions": []map[string]any{
				{"original_starts": start.Unix(), "action": "skip"},
				{"original_starts": day2.Unix(), "action": "skip"},
			},
		},
		// Invalid action
		{
			"room_id": 1, "title": "S", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
			"exceptions": []map[string]any{{"original_starts": start.Unix(), "action": "delete"}},
		},
		// Inactive / non-existent room on override
		{
			"room_id": 1, "title": "S", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
			"exceptions": []map[string]any{{"original_starts": start.Unix(), "action": "override", "room_id": 999, "starts": start.Unix(), "ends": start.Add(time.Hour).Unix()}},
		},
		// Skip with override fields
		{
			"room_id": 1, "title": "S", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
			"exceptions": []map[string]any{{"original_starts": start.Unix(), "action": "skip", "room_id": 2}},
		},
	}
	for i, p := range badPayloads {
		if w := postJSON(t, h, "/api/series", token, csrf, p); w.Code != http.StatusBadRequest {
			t.Fatalf("badPayload[%d]: got %d want 400 (%s)", i, w.Code, w.Body.String())
		}
	}

	// Stale preview: Room 2 receives a private booking between preview and confirm.
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(2,'Top Secret','Secret Boss',1,?,?)",
		start.Add(2*time.Hour).Unix(), start.Add(3*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	w := postJSON(t, h, "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "S", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
		"exceptions": []map[string]any{
			{"original_starts": start.Unix(), "action": "override", "room_id": 2, "starts": start.Add(2 * time.Hour).Unix(), "ends": start.Add(3 * time.Hour).Unix()},
		},
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("stale override expected 409, got %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "Top Secret") || strings.Contains(w.Body.String(), "Secret Boss") {
		t.Fatalf("409 response leaked private details: %s", w.Body.String())
	}
	var resp struct {
		Error   string              `json:"error"`
		Preview seriesPreviewResult `json:"preview"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Error != "conflict" || len(resp.Preview.Occurrences) != 1 || !resp.Preview.Occurrences[0].Conflicts[0].Private {
		t.Fatalf("expected structured redacted 409 preview, got %s (err=%v)", w.Body.String(), err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM booking_series").Scan(&count); err != nil || count != 0 {
		t.Fatalf("series leaked after 409: %d", count)
	}
}

func TestCreateSeriesIdempotencyKey(t *testing.T) {
	db, h, token, csrf := setupSeriesExceptionsDB(t, time.UTC)
	otherToken := strings.Repeat("o", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,2,'csrf2',?)", tokenHash(otherToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	payload := map[string]any{
		"room_id": 1, "title": "Weekly", "organizer": "admin", "starts": start.Unix(),
		"duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
		"idempotency_key": "retry-key-1",
		"exceptions":      []map[string]any{{"original_starts": start.Unix(), "action": "skip"}},
	}
	if w := postJSON(t, h, "/api/series", token, csrf, payload); w.Code != http.StatusCreated {
		t.Fatalf("first submit: %d %s", w.Code, w.Body.String())
	}
	if w := postJSON(t, h, "/api/series", token, csrf, payload); w.Code != http.StatusCreated {
		t.Fatalf("idempotent retry: %d %s", w.Code, w.Body.String())
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM booking_series").Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate series created on retry: %d", count)
	}

	// Same key with different payload must fail 409.
	changed := map[string]any{
		"room_id": 1, "title": "Different", "organizer": "admin", "starts": start.Unix(),
		"duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
		"idempotency_key": "retry-key-1",
	}
	if w := postJSON(t, h, "/api/series", token, csrf, changed); w.Code != http.StatusConflict {
		t.Fatalf("reused key with different payload: got %d want 409", w.Code)
	}

	// Different actor with same key on Room 2 succeeds independently.
	otherPayload := map[string]any{
		"room_id": 2, "title": "Other", "organizer": "other", "starts": start.Unix(),
		"duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
		"idempotency_key": "retry-key-1",
	}
	if w := postJSON(t, h, "/api/series", otherToken, "csrf2", otherPayload); w.Code != http.StatusCreated {
		t.Fatalf("other actor same key: %d %s", w.Code, w.Body.String())
	}
}

func TestSkippedAndOverrideLifecycleAcrossWorkerEditSplitAndRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath := "file:" + filepath.Join(dir, "life.db") + "?_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO rooms(name) VALUES('Room 1'),('Room 2'); INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("l", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)

	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	day2 := start.Add(24 * time.Hour)
	day4 := start.Add(72 * time.Hour)
	movedStart := day2.Add(3 * time.Hour).Unix()
	movedEnd := day2.Add(4 * time.Hour).Unix()

	w := postJSON(t, h, "/api/series", token, "csrf", map[string]any{
		"room_id": 1, "title": "Infinite", "organizer": "admin", "starts": start.Unix(),
		"duration_seconds": 1800, "frequency": 1, "interval": 1,
		"exceptions": []map[string]any{
			{"original_starts": start.Unix(), "action": "skip"},
			{"original_starts": day2.Unix(), "action": "override", "room_id": 2, "starts": movedStart, "ends": movedEnd},
		},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create infinite: %d %s", w.Code, w.Body.String())
	}

	// Worker scan and simulated restart must preserve skipped=1, canceled=1 and override.
	if err = runConflictScan(&WriteDB{db}, time.Now().UTC().Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err = runConflictScan(&WriteDB{db}, time.Now().UTC().Add(72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	h = handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)

	var canceled, skipped bool
	if err = db.QueryRow("SELECT canceled,skipped FROM series_occurrences WHERE series_id=1 AND original_starts=?", start.Unix()).Scan(&canceled, &skipped); err != nil || !canceled || !skipped {
		t.Fatalf("worker resurrected skipped occurrence: canceled=%t skipped=%t err=%v", canceled, skipped, err)
	}
	var ovRoom int64
	var ovStarts int64
	if err = db.QueryRow("SELECT COALESCE(room_id,0),starts FROM series_occurrences WHERE series_id=1 AND original_starts=?", day2.Unix()).Scan(&ovRoom, &ovStarts); err != nil || ovRoom != 2 || ovStarts != movedStart {
		t.Fatalf("worker overwrote override: room=%d starts=%d err=%v", ovRoom, ovStarts, err)
	}

	// Shifting start time drops original_starts of exceptions -> 409 exception_conflict.
	if w = postJSON(t, h, "/api/series/1", token, "csrf", map[string]any{
		"scope": "all", "version": 1, "room_id": 1, "title": "Infinite", "organizer": "admin",
		"starts": start.Add(time.Hour).Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "exception_conflict") {
		t.Fatalf("expected exception_conflict, got %d %s", w.Code, w.Body.String())
	}

	// In-place edit keeping original_starts preserves skipped and override.
	if w = postJSON(t, h, "/api/series/1", token, "csrf", map[string]any{
		"scope": "all", "version": 1, "room_id": 1, "title": "Renamed", "organizer": "admin",
		"starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}); w.Code != http.StatusNoContent {
		t.Fatalf("edit all preserving exceptions: %d %s", w.Code, w.Body.String())
	}
	if err = db.QueryRow("SELECT canceled,skipped FROM series_occurrences WHERE series_id=1 AND original_starts=?", start.Unix()).Scan(&canceled, &skipped); err != nil || !canceled || !skipped {
		t.Fatalf("edit all lost skipped flags: c=%t s=%t err=%v", canceled, skipped, err)
	}

	// Cancel from day 4 preserves skipped day 1 & override day 2, drops day 4+.
	req := httptest.NewRequest(http.MethodPost, "https://example.test/api/series/1/cancel", strings.NewReader(
		`{"scope":"from","original_starts":`+jsonNum(day4.Unix())+`}`))
	req.Header.Set("Origin", "https://example.test")
	req.Header.Set("X-CSRF-Token", "csrf")
	req.Header.Set("If-Match", "2")
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("cancel from day4: %d %s", rec.Code, rec.Body.String())
	}
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=1").Scan(&count); err != nil || count != 3 {
		t.Fatalf("expected 3 remaining occurrences, got %d err=%v", count, err)
	}
	// Ensure rule can still evaluate unbounded expansion check without compiler unused error.
	_ = recurrence.Daily
}

func TestSkippedAndOverrideAcrossDSTAndFarDates(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	db, h, token, csrf := setupSeriesExceptionsDB(t, ny)
	// Spring forward 2027-03-14 02:00 -> 03:00; 09:00 local stays 09:00 local across DST boundary.
	start := time.Date(2027, 3, 13, 9, 0, 0, 0, ny)
	dstDay := time.Date(2027, 3, 14, 9, 0, 0, 0, ny)
	farDay := time.Date(2030, 3, 14, 9, 0, 0, 0, ny)
	// Finite series spanning DST transition (daily 3 days) and far booking override.
	w := postJSON(t, h, "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "DST Safe", "organizer": "admin", "starts": start.Unix(),
		"duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3,
		"exceptions": []map[string]any{
			{"original_starts": dstDay.Unix(), "action": "skip"},
		},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create DST series: %d %s", w.Code, w.Body.String())
	}
	// Far finite series with an override to Room 2 in 2030.
	w = postJSON(t, h, "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "Far Series", "organizer": "admin", "starts": farDay.Unix(),
		"duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
		"exceptions": []map[string]any{
			{"original_starts": farDay.Unix(), "action": "override", "room_id": 2, "starts": farDay.Add(time.Hour).Unix(), "ends": farDay.Add(2 * time.Hour).Unix()},
		},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create far series: %d %s", w.Code, w.Body.String())
	}
	if err = runConflictScan(&WriteDB{db}, time.Date(2027, 3, 10, 0, 0, 0, 0, ny)); err != nil {
		t.Fatal(err)
	}
	var skipped, canceled bool
	if err = db.QueryRow("SELECT skipped,canceled FROM series_occurrences WHERE series_id=1 AND original_starts=?", dstDay.Unix()).Scan(&skipped, &canceled); err != nil || !skipped || !canceled {
		t.Fatalf("DST skipped occurrence lost: skipped=%t canceled=%t err=%v", skipped, canceled, err)
	}
	var farRoom int64
	if err = db.QueryRow("SELECT COALESCE(room_id,0) FROM series_occurrences WHERE series_id=2 AND original_starts=?", farDay.Unix()).Scan(&farRoom); err != nil || farRoom != 2 {
		t.Fatalf("far override lost: room=%d err=%v", farRoom, err)
	}
}
