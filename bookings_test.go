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
	"sync"
	"testing"
	"time"
)

func TestBookingConflictConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookings.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02'),('admin2',X'03',X'04'); INSERT INTO rooms(name) VALUES('room')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 43)
	otherToken := strings.Repeat("b", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix(), tokenHash(otherToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	requestAs := func(path, body, credential string) int {
		r := httptest.NewRequest("POST", "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.Header.Set("If-Match", "1")
		if credential != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: credential})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	request := func(path, body string, auth bool) int {
		credential := ""
		if auth {
			credential = token
		}
		return requestAs(path, body, credential)
	}
	body := func(start, end int64) string {
		return fmt.Sprintf(`{"room_id":1,"title":"meeting","organizer":"admin","private":true,"starts":%d,"ends":%d}`, start, end)
	}
	if code := request("/api/bookings", body(100, 200), false); code != 401 {
		t.Fatal(code)
	}
	start := make(chan struct{})
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for _, credential := range []string{token, otherToken} {
		wg.Go(func() { <-start; codes <- requestAs("/api/bookings", body(10000000000, 10000000100), credential) })
	}
	close(start)
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[201] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
	if code := request("/api/bookings", body(10000000100, 10000000200), true); code != 201 {
		t.Fatal(code)
	}
	if code := request("/api/bookings/1", strings.TrimSuffix(body(10000000150, 10000000250), "}")+`,"version":1}`, true); code != 409 {
		t.Fatal(code)
	}
	if code := request("/api/bookings/1", strings.TrimSuffix(body(10000000000, 10000000100), "}")+`,"version":1}`, true); code != 204 {
		t.Fatal(code)
	}
	if code := request("/api/bookings/1", strings.TrimSuffix(body(10000000000, 10000000100), "}")+`,"version":1}`, true); code != 409 {
		t.Fatal(code)
	}
	if code := request("/api/bookings/1/cancel", "", true); code != 409 {
		t.Fatal(code)
	}
	if code := request("/api/bookings/2/cancel", "", true); code != 204 {
		t.Fatal(code)
	}
	if code := request("/api/bookings", body(10000000100, 10000000200), true); code != 201 {
		t.Fatal(code)
	}
	if _, err = db.Exec("UPDATE rooms SET active=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM bookings").Scan(&count); err != nil || count != 3 {
		t.Fatalf("%d %v", count, err)
	}
	if code := request("/api/bookings", body(3, 4), true); code != 400 {
		t.Fatal(code)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.QueryRow("SELECT COUNT(*) FROM bookings WHERE canceled=0 AND ((starts=10000000000 AND ends=10000000100) OR (starts=10000000100 AND ends=10000000200))").Scan(&count); err != nil || count != 2 {
		t.Fatalf("after reopen: %d %v", count, err)
	}
}

func TestEndedBookingCannotBeUpdatedOrCanceled(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02'); INSERT INTO rooms(name) VALUES('room')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'ended','admin',0,?,?)", time.Now().Add(-2*time.Hour).Unix(), time.Now().Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	request := func(path, body string, version string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		if version != "" {
			r.Header.Set("If-Match", version)
		}
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	body := `{"room_id":1,"title":"changed","organizer":"admin","private":false,"starts":1700000000,"ends":1700003600,"version":1}`
	for _, tc := range []struct {
		name, path, body, version, want string
	}{
		{"update ended", "/api/bookings/1", body, "", "booking_ended"},
		{"cancel ended", "/api/bookings/1/cancel", "", "1", "booking_ended"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := request(tc.path, tc.body, tc.version)
			if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != tc.want {
				t.Fatalf("got %d %q, want 409 %q", w.Code, w.Body.String(), tc.want)
			}
		})
	}
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'active','admin',0,?,?)", time.Now().Add(time.Hour).Unix(), time.Now().Add(2*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	pastEnd := fmt.Sprintf(`{"room_id":1,"title":"active","organizer":"admin","private":false,"starts":%d,"ends":%d,"version":1}`, time.Now().Add(-2*time.Hour).Unix(), time.Now().Add(-time.Hour).Unix())
	w := request("/api/bookings/2", pastEnd, "")
	if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != "booking_end_in_past" {
		t.Fatalf("got %d %q, want 409 booking_end_in_past", w.Code, w.Body.String())
	}
	var canceled bool
	var version int
	if err := db.QueryRow("SELECT canceled,version FROM bookings WHERE id=1").Scan(&canceled, &version); err != nil || canceled || version != 1 {
		t.Fatalf("ended booking mutated: canceled=%v version=%d err=%v", canceled, version, err)
	}
	var audits int
	if err := db.QueryRow("SELECT count(*) FROM booking_audit").Scan(&audits); err != nil || audits != 0 {
		t.Fatalf("unexpected audit entries: %d, %v", audits, err)
	}
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'live','admin',0,?,?)", time.Now().Add(-time.Hour).Unix(), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	liveBody := fmt.Sprintf(`{"room_id":1,"title":"edited live","organizer":"admin","private":false,"starts":%d,"ends":%d,"version":1}`, time.Now().Add(-time.Hour).Unix(), time.Now().Add(time.Hour).Unix())
	w = request("/api/bookings/3", liveBody, "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("update live booking: got %d %q", w.Code, w.Body.String())
	}
	w = request("/api/bookings/3/cancel", "", "2")
	if w.Code != http.StatusNoContent {
		t.Fatalf("cancel live booking: got %d %q", w.Code, w.Body.String())
	}
}

func TestBookingAndSeriesCreatedBy(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,display_name,salt,password_hash) VALUES ('jdoe','Jane Doe',X'01',X'02'),('editor','Editor Two',X'03',X'04'); INSERT INTO rooms(name) VALUES ('Room A');`); err != nil {
		t.Fatal(err)
	}
	jdoeToken, editorToken := strings.Repeat("j", 43), strings.Repeat("e", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(jdoeToken), time.Now().Add(time.Hour).Unix(), tokenHash(editorToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	req := func(method, path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := req("POST", "/api/bookings", `{"room_id":1,"title":"Town Hall","organizer":"Speaker A","private":false,"starts":1893456000,"ends":1893459600,"created_by_username":"spoof"}`, jdoeToken); w.Code != 400 {
		t.Fatalf("expected strict JSON rejection, got %d", w.Code)
	}
	if w := req("POST", "/api/bookings", `{"room_id":1,"title":"Town Hall","organizer":"Speaker A","private":false,"starts":1893456000,"ends":1893459600}`, jdoeToken); w.Code != 201 {
		t.Fatalf("create booking=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/bookings/1", `{"room_id":1,"title":"Town Hall Updated","organizer":"Speaker A","private":false,"starts":1893456000,"ends":1893459600,"version":1}`, editorToken); w.Code != 204 {
		t.Fatalf("update booking=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/bookings", `{"room_id":1,"title":"Fresh Booking","organizer":"Speaker C","private":false,"starts":1893460000,"ends":1893461000}`, jdoeToken); w.Code != 201 {
		t.Fatalf("create fresh booking=%d %s", w.Code, w.Body.String())
	}
	list := req("GET", "/api/bookings", "", jdoeToken)
	if list.Code != 200 {
		t.Fatalf("bookings list=%d %s", list.Code, list.Body.String())
	}
	var listedBookings []struct {
		ID                   int64  `json:"id"`
		CreatedByUsername    string `json:"created_by_username"`
		CreatedByDisplayName string `json:"created_by_display_name"`
		LastAction           string `json:"last_action"`
		LastActionAt         int64  `json:"last_action_at"`
		LastActorUsername    string `json:"last_actor_username"`
		LastActorDisplayName string `json:"last_actor_display_name"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listedBookings); err != nil || len(listedBookings) != 2 {
		t.Fatalf("decode bookings list=%v %s", err, list.Body.String())
	}
	if listedBookings[0].CreatedByUsername != "jdoe" || listedBookings[0].CreatedByDisplayName != "Jane Doe" || listedBookings[0].LastAction != "update" || listedBookings[0].LastActionAt <= 0 || listedBookings[0].LastActorUsername != "editor" || listedBookings[0].LastActorDisplayName != "Editor Two" {
		t.Fatalf("updated booking metadata=%+v", listedBookings[0])
	}
	if listedBookings[1].CreatedByUsername != "jdoe" || listedBookings[1].LastAction != "" || listedBookings[1].LastActionAt != 0 || listedBookings[1].LastActorUsername != "" {
		t.Fatalf("fresh booking leaked last_action=%+v", listedBookings[1])
	}

	if w := req("POST", "/api/series", `{"room_id":1,"title":"Weekly Sync","organizer":"Speaker B","private":false,"starts":1700010000,"duration_seconds":3600,"frequency":1,"interval":1,"count":1}`, jdoeToken); w.Code != 201 {
		t.Fatalf("create series=%d %s", w.Code, w.Body.String())
	}
	seriesList := req("GET", "/api/series", "", jdoeToken)
	if seriesList.Code != 200 || strings.Count(seriesList.Body.String(), `"created_by_username":"jdoe"`) != 2 || strings.Count(seriesList.Body.String(), `"created_by_display_name":"Jane Doe"`) != 2 || strings.Contains(seriesList.Body.String(), `"last_action"`) {
		t.Fatalf("series list=%d %s", seriesList.Code, seriesList.Body.String())
	}
}

func TestBookingAndSeriesAuditAPI(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,display_name,salt,password_hash) VALUES ('alice','Alice A',X'01',X'02'),('bob','Bob B',X'03',X'04'); INSERT INTO rooms(name) VALUES ('Boardroom'),('Focus Room');`); err != nil {
		t.Fatal(err)
	}
	aliceToken, bobToken := strings.Repeat("a", 43), strings.Repeat("b", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(aliceToken), time.Now().Add(time.Hour).Unix(), tokenHash(bobToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://example.test", netip.Addr{}, time.UTC)
	req := func(method, path, body, token string, headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		for i := 0; i+1 < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := req("GET", "/api/bookings/audit", "", ""); w.Code != 401 {
		t.Fatalf("unauth=%d", w.Code)
	}
	if w := req("POST", "/api/bookings", `{"room_id":1,"title":"Sprint","organizer":"Host","private":false,"starts":1893456000,"ends":1893459600}`, aliceToken); w.Code != 201 {
		t.Fatalf("create booking=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/bookings/1", `{"room_id":2,"title":"Sprint v2","organizer":"Host","private":false,"starts":1893456000,"ends":1893459600,"version":1}`, bobToken); w.Code != 204 {
		t.Fatalf("update booking=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/bookings/1/cancel", "", bobToken, "If-Match", "2"); w.Code != 204 {
		t.Fatalf("cancel booking=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/series", `{"room_id":1,"title":"Standup","organizer":"Lead","private":false,"starts":1893462000,"duration_seconds":1800,"frequency":1,"interval":1,"count":2,"exceptions":[{"original_starts":1893462000,"action":"skip"}]}`, aliceToken); w.Code != 201 {
		t.Fatalf("create series=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/series/1/occurrences/1893548400", `{"room_id":2,"title":"Standup Room 2","organizer":"Lead","private":false,"starts":1893548400,"ends":1893550200,"version":1}`, bobToken); w.Code != 204 {
		t.Fatalf("update occurrence=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/series/1", `{"scope":"all","version":1,"room_id":1,"title":"Standup Renamed","organizer":"Lead 2","private":false,"starts":1893462000,"duration_seconds":2700,"frequency":1,"interval":1,"count":2}`, bobToken); w.Code != 204 {
		t.Fatalf("update series=%d %s", w.Code, w.Body.String())
	}
	if w := req("POST", "/api/series/1/cancel", `{"scope":"all"}`, bobToken, "If-Match", "2"); w.Code != 204 {
		t.Fatalf("cancel series=%d %s", w.Code, w.Body.String())
	}

	for _, bad := range []string{"/api/bookings/audit?booking_id=abc", "/api/bookings/audit?series_id=0", "/api/bookings/audit?booking_id=1&series_id=1"} {
		if w := req("GET", bad, "", aliceToken); w.Code != 400 {
			t.Fatalf("bad query %s=%d", bad, w.Code)
		}
	}
	for _, missing := range []string{"/api/bookings/audit?booking_id=999", "/api/bookings/audit?series_id=999"} {
		if w := req("GET", missing, "", aliceToken); w.Code != 404 {
			t.Fatalf("missing query %s=%d", missing, w.Code)
		}
	}

	type auditChange struct {
		Field string `json:"field"`
		Old   any    `json:"old"`
		New   any    `json:"new"`
	}
	type auditItem struct {
		Kind             string        `json:"kind"`
		BookingID        int64         `json:"booking_id"`
		SeriesID         int64         `json:"series_id"`
		RoomName         string        `json:"room_name"`
		Title            string        `json:"title"`
		Action           string        `json:"action"`
		Changes          []auditChange `json:"changes"`
		ActorUsername    string        `json:"actor_username"`
		ActorDisplayName string        `json:"actor_display_name"`
	}
	decodeAudit := func(path string) []auditItem {
		w := req("GET", path, "", aliceToken)
		if w.Code != 200 {
			t.Fatalf("%s=%d %s", path, w.Code, w.Body.String())
		}
		var out []auditItem
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	bAudit := decodeAudit("/api/bookings/audit?booking_id=1")
	if len(bAudit) != 3 || bAudit[0].Action != "cancel" || bAudit[0].ActorUsername != "bob" || bAudit[0].ActorDisplayName != "Bob B" || bAudit[2].Action != "create" || bAudit[2].ActorUsername != "alice" {
		t.Fatalf("unexpected booking audit: %+v", bAudit)
	}
	if len(bAudit[1].Changes) != 2 || bAudit[1].Changes[0] != (auditChange{Field: "room", Old: "Boardroom", New: "Focus Room"}) || bAudit[1].Changes[1] != (auditChange{Field: "title", Old: "Sprint", New: "Sprint v2"}) {
		t.Fatalf("unexpected booking diff: %+v", bAudit[1].Changes)
	}
	sAudit := decodeAudit("/api/bookings/audit?series_id=1")
	if len(sAudit) < 5 {
		t.Fatalf("expected series + occurrence audit items, got %+v", sAudit)
	}
	var sawSeriesDiff, sawOccDiff bool
	for _, item := range sAudit {
		if item.Kind == "series" && item.Action == "update_all" && len(item.Changes) == 3 {
			sawSeriesDiff = item.Changes[0] == (auditChange{Field: "title", Old: "Standup", New: "Standup Renamed"}) &&
				item.Changes[1] == (auditChange{Field: "organizer", Old: "Lead", New: "Lead 2"}) &&
				item.Changes[2].Field == "duration_seconds"
		}
		if item.Kind == "occurrence" && item.Action == "update" && len(item.Changes) == 2 {
			sawOccDiff = item.Changes[0] == (auditChange{Field: "room", Old: "Boardroom", New: "Focus Room"}) &&
				item.Changes[1] == (auditChange{Field: "title", Old: "Standup", New: "Standup Room 2"})
		}
	}
	if !sawSeriesDiff || !sawOccDiff {
		t.Fatalf("missing expected series/occurrence diffs in %+v", sAudit)
	}
	allAudit := decodeAudit("/api/bookings/audit")
	if len(allAudit) != len(bAudit)+len(sAudit) || allAudit[0].RoomName != "Focus Room" {
		t.Fatalf("unexpected combined audit: %+v", allAudit)
	}

	bList := req("GET", "/api/bookings", "", aliceToken)
	if bList.Code != 200 || !strings.Contains(bList.Body.String(), `"last_action":"cancel"`) || !strings.Contains(bList.Body.String(), `"last_actor_username":"bob"`) {
		t.Fatalf("expected cancel last_action on bookings list: %d %s", bList.Code, bList.Body.String())
	}
	sList := req("GET", "/api/series", "", aliceToken)
	if sList.Code != 200 || !strings.Contains(sList.Body.String(), `"last_action":"cancel_all"`) || !strings.Contains(sList.Body.String(), `"last_action":"cancel"`) || !strings.Contains(sList.Body.String(), `"last_actor_username":"bob"`) {
		t.Fatalf("expected cancel last_action on series list: %d %s", sList.Code, sList.Body.String())
	}
}
