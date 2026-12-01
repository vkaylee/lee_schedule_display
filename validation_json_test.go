package main

import (
	"database/sql"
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

func TestValidationAndStrictJSON(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "val.db")+"?_pragma=busy_timeout(5000)")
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
	token := strings.Repeat("v", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, 14)
	rule := recurrence.Rule{Start: start, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Count: 2, Duration: time.Hour}
	if err = storeSeries(&WriteDB{db}, token, "csrf", booking{RoomID: 1, Title: "seed", Organizer: "admin"}, rule); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	post := func(path, body string, ifMatch ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "https://example.test"+path, strings.NewReader(body))
		req.Header.Set("Origin", "https://example.test")
		req.Header.Set("X-CSRF-Token", "csrf")
		if len(ifMatch) > 0 {
			req.Header.Set("If-Match", ifMatch[0])
		}
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	bStart := start.Add(72 * time.Hour).Unix()
	bEnd := bStart + 1800
	occOrig := start.Unix()
	occPath := fmt.Sprintf("/api/series/1/occurrences/%d", occOrig)

	invalidSpecs := []struct {
		name      string
		roomID    int64
		title     string
		organizer string
	}{
		{"zero_room", 0, "ok", "org"},
		{"empty_title", 1, "", "org"},
		{"spaced_title", 1, " ok ", "org"},
		{"long_title", 1, strings.Repeat("a", 257), "org"},
		{"empty_organizer", 1, "ok", ""},
		{"spaced_organizer", 1, "ok", " org"},
		{"long_organizer", 1, "ok", strings.Repeat("b", 129)},
	}
	for _, tc := range invalidSpecs {
		t.Run("validation/"+tc.name, func(t *testing.T) {
			bookingBody := fmt.Sprintf(`{"room_id":%d,"title":%q,"organizer":%q,"starts":%d,"ends":%d}`, tc.roomID, tc.title, tc.organizer, bStart, bEnd)
			if w := post("/api/bookings", bookingBody); w.Code != http.StatusBadRequest {
				t.Fatalf("booking %s: got %d (%s)", tc.name, w.Code, w.Body.String())
			}
			occBody := fmt.Sprintf(`{"room_id":%d,"title":%q,"organizer":%q,"starts":%d,"ends":%d,"version":1}`, tc.roomID, tc.title, tc.organizer, bStart+3600, bEnd+3600)
			if w := post(occPath, occBody); w.Code != http.StatusBadRequest {
				t.Fatalf("occurrence %s: got %d (%s)", tc.name, w.Code, w.Body.String())
			}
			seriesBody := fmt.Sprintf(`{"room_id":%d,"title":%q,"organizer":%q,"starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":2}`, tc.roomID, tc.title, tc.organizer, bStart+7200)
			for _, p := range []string{"/api/series/preview", "/api/series"} {
				if w := post(p, seriesBody); w.Code != http.StatusBadRequest {
					t.Fatalf("%s %s: got %d (%s)", p, tc.name, w.Code, w.Body.String())
				}
			}
			scopeBody := fmt.Sprintf(`{"scope":"all","version":1,"room_id":%d,"title":%q,"organizer":%q,"starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":2}`, tc.roomID, tc.title, tc.organizer, start.Unix())
			if w := post("/api/series/1", scopeBody); w.Code != http.StatusBadRequest {
				t.Fatalf("series scope %s: got %d (%s)", tc.name, w.Code, w.Body.String())
			}
		})
	}

	maxTitle := strings.Repeat("t", 256)
	maxOrg := strings.Repeat("o", 128)
	if w := post("/api/bookings", fmt.Sprintf(`{"room_id":1,"title":%q,"organizer":%q,"starts":%d,"ends":%d}`, maxTitle, maxOrg, bStart, bEnd)); w.Code != http.StatusCreated {
		t.Fatalf("booking max len: %d %s", w.Code, w.Body.String())
	}
	if w := post("/api/series/preview", fmt.Sprintf(`{"room_id":1,"title":%q,"organizer":%q,"starts":%d,"duration_seconds":1800,"frequency":1,"interval":1,"count":2}`, maxTitle, maxOrg, bStart+7200)); w.Code != http.StatusOK {
		t.Fatalf("preview max len: %d %s", w.Code, w.Body.String())
	}

	strictCases := []struct {
		name string
		path string
		body string
	}{
		{"booking_unknown", "/api/bookings", fmt.Sprintf(`{"room_id":1,"title":"x","organizer":"y","starts":%d,"ends":%d,"extra":1}`, bStart, bEnd)},
		{"booking_trailing", "/api/bookings", fmt.Sprintf(`{"room_id":1,"title":"x","organizer":"y","starts":%d,"ends":%d}{}`, bStart, bEnd)},
		{"booking_oversized", "/api/bookings", `{"title":"` + strings.Repeat("x", 4096) + `"}`},
		{"occ_unknown", occPath, fmt.Sprintf(`{"room_id":1,"title":"x","organizer":"y","starts":%d,"ends":%d,"version":1,"extra":1}`, bStart, bEnd)},
		{"occ_trailing", occPath, fmt.Sprintf(`{"room_id":1,"title":"x","organizer":"y","starts":%d,"ends":%d,"version":1}{}`, bStart, bEnd)},
		{"series_unknown", "/api/series", `{"room_id":1,"title":"x","organizer":"y","extra":1}`},
		{"series_trailing", "/api/series", `{"room_id":1,"title":"x","organizer":"y"}{}`},
		{"scope_unknown", "/api/series/1", `{"scope":"all","version":1,"extra":1}`},
		{"cancel_unknown", "/api/series/1/cancel", `{"scope":"all","extra":1}`},
		{"cancel_oversized", "/api/series/1/cancel", `{"scope":"` + strings.Repeat("a", 1024) + `"}`},
	}
	for _, tc := range strictCases {
		t.Run("json/"+tc.name, func(t *testing.T) {
			if w := post(tc.path, tc.body, "1"); w.Code != http.StatusBadRequest {
				t.Fatalf("%s: got %d (%s)", tc.name, w.Code, w.Body.String())
			}
		})
	}

	if w := post(occPath+"/cancel", "", "1"); w.Code != http.StatusNoContent {
		t.Fatalf("occurrence cancel without body: %d %s", w.Code, w.Body.String())
	}
}
