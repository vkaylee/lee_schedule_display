package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAlertsIncludeContextAndRedactPrivateSeries(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "alerts-ctx.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	at := now.Add(2 * time.Hour).Unix()
	token := strings.Repeat("c", 43)
	if _, err = db.Exec(`INSERT INTO rooms(name) VALUES('Boardroom');
INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02');`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO sessions VALUES(?,1,'csrf',?)`, tokenHash(token), now.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES
	(1,'Public Sync','Alice',0,'{"rule":{"Count":1,"Until":"0001-01-01T00:00:00Z"}}',1,1),
	(1,'Secret Board','CEO',1,'{"rule":{"Count":1,"Until":"0001-01-01T00:00:00Z"}}',1,1);
INSERT INTO series_occurrences(series_id,original_starts,starts,ends,version) VALUES
	(1,?,?,?,2),
	(2,?,?,?,3)`, at, at, at+1800, at, at, at+1800); err != nil {
		t.Fatal(err)
	}
	if err = runConflictScan(&WriteDB{db}, now); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	req := httptest.NewRequest(http.MethodGet, "https://example.test/api/alerts", nil)
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("alerts: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "Secret Board") || strings.Contains(w.Body.String(), "CEO") {
		t.Fatalf("alerts leaked private series details: %s", w.Body.String())
	}
	var got []struct {
		ID         int64  `json:"id"`
		RoomID     int64  `json:"room_id"`
		RoomName   string `json:"room_name"`
		SeriesA    int64  `json:"series_a"`
		StartsA    int64  `json:"starts_a"`
		EndsA      int64  `json:"ends_a"`
		TitleA     string `json:"title_a"`
		PrivateA   bool   `json:"private_a"`
		VersionA   int64  `json:"version_a"`
		SeriesB    int64  `json:"series_b"`
		StartsB    int64  `json:"starts_b"`
		EndsB      int64  `json:"ends_b"`
		TitleB     string `json:"title_b"`
		OrganizerB string `json:"organizer_b"`
		PrivateB   bool   `json:"private_b"`
		VersionB   int64  `json:"version_b"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got) != 1 {
		t.Fatalf("unmarshal alerts: %v body=%s", err, w.Body.String())
	}
	a := got[0]
	if a.RoomID != 1 || a.RoomName != "Boardroom" || a.TitleA != "Public Sync" || a.PrivateA || a.VersionA != 2 || !a.PrivateB || a.TitleB != "" || a.OrganizerB != "" || a.VersionB != 3 || a.StartsA != at || a.EndsB != at+1800 {
		t.Fatalf("unexpected alert payload: %+v", a)
	}
}

func TestPublicDisplayMarksActiveConflictUnknownAndRecoversImmediately(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "disp-conflict.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	token := strings.Repeat("d", 43)
	pubID := strings.Repeat("f", 32)
	if _, err = db.Exec(`INSERT INTO rooms(name) VALUES('Room F');
INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02');
INSERT INTO sessions VALUES(?,1,'csrf',?)`, tokenHash(token), now.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	insertTestDisplay(t, db, 1, pubID)
	// Simulate two series occurrences overlapping right now (late-discovered conflict).
	if _, err = db.Exec(`INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES
		(1,'S1','Alice',0,'{"rule":{"Count":1,"Until":"0001-01-01T00:00:00Z"}}',1,?),
		(1,'S2','Bob',0,'{"rule":{"Count":1,"Until":"0001-01-01T00:00:00Z"}}',1,?)`,
		now.AddDate(1, 0, 0).Unix(), now.AddDate(1, 0, 0).Unix(),
	); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES
		(1,?,?,?),
		(2,?,?,?)`,
		now.Add(-5*time.Minute).Unix(), now.Add(-5*time.Minute).Unix(), now.Add(25*time.Minute).Unix(),
		now.Add(-2*time.Minute).Unix(), now.Add(-2*time.Minute).Unix(), now.Add(28*time.Minute).Unix(),
	); err != nil {
		t.Fatal(err)
	}
	if err = runConflictScan(&WriteDB{db}, now); err != nil {
		t.Fatal(err)
	}

	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	getDisplay := func() (int64, *int64) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://example.test/api/display/"+pubID, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("display: %d %s", w.Code, w.Body.String())
		}
		var payload struct {
			Now   int64                 `json:"now"`
			Rooms map[string]publicRoom `json:"rooms"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload.Now, payload.Rooms["1"].ValidUntil
	}

	// Active conflict at now forces valid_until <= now (kiosk treats room as Unknown).
	srvNow, validUntil := getDisplay()
	if validUntil == nil || *validUntil > srvNow {
		t.Fatalf("expected valid_until <= now (%d) during active overlap, got %v", srvNow, validUntil)
	}

	// Resolving occurrence 2 immediately recovers public display BEFORE next worker scan.
	cancelReq := httptest.NewRequest(http.MethodPost, "https://example.test/api/series/2/occurrences/"+jsonNum(now.Add(-2*time.Minute).Unix())+"/cancel", nil)
	cancelReq.Header.Set("Origin", "https://example.test")
	cancelReq.Header.Set("X-CSRF-Token", "csrf")
	cancelReq.Header.Set("If-Match", "1")
	cancelReq.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	cancelRec := httptest.NewRecorder()
	h.ServeHTTP(cancelRec, cancelReq)
	if cancelRec.Code != http.StatusNoContent {
		t.Fatalf("cancel occurrence: %d %s", cancelRec.Code, cancelRec.Body.String())
	}
	srvNow, validUntil = getDisplay()
	if validUntil != nil && *validUntil <= srvNow {
		t.Fatalf("expected recovery after conflict resolved before next scan, got valid_until=%d now=%d", *validUntil, srvNow)
	}

	// If room scan is marked failed, public display stays Unknown even with no conflicts.
	if _, err = db.Exec("UPDATE room_scan_status SET failed=1 WHERE room_id=1"); err != nil {
		t.Fatal(err)
	}
	// Add an active unbounded series so coverage is required.
	if _, err = db.Exec(`INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES
		(1,'Unbounded','Alice',0,'{"rule":{"Frequency":1,"Interval":1,"Count":0,"Until":"0001-01-01T00:00:00Z"}}',1,?)`,
		now.AddDate(1, 0, 0).Unix()); err != nil {
		t.Fatal(err)
	}
	srvNow, validUntil = getDisplay()
	if validUntil == nil || *validUntil > srvNow {
		t.Fatalf("expected valid_until <= now when room scan failed, got %v (now=%d)", validUntil, srvNow)
	}
}
