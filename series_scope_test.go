package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"lee_schedule_display/recurrence"
)

func setupSeriesScopeTest(t *testing.T, loc *time.Location) (*sql.DB, http.Handler, string, string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "scope.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO rooms(name) VALUES('Room A'),('Room B'); INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("z", 43)
	if _, err = db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithTimezone(db, "https://schedule.example", netip.Addr{}, loc)
	return db, h, token, "csrf"
}

func doSeriesReq(t *testing.T, h http.Handler, method, path, token, csrf string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Origin", "https://schedule.example")
	req.Header.Set("X-CSRF-Token", csrf)
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func snapshotSeriesScope(t *testing.T, db *sql.DB, id int64) (string, string, string) {
	t.Helper()
	var series string
	if err := db.QueryRow("SELECT room_id || ':' || title || ':' || version || ':' || canceled || ':' || rule FROM booking_series WHERE id=?", id).Scan(&series); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("SELECT original_starts || ':' || starts || ':' || ends || ':' || version || ':' || canceled || ':' || skipped FROM series_occurrences WHERE series_id=? ORDER BY original_starts", id)
	if err != nil {
		t.Fatal(err)
	}
	var occurrences strings.Builder
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		occurrences.WriteString(row)
		occurrences.WriteByte(';')
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	var audit string
	if err := db.QueryRow("SELECT COUNT(*) || ':' || COALESCE(MAX(created_at),0) FROM series_audit WHERE series_id=?", id).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	return series, occurrences.String(), audit
}

func TestCancelFromArchivesOccurrenceHistory(t *testing.T) {
	for _, state := range []string{"active", "canceled", "canceled_without_audit", "skipped"} {
		t.Run(state, func(t *testing.T) {
			db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
			start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
			original := start.Add(24 * time.Hour).Unix()
			created := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
				"room_id": 1, "title": "Series", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3,
			}, nil)
			if created.Code != 201 {
				t.Fatal(created.Body.String())
			}
			if _, err := db.Exec("UPDATE series_occurrences SET room_id=2,title='Exception',organizer='Guest',private=1,starts=?,ends=?,version=2,canceled=?,skipped=? WHERE series_id=1 AND original_starts=?", original+3600, original+5400, state != "active", state == "skipped", original); err != nil {
				t.Fatal(err)
			}
			if state == "active" || state == "canceled" {
				if _, err := db.Exec("INSERT INTO users(username,salt,password_hash) VALUES('prior actor',X'01',X'02')"); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`INSERT INTO occurrence_audit(actor_id,series_id,original_starts,action,detail,created_at) VALUES(2,1,?,'update','[{"field":"title","old":"Before","new":"Exception"}]',123)`, original); err != nil {
					t.Fatal(err)
				}
			}
			response := doSeriesReq(t, h, "POST", "/api/series/1/cancel", token, csrf, map[string]any{"scope": "from", "original_starts": original}, map[string]string{"If-Match": "1"})
			if response.Code != 204 {
				t.Fatalf("cancel: %d %s", response.Code, response.Body.String())
			}
			var tailRows int
			if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=1 AND original_starts>=?", original).Scan(&tailRows); err != nil || tailRows != 0 {
				t.Fatalf("tail retained: %d %v", tailRows, err)
			}
			check := func(path string, privateReader bool) {
				t.Helper()
				r := doSeriesReq(t, h, "GET", path, token, csrf, nil, nil)
				if r.Code != 200 {
					t.Fatalf("audit: %d %s", r.Code, r.Body.String())
				}
				var entries []struct {
					Kind     string             `json:"kind"`
					Original int64              `json:"original_starts"`
					Title    string             `json:"title"`
					Room     string             `json:"room_name"`
					Private  bool               `json:"private"`
					Actor    string             `json:"actor_username"`
					Action   string             `json:"action"`
					Created  int64              `json:"created_at"`
					Changes  []auditFieldChange `json:"changes"`
					Snapshot map[string]any     `json:"snapshot"`
				}
				if err := json.Unmarshal(r.Body.Bytes(), &entries); err != nil {
					t.Fatal(err)
				}
				found := 0
				for _, e := range entries {
					if e.Kind != "occurrence" || e.Original != original {
						continue
					}
					found++
					if !e.Private {
						t.Fatal("archived private state lost")
					}
					if privateReader {
						if e.Title != "Exception" || e.Room != "Room B" || e.Snapshot["organizer"] != "Guest" || e.Snapshot["starts"] != float64(original+3600) || e.Snapshot["ends"] != float64(original+5400) || e.Snapshot["canceled"] != true || e.Snapshot["skipped"] != (state == "skipped") {
							t.Fatalf("snapshot lost: %+v", e)
						}
						if e.Action == "update" && (e.Created != 123 || e.Actor != "prior actor" || len(e.Changes) != 1 || e.Changes[0].Field != "title") {
							t.Fatalf("provenance changed: %+v", e)
						}
						if (state == "skipped" || state == "canceled_without_audit") && e.Action != "archive" {
							t.Fatalf("fabricated cancellation: %+v", e)
						}
					} else if e.Title != "" || e.Actor != "" || e.Snapshot != nil || len(e.Changes) != 0 {
						t.Fatalf("private history leaked: %+v", e)
					}
				}
				if found == 0 {
					t.Fatal("archived occurrence missing")
				}
			}
			check("/api/bookings/audit?series_id=1", true)
			// Explicit extension may recreate the identity, but must not rewrite archived metadata.
			extended := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
				"scope": "all", "version": 2, "room_id": 1, "title": "Recreated", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3,
			}, nil)
			if extended.Code != 204 {
				t.Fatalf("extend: %d %s", extended.Code, extended.Body.String())
			}
			check("/api/bookings/audit", true)
			if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1; DELETE FROM user_roles WHERE user_id=1; INSERT INTO roles(name) VALUES('archive reader'); INSERT INTO role_permissions(role_id,permission) SELECT id,'bookings.read' FROM roles WHERE name='archive reader'; INSERT INTO user_roles(user_id,role_id) SELECT 1,id FROM roles WHERE name='archive reader'"); err != nil {
				t.Fatal(err)
			}
			check("/api/bookings/audit", false)
			check("/api/bookings/audit?series_id=1", false)
		})
	}
}

func TestCancelFromArchiveRepeatedIdentity(t *testing.T) {
	for _, scenario := range []struct {
		name         string
		firstPrivate bool
		skipped      bool
		canceled     bool
	}{
		{"public_to_private", false, false, false},
		{"private_to_public", true, false, false},
		{"recreated_skipped_without_audit", true, true, true},
		{"recreated_canceled_without_audit", false, false, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			firstPrivate := scenario.firstPrivate
			db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
			start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
			original := start.Add(24 * time.Hour).Unix()
			created := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
				"room_id": 1, "title": "Series", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3,
			}, nil)
			if created.Code != http.StatusCreated {
				t.Fatal(created.Body.String())
			}
			if _, err := db.Exec("UPDATE series_occurrences SET title='First cycle',private=? WHERE series_id=1 AND original_starts=?", firstPrivate, original); err != nil {
				t.Fatal(err)
			}
			cancel := func(actorToken, version string) {
				t.Helper()
				r := doSeriesReq(t, h, "POST", "/api/series/1/cancel", actorToken, csrf, map[string]any{"scope": "from", "original_starts": original}, map[string]string{"If-Match": version})
				if r.Code != http.StatusNoContent {
					t.Fatalf("cancel: %d %s", r.Code, r.Body.String())
				}
				var count int
				if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=1 AND original_starts>=?", original).Scan(&count); err != nil || count != 0 {
					t.Fatalf("tail retained: %d %v", count, err)
				}
			}
			readAudit := func(path string) map[int64]bookingAuditEntry {
				t.Helper()
				r := doSeriesReq(t, h, "GET", path, token, csrf, nil, nil)
				if r.Code != http.StatusOK {
					t.Fatalf("audit: %d %s", r.Code, r.Body.String())
				}
				var entries []bookingAuditEntry
				if err := json.Unmarshal(r.Body.Bytes(), &entries); err != nil {
					t.Fatal(err)
				}
				result := map[int64]bookingAuditEntry{}
				for _, e := range entries {
					if e.Kind == "occurrence" && e.OriginalStarts == original {
						result[e.ID] = e
					}
				}
				return result
			}
			cancel(token, "1")
			before := readAudit("/api/bookings/audit?series_id=1")
			if len(before) != 1 {
				t.Fatalf("first cycle audits: %+v", before)
			}
			for _, e := range before {
				if e.Snapshot == nil || e.Snapshot.Title != "First cycle" || e.Private != firstPrivate || e.ActorUsername != "admin" {
					t.Fatalf("first snapshot incorrect: %+v", e)
				}
			}
			extended := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
				"scope": "all", "version": 2, "room_id": 1, "title": "Recreated", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3,
			}, nil)
			if extended.Code != http.StatusNoContent {
				t.Fatalf("extend: %d %s", extended.Code, extended.Body.String())
			}
			if _, err := db.Exec("UPDATE series_occurrences SET room_id=2,title='Second cycle',organizer='Second organizer',private=?,starts=?,ends=?,canceled=?,skipped=? WHERE series_id=1 AND original_starts=?", !firstPrivate, original+3600, original+5400, scenario.canceled, scenario.skipped, original); err != nil {
				t.Fatal(err)
			}
			secondToken := strings.Repeat("y", 43)
			if _, err := db.Exec("INSERT INTO users(username,salt,password_hash,is_admin) VALUES('second actor',X'01',X'02',1); INSERT INTO sessions(token_hash,user_id,csrf,expires) SELECT ?,id,'csrf',? FROM users WHERE username='second actor'", tokenHash(secondToken), time.Now().Add(time.Hour).Unix()); err != nil {
				t.Fatal(err)
			}
			cancel(secondToken, "3")
			for _, path := range []string{"/api/bookings/audit", "/api/bookings/audit?series_id=1"} {
				after := readAudit(path)
				if len(after) != len(before)+1 {
					t.Fatalf("second cycle audit missing: %+v", after)
				}
				for id, e := range after {
					if old, exists := before[id]; exists {
						if !reflect.DeepEqual(old, e) {
							t.Fatalf("old audit rewritten: before=%+v after=%+v", old, e)
						}
						continue
					}
					want := occurrenceAuditSnapshot{RoomName: "Room B", Title: "Second cycle", Organizer: "Second organizer", Private: !firstPrivate, Starts: original + 3600, Ends: original + 5400, Canceled: true, Skipped: scenario.skipped}
					action := "cancel"
					if scenario.canceled {
						action = "archive"
					}
					if e.Snapshot == nil || *e.Snapshot != want || e.Action != action || e.ActorUsername != "second actor" || e.Private != want.Private || len(e.Changes) != 0 {
						t.Fatalf("second snapshot incorrect: %+v", e)
					}
				}
			}
			if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1; DELETE FROM user_roles WHERE user_id=1; INSERT INTO roles(name) VALUES('archive reader'); INSERT INTO role_permissions(role_id,permission) SELECT id,'bookings.read' FROM roles WHERE name='archive reader'; INSERT INTO user_roles(user_id,role_id) SELECT 1,id FROM roles WHERE name='archive reader'"); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{"/api/bookings/audit", "/api/bookings/audit?series_id=1"} {
				entries := readAudit(path)
				if len(entries) != 2 {
					t.Fatalf("redacted audit missing: %+v", entries)
				}
				for _, e := range entries {
					if e.Private {
						if e.Title != "" || e.ActorUsername != "" || e.ActorDisplayName != "" || e.Snapshot != nil || len(e.Changes) != 0 {
							t.Fatalf("private cycle leaked: %+v", e)
						}
					} else if e.Snapshot == nil || e.Title != e.Snapshot.Title || e.ActorUsername == "" {
						t.Fatalf("public cycle hidden: %+v", e)
					}
				}
			}
		})
	}
}

func TestCancelFromArchivePublicOverrideAndPastPrivateState(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	original := start.Add(24 * time.Hour).Unix()
	created := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{"room_id": 1, "title": "Private series", "organizer": "admin", "private": true, "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3}, nil)
	if created.Code != 201 {
		t.Fatal(created.Body.String())
	}
	if _, err := db.Exec("UPDATE series_occurrences SET title='Public exception',private=0 WHERE series_id=1 AND original_starts=?", original); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO occurrence_audit(actor_id,series_id,original_starts,action,detail,created_at) VALUES(1,1,?,'update','[{"field":"private","old":true,"new":false},{"field":"title","old":"Secret before","new":"Public exception"}]',123)`, original); err != nil {
		t.Fatal(err)
	}
	r := doSeriesReq(t, h, "POST", "/api/series/1/cancel", token, csrf, map[string]any{"scope": "from", "original_starts": original}, map[string]string{"If-Match": "1"})
	if r.Code != 204 {
		t.Fatal(r.Body.String())
	}
	if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1; DELETE FROM user_roles WHERE user_id=1; INSERT INTO roles(name) VALUES('archive reader'); INSERT INTO role_permissions(role_id,permission) SELECT id,'bookings.read' FROM roles WHERE name='archive reader'; INSERT INTO user_roles(user_id,role_id) SELECT 1,id FROM roles WHERE name='archive reader'"); err != nil {
		t.Fatal(err)
	}
	r = doSeriesReq(t, h, "GET", "/api/bookings/audit", token, csrf, nil, nil)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	var entries []bookingAuditEntry
	if err := json.Unmarshal(r.Body.Bytes(), &entries); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if e.Kind != "occurrence" || e.OriginalStarts != original {
			continue
		}
		found = true
		if e.Private || e.Title != "Public exception" {
			t.Fatalf("public override lost: %+v", e)
		}
		if e.Action == "update" && (e.Snapshot != nil || len(e.Changes) != 0) {
			t.Fatal("historical private state exposed")
		}
		if e.Action == "cancel" && (e.Snapshot == nil || e.Snapshot.Title != "Public exception") {
			t.Fatal("public archive not visible")
		}
	}
	if !found {
		t.Fatal("public occurrence audit missing")
	}
}

func TestCancelFromArchiveInvalidDetailRollsBack(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	created := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{"room_id": 1, "title": "Series", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3}, nil)
	if created.Code != 201 {
		t.Fatal(created.Body.String())
	}
	original := start.Add(24 * time.Hour).Unix()
	if _, err := db.Exec("INSERT INTO occurrence_audit(actor_id,series_id,original_starts,action,detail,created_at) VALUES(1,1,?,'update','broken',123)", original); err != nil {
		t.Fatal(err)
	}
	beforeS, beforeO, beforeA := snapshotSeriesScope(t, db, 1)
	r := doSeriesReq(t, h, "POST", "/api/series/1/cancel", token, csrf, map[string]any{"scope": "from", "original_starts": original}, map[string]string{"If-Match": "1"})
	if r.Code != 500 {
		t.Fatalf("malformed audit accepted: %d %s", r.Code, r.Body.String())
	}
	s, o, a := snapshotSeriesScope(t, db, 1)
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM occurrence_audit").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if s != beforeS || o != beforeO || a != beforeA || count != 1 {
		t.Fatal("archive failure left partial writes")
	}
}

func TestSeriesScopeCannotCreateEndedOccurrence(t *testing.T) {
	for _, scope := range []string{"all", "from"} {
		t.Run(scope, func(t *testing.T) {
			db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
			now := time.Now().UTC().Truncate(time.Second)
			start := now.Add(48 * time.Hour)
			created := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
				"room_id": 1, "title": "Future", "organizer": "admin", "starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3,
			}, nil)
			if created.Code != http.StatusCreated {
				t.Fatalf("create: %d %s", created.Code, created.Body.String())
			}
			beforeSeries, beforeOccurrences, beforeAudit := snapshotSeriesScope(t, db, 1)
			response := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
				"scope": scope, "original_starts": start.Add(24 * time.Hour).Unix(), "version": 1,
				"room_id": 1, "title": "Moved", "organizer": "admin", "starts": now.Add(-2 * time.Hour).Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
			}, nil)
			if response.Code != http.StatusConflict || strings.TrimSpace(response.Body.String()) != "booking_end_in_past" {
				t.Fatalf("past replacement: %d %s", response.Code, response.Body.String())
			}
			series, occurrences, audit := snapshotSeriesScope(t, db, 1)
			if series != beforeSeries || occurrences != beforeOccurrences || audit != beforeAudit {
				t.Fatal("rejected update changed series")
			}
		})
	}
}

func TestSeriesScopeActualEndPolicy(t *testing.T) {
	for _, operation := range []string{"update", "cancel"} {
		for _, scope := range []string{"all", "from"} {
			for _, scenario := range []string{"ended", "unmaterialized", "moved_to_past", "moved_to_future", "ongoing", "canceled", "skipped"} {
				t.Run(operation+"/"+scope+"/"+scenario, func(t *testing.T) {
					db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
					now := time.Now().UTC().Truncate(time.Second)
					start := now.Add(24 * time.Hour)
					if scenario != "moved_to_past" {
						start = now.Add(-24 * time.Hour)
					}
					rule := recurrence.Rule{Start: start, Location: time.UTC, Frequency: recurrence.Daily, Interval: 2, Count: 3, Duration: 30 * time.Minute}
					if scope == "from" {
						rule.Start = start.Add(-48 * time.Hour)
						rule.Count++
					}
					raw, err := json.Marshal(storedSeriesRule{Rule: rule, Location: "UTC"})
					if err != nil {
						t.Fatal(err)
					}
					if _, err := db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'Series','admin',0,?,1,?)", string(raw), start.AddDate(1, 0, 0).Unix()); err != nil {
						t.Fatal(err)
					}
					for i := 0; i < 3; i++ {
						original := start.Add(time.Duration(i) * 48 * time.Hour).Unix()
						if _, err := db.Exec("INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(1,?,?,?)", original, original, original+1800); err != nil {
							t.Fatal(err)
						}
					}
					switch scenario {
					case "unmaterialized":
						_, err = db.Exec("DELETE FROM series_occurrences WHERE original_starts=?", start.Unix())
					case "moved_to_past":
						_, err = db.Exec("UPDATE series_occurrences SET starts=?,ends=?,version=2 WHERE original_starts=?", now.Add(-2*time.Hour).Unix(), now.Add(-time.Hour).Unix(), start.Unix())
					case "moved_to_future":
						_, err = db.Exec("UPDATE series_occurrences SET starts=?,ends=?,version=2 WHERE original_starts=?", now.Add(2*time.Hour).Unix(), now.Add(3*time.Hour).Unix(), start.Unix())
					case "ongoing":
						_, err = db.Exec("UPDATE series_occurrences SET starts=?,ends=?,version=2 WHERE original_starts=?", now.Add(-time.Hour).Unix(), now.Add(time.Hour).Unix(), start.Unix())
					case "canceled", "skipped":
						_, err = db.Exec("UPDATE series_occurrences SET canceled=1,skipped=?,version=2 WHERE original_starts=?", scenario == "skipped", start.Unix())
					}
					if err != nil {
						t.Fatal(err)
					}
					beforeSeries, beforeOccurrences, beforeAudit := snapshotSeriesScope(t, db, 1)
					var beforeOccurrenceAudit int
					if err := db.QueryRow("SELECT COUNT(*) FROM occurrence_audit").Scan(&beforeOccurrenceAudit); err != nil {
						t.Fatal(err)
					}
					body := map[string]any{"scope": scope, "original_starts": start.Unix()}
					path := "/api/series/1/cancel"
					if operation == "update" {
						path = "/api/series/1"
						body["version"], body["room_id"], body["title"], body["organizer"] = 1, 1, "Changed", "admin"
						body["starts"], body["duration_seconds"], body["frequency"], body["interval"], body["count"] = start.Unix(), 1800, 1, 2, 3
					}
					response := doSeriesReq(t, h, "POST", path, token, csrf, body, map[string]string{"If-Match": "1"})
					rejected := scenario == "ended" || scenario == "unmaterialized" || scenario == "moved_to_past"
					if rejected {
						if response.Code != http.StatusConflict || strings.TrimSpace(response.Body.String()) != "booking_ended" {
							t.Fatalf("ended scope: %d %s", response.Code, response.Body.String())
						}
						series, occurrences, audit := snapshotSeriesScope(t, db, 1)
						var occurrenceAudit, seriesCount int
						if err := db.QueryRow("SELECT COUNT(*) FROM occurrence_audit").Scan(&occurrenceAudit); err != nil {
							t.Fatal(err)
						}
						if err := db.QueryRow("SELECT COUNT(*) FROM booking_series").Scan(&seriesCount); err != nil {
							t.Fatal(err)
						}
						if series != beforeSeries || occurrences != beforeOccurrences || audit != beforeAudit || occurrenceAudit != beforeOccurrenceAudit || seriesCount != 1 {
							t.Fatal("rejected scope changed series, occurrences or audit")
						}
					} else if response.Code != http.StatusNoContent {
						t.Fatalf("allowed scope: %d %s", response.Code, response.Body.String())
					}
				})
			}
		}
	}
}

func TestSeriesFromPreservesUnmaterializedHistory(t *testing.T) {
	for _, operation := range []string{"update", "cancel"} {
		t.Run(operation, func(t *testing.T) {
			db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
			now := time.Now().UTC().Truncate(time.Second)
			start, split := now.Add(-48*time.Hour), now.Add(24*time.Hour)
			rule := recurrence.Rule{Start: start, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Count: 5, Duration: 30 * time.Minute}
			raw, err := json.Marshal(storedSeriesRule{Rule: rule, Location: "UTC"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'History','admin',0,?,1,?)", string(raw), split.Add(48*time.Hour).Unix()); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(1,?,?,?)", split.Unix(), split.Unix(), split.Add(30*time.Minute).Unix()); err != nil {
				t.Fatal(err)
			}
			body := map[string]any{"scope": "from", "original_starts": split.Unix()}
			path := "/api/series/1/cancel"
			if operation == "update" {
				path = "/api/series/1"
				body["version"], body["room_id"], body["title"], body["organizer"] = 1, 1, "Tail", "admin"
				body["starts"], body["duration_seconds"], body["frequency"], body["interval"], body["count"] = split.Unix(), 1800, 1, 1, 2
			}
			response := doSeriesReq(t, h, "POST", path, token, csrf, body, map[string]string{"If-Match": "1"})
			if response.Code != http.StatusNoContent {
				t.Fatalf("future tail: %d %s", response.Code, response.Body.String())
			}
			var canceled bool
			var stored storedSeriesRule
			var encoded string
			if err := db.QueryRow("SELECT canceled,rule FROM booking_series WHERE id=1").Scan(&canceled, &encoded); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
				t.Fatal(err)
			}
			if canceled || !stored.Rule.Start.Equal(start) || stored.Rule.Count != 3 {
				t.Fatalf("future-only scope changed history: canceled=%v rule=%s", canceled, encoded)
			}
			stored.Rule.Location = time.UTC
			history, err := recurrence.Expand(stored.Rule, start, split)
			if err != nil || len(history) != 3 || !history[0].Start.Equal(start) {
				t.Fatalf("historical occurrences no longer expand: %v %v", history, err)
			}
		})
	}
}

func TestRejectEndedOccurrencesHistoryAndBoundary(t *testing.T) {
	for _, scenario := range []string{"long_unmaterialized", "ends_equal_now", "ends_after_now"} {
		t.Run(scenario, func(t *testing.T) {
			db, _, _, _ := setupSeriesScopeTest(t, time.UTC)
			now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
			start := now.Add(-30 * time.Minute)
			if scenario == "long_unmaterialized" {
				start = time.Date(1900, 1, 1, 12, 0, 0, 0, time.UTC)
			}
			rule := recurrence.Rule{Start: start, Location: time.UTC, Frequency: recurrence.Daily, Interval: 1, Duration: 30 * time.Minute}
			if scenario == "ends_after_now" {
				rule.Duration += time.Second
			}
			if scenario == "long_unmaterialized" {
				if _, err := recurrence.Expand(rule, start, now.Add(time.Second)); !errors.Is(err, recurrence.ErrLimit) {
					t.Fatalf("fixture must exceed single expansion limit: %v", err)
				}
			}
			raw, err := json.Marshal(storedSeriesRule{Rule: rule, Location: "UTC"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'Boundary','admin',0,?,1,?)", string(raw), now.Unix()); err != nil {
				t.Fatal(err)
			}
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			err = rejectEndedOccurrences(tx, 1, "all", nil, now.Unix())
			if scenario == "ends_after_now" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, errBookingEnded) {
				t.Fatalf("expected booking_ended, got %v", err)
			}
		})
	}
}

func TestCurrentSeriesSchema(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	var version, gooseVersion int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 0 {
		t.Fatalf("user_version=%d err=%v", version, err)
	}
	if err = db.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVersion); err != nil || gooseVersion != 7 {
		t.Fatalf("gooseVersion=%d err=%v", gooseVersion, err)
	}
	for _, stmt := range []string{
		"DROP TABLE series_audit",
		"ALTER TABLE booking_series DROP COLUMN version",
		"ALTER TABLE booking_series DROP COLUMN canceled",
	} {
		t.Run(stmt, func(t *testing.T) {
			d2, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer d2.Close()
			d2.SetMaxOpenConns(1)
			if err = migrate(&WriteDB{d2}); err != nil {
				t.Fatal(err)
			}
			if _, err = d2.Exec(stmt); err != nil {
				t.Fatal(err)
			}
			if err = migrate(&WriteDB{d2}); err == nil {
				t.Fatal("expected fail-closed migration error")
			}
		})
	}
}

func TestCanceledSeriesExcludedEverywhere(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	pubID := strings.Repeat("a", 32)
	insertTestDisplay(t, db, 1, pubID)
	start := time.Now().UTC().Truncate(time.Second).Add(2 * time.Hour)
	// Unbounded series on Room 1
	rec := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "Standup", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}, nil)
	if rec.Code != 201 {
		t.Fatalf("create unbounded: %d %s", rec.Code, rec.Body.String())
	}
	// Another series overlapping on Room 1 outside 12m window won't stop unbounded? Let's create a second series overlapping first day by direct DB or single? Series 2 at year+2 or overlap with booking. Let's create conflicting series after inserting occurrences, then run scanConflicts.
	if _, err := db.Exec(`INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(1,'Other','admin',0,'{"rule":{"Count":1,"Until":"0001-01-01T00:00:00Z"}}',1,1); INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(2,?,?,?)`, start.Unix(), start.Unix(), start.Unix()+1800); err != nil {
		t.Fatal(err)
	}
	if err := runConflictScan(&WriteDB{db}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	var activeAlerts int
	if err := db.QueryRow("SELECT COUNT(*) FROM conflict_alerts WHERE active=1").Scan(&activeAlerts); err != nil || activeAlerts != 1 {
		t.Fatalf("expected 1 active alert, got %d %v", activeAlerts, err)
	}
	// Cancel series 1 via HTTP
	cancelRec := doSeriesReq(t, h, "POST", "/api/series/1/cancel", token, csrf, map[string]any{"scope": "all"}, map[string]string{"If-Match": "1"})
	if cancelRec.Code != 204 {
		t.Fatalf("cancel all: %d %s", cancelRec.Code, cancelRec.Body.String())
	}
	// Canceling again returns 409
	if again := doSeriesReq(t, h, "POST", "/api/series/1/cancel", token, csrf, map[string]any{"scope": "all"}, map[string]string{"If-Match": "2"}); again.Code != 409 {
		t.Fatalf("expected 409 on re-cancel, got %d", again.Code)
	}
	// Mutating occurrence of canceled series returns 409
	occRec := doSeriesReq(t, h, "POST", "/api/series/1/occurrences/"+jsonNum(start.Unix())+"/cancel", token, csrf, nil, map[string]string{"If-Match": "2"})
	if occRec.Code != 409 {
		t.Fatalf("expected 409 mutating canceled series occurrence, got %d", occRec.Code)
	}
	// Single booking at start should no longer conflict with canceled series 1 (cancel series 2 too first)
	if _, err := db.Exec("UPDATE booking_series SET canceled=1 WHERE id=2; UPDATE series_occurrences SET canceled=1 WHERE series_id=2"); err != nil {
		t.Fatal(err)
	}
	single := doSeriesReq(t, h, "POST", "/api/bookings", token, csrf, map[string]any{
		"room_id": 1, "title": "Single", "organizer": "admin", "private": false, "starts": start.Unix(), "ends": start.Unix() + 1800,
	}, nil)
	if single.Code != 201 {
		t.Fatalf("single after series cancel: %d %s", single.Code, single.Body.String())
	}
	// Remove single booking, check kiosk and public display have empty bookings and nil valid_until
	if _, err := db.Exec("DELETE FROM bookings"); err != nil {
		t.Fatal(err)
	}

	dispRec := httptest.NewRecorder()
	h.ServeHTTP(dispRec, httptest.NewRequest("GET", "/api/display/"+pubID, nil))
	if dispRec.Code != 200 {
		t.Fatalf("display: %d", dispRec.Code)
	}
	var dispPayload struct {
		Rooms map[string]publicRoom `json:"rooms"`
	}
	if err := json.Unmarshal(dispRec.Body.Bytes(), &dispPayload); err != nil || len(dispPayload.Rooms["1"].Entries) != 0 || dispPayload.Rooms["1"].ValidUntil != nil {
		t.Fatalf("unexpected display payload after cancel: %s (%v)", dispRec.Body.String(), err)
	}
	// Re-run conflict scan: alerts deactivated and no materialization coverage remains
	if err := runConflictScan(&WriteDB{db}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM conflict_alerts WHERE active=1").Scan(&activeAlerts); err != nil || activeAlerts != 0 {
		t.Fatalf("expected 0 active alerts, got %d", activeAlerts)
	}
	var covCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM materialization_coverage").Scan(&covCount); err != nil || covCount != 0 {
		t.Fatalf("expected 0 coverage rows, got %d", covCount)
	}
}

func jsonNum(v int64) string { return string(bytes.TrimSpace(mustMarshal(v))) }
func mustMarshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func TestSeriesUpdateAllPreservesAndRejectsExceptions(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	db, h, token, csrf := setupSeriesScopeTest(t, loc)
	start := time.Date(2028, 1, 10, 9, 0, 0, 0, loc)
	rec := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "Weekly", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 3600, "frequency": 1, "interval": 1, "count": 4,
	}, nil)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	// Make day 2 an exception (title override + time shift by +2h) and day 3 canceled
	day2 := start.AddDate(0, 0, 1)
	day3 := start.AddDate(0, 0, 2)
	if r := doSeriesReq(t, h, "POST", "/api/series/1/occurrences/"+jsonNum(day2.Unix()), token, csrf, map[string]any{
		"room_id": 1, "title": "Special Day 2", "organizer": "lead", "private": true,
		"starts": day2.Add(2 * time.Hour).Unix(), "ends": day2.Add(3 * time.Hour).Unix(), "version": 1,
	}, nil); r.Code != 204 {
		t.Fatalf("exc day2: %d %s", r.Code, r.Body.String())
	}
	if r := doSeriesReq(t, h, "POST", "/api/series/1/occurrences/"+jsonNum(day3.Unix())+"/cancel", token, csrf, nil, map[string]string{"If-Match": "1"}); r.Code != 204 {
		t.Fatalf("cancel day3: %d %s", r.Code, r.Body.String())
	}
	// Reject update all if count=2 would drop day3 canceled exception's original_starts
	dropExc := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "all", "version": 1, "room_id": 1, "title": "Shortened", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
	}, nil)
	if dropExc.Code != 409 {
		t.Fatalf("expected 409 dropping exception, got %d %s", dropExc.Code, dropExc.Body.String())
	}
	// Reject update all if start time-of-day shifts so original_starts of day2 disappears
	shiftHour := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "all", "version": 1, "room_id": 1, "title": "Shifted", "organizer": "admin", "private": false,
		"starts": start.Add(time.Hour).Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 4,
	}, nil)
	if shiftHour.Code != 409 {
		t.Fatalf("expected 409 shifting original_starts, got %d %s", shiftHour.Code, shiftHour.Body.String())
	}
	// Reject DST gap (2028-03-12 02:30 America/New_York)
	dst := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "all", "version": 1, "room_id": 1, "title": "DST", "organizer": "admin", "private": false,
		"starts": time.Date(2028, 3, 10, 2, 30, 0, 0, loc).Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 4,
	}, nil)
	if dst.Code != 400 && dst.Code != 409 {
		t.Fatalf("expected rejection on DST/exception, got %d %s", dst.Code, dst.Body.String())
	}
	// Single booking blocking day 4 at new duration (2h -> overlaps single booking placed at +1.5h)
	day4 := start.AddDate(0, 0, 3)
	if _, err = db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'blocker','admin',0,?,?)", day4.Add(90*time.Minute).Unix(), day4.Add(150*time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	conflictAll := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "all", "version": 1, "room_id": 1, "title": "Updated All", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 7200, "frequency": 1, "interval": 1, "count": 4,
	}, nil)
	if conflictAll.Code != 409 {
		t.Fatalf("expected 409 conflict on day 4, got %d %s", conflictAll.Code, conflictAll.Body.String())
	}
	// Verify zero partial write
	var title string
	var ver int64
	if err = db.QueryRow("SELECT title,version FROM booking_series WHERE id=1").Scan(&title, &ver); err != nil || title != "Weekly" || ver != 1 {
		t.Fatalf("partial write happened: title=%q ver=%d err=%v", title, ver, err)
	}
	if _, err = db.Exec("DELETE FROM bookings"); err != nil {
		t.Fatal(err)
	}
	// Valid update all: keep same start time-of-day and count>=4, move series to Room B with new title & 45m duration
	okAll := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "all", "version": 1, "room_id": 2, "title": "Updated All", "organizer": "admin2", "private": true,
		"starts": start.Unix(), "duration_seconds": 2700, "frequency": 1, "interval": 1, "count": 4,
	}, nil)
	if okAll.Code != 204 {
		t.Fatalf("valid update all failed: %d %s", okAll.Code, okAll.Body.String())
	}
	// Verify exceptions preserved verbatim and non-exceptions updated
	var excTitle string
	var excRoom sql.NullInt64
	var excStarts, excEnds, excVer int64
	var excCanceled bool
	if err = db.QueryRow("SELECT room_id,title,starts,ends,version,canceled FROM series_occurrences WHERE series_id=1 AND original_starts=?", day2.Unix()).Scan(&excRoom, &excTitle, &excStarts, &excEnds, &excVer, &excCanceled); err != nil || !excRoom.Valid || excRoom.Int64 != 1 || excTitle != "Special Day 2" || excStarts != day2.Add(2*time.Hour).Unix() || excEnds != day2.Add(3*time.Hour).Unix() || excVer != 2 || excCanceled {
		t.Fatalf("day2 exception altered: room=%v title=%q starts=%d ver=%d err=%v", excRoom, excTitle, excStarts, excVer, err)
	}
	if err = db.QueryRow("SELECT canceled,version FROM series_occurrences WHERE series_id=1 AND original_starts=?", day3.Unix()).Scan(&excCanceled, &excVer); err != nil || !excCanceled || excVer != 2 {
		t.Fatalf("day3 canceled altered: canceled=%v ver=%d err=%v", excCanceled, excVer, err)
	}
	var d4Ends int64
	if err = db.QueryRow("SELECT ends FROM series_occurrences WHERE series_id=1 AND original_starts=?", day4.Unix()).Scan(&d4Ends); err != nil || d4Ends != day4.Unix()+2700 {
		t.Fatalf("day4 not updated: ends=%d err=%v", d4Ends, err)
	}
}

func TestSeriesSplitFromOccurrence(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(48 * time.Hour)
	// Create 5 daily occurrences
	if r := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "Series", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 3600, "frequency": 1, "interval": 1, "count": 5,
	}, nil); r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body.String())
	}
	day2 := start.AddDate(0, 0, 1)
	day3 := start.AddDate(0, 0, 2)
	day4 := start.AddDate(0, 0, 3)
	day5 := start.AddDate(0, 0, 4)
	// Exception before split (day2) and after split (day4)
	if r := doSeriesReq(t, h, "POST", "/api/series/1/occurrences/"+jsonNum(day2.Unix()), token, csrf, map[string]any{
		"room_id": 1, "title": "Before Exc", "organizer": "admin", "private": false,
		"starts": day2.Unix(), "ends": day2.Unix() + 3600, "version": 1,
	}, nil); r.Code != 204 {
		t.Fatalf("day2 exc: %d", r.Code)
	}
	if r := doSeriesReq(t, h, "POST", "/api/series/1/occurrences/"+jsonNum(day4.Unix()), token, csrf, map[string]any{
		"room_id": 2, "title": "After Exc", "organizer": "admin", "private": true,
		"starts": day4.Add(3 * time.Hour).Unix(), "ends": day4.Add(4 * time.Hour).Unix(), "version": 1,
	}, nil); r.Code != 204 {
		t.Fatalf("day4 exc: %d", r.Code)
	}
	// Reject split from day3 if new rule drops day4 exception's original_starts
	badSplit := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "from", "original_starts": day3.Unix(), "version": 1,
		"room_id": 1, "title": "Bad Split", "organizer": "admin", "private": false,
		"starts": day3.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 1,
	}, nil)
	if badSplit.Code != 409 {
		t.Fatalf("expected 409 losing after exception, got %d %s", badSplit.Code, badSplit.Body.String())
	}
	// Reject split if new series overlaps kept part of old series (e.g., new starts at day2!)
	overlapOld := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "from", "original_starts": day3.Unix(), "version": 1,
		"room_id": 1, "title": "Overlap", "organizer": "admin", "private": false,
		"starts": day2.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 4,
	}, nil)
	if overlapOld.Code != 409 {
		t.Fatalf("expected 409 overlapping old kept prefix, got %d %s", overlapOld.Code, overlapOld.Body.String())
	}
	// Valid split from day3 with count=3 (day3, day4, day5)
	okSplit := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "from", "original_starts": day3.Unix(), "version": 1,
		"room_id": 1, "title": "New Tail", "organizer": "lead", "private": true,
		"starts": day3.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 3,
	}, nil)
	if okSplit.Code != 204 {
		t.Fatalf("valid split failed: %d %s", okSplit.Code, okSplit.Body.String())
	}
	// Verify series 1 has 2 occurrences (start, day2) with Before Exc intact, and Count=2 in rule
	var oldOccs, newOccs int
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=1").Scan(&oldOccs); err != nil || oldOccs != 2 {
		t.Fatalf("old occs=%d err=%v", oldOccs, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=2").Scan(&newOccs); err != nil || newOccs != 3 {
		t.Fatalf("new occs=%d err=%v", newOccs, err)
	}
	var oldRuleRaw string
	if err := db.QueryRow("SELECT rule FROM booking_series WHERE id=1").Scan(&oldRuleRaw); err != nil || !strings.Contains(oldRuleRaw, `"Count":2`) {
		t.Fatalf("old rule not updated to Count:2: %s %v", oldRuleRaw, err)
	}
	// Verify day4 exception and its occurrence_audit moved to series 2
	var movedTitle string
	var movedAuditSeries int64
	if err := db.QueryRow("SELECT title FROM series_occurrences WHERE series_id=2 AND original_starts=?", day4.Unix()).Scan(&movedTitle); err != nil || movedTitle != "After Exc" {
		t.Fatalf("after exc missing on series 2: %q %v", movedTitle, err)
	}
	if err := db.QueryRow("SELECT series_id FROM occurrence_audit WHERE original_starts=?", day4.Unix()).Scan(&movedAuditSeries); err != nil || movedAuditSeries != 2 {
		t.Fatalf("audit not moved to series 2: %d %v", movedAuditSeries, err)
	}
	// Cancel from last occurrence (day5) on series 2
	cancelLast := doSeriesReq(t, h, "POST", "/api/series/2/cancel", token, csrf, map[string]any{"scope": "from", "original_starts": day5.Unix()}, map[string]string{"If-Match": "1"})
	if cancelLast.Code != 204 {
		t.Fatalf("cancel last: %d %s", cancelLast.Code, cancelLast.Body.String())
	}
	var day5Rows, day5Audit int
	var day3Canceled bool
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=2 AND original_starts>=?", day5.Unix()).Scan(&day5Rows); err != nil || day5Rows != 0 {
		t.Fatalf("day5 tail not removed: %d %v", day5Rows, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM occurrence_audit WHERE series_id=2 AND original_starts=? AND action='cancel'", day5.Unix()).Scan(&day5Audit); err != nil || day5Audit != 1 {
		t.Fatalf("day5 cancel audit missing: %d %v", day5Audit, err)
	}
	if err := db.QueryRow("SELECT canceled FROM series_occurrences WHERE series_id=2 AND original_starts=?", day3.Unix()).Scan(&day3Canceled); err != nil || day3Canceled {
		t.Fatalf("day3 wrongly canceled: %v %v", day3Canceled, err)
	}
	// Split from first occurrence (start) on series 1 updates series 1 in place without creating series 3
	firstSplit := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "from", "original_starts": start.Unix(), "version": 2,
		"room_id": 1, "title": "First In Place", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 2,
	}, nil)
	if firstSplit.Code != 204 {
		t.Fatalf("first split: %d %s", firstSplit.Code, firstSplit.Body.String())
	}
	var seriesCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM booking_series").Scan(&seriesCount); err != nil || seriesCount != 2 {
		t.Fatalf("expected 2 series (in-place update on first occurrence), got %d", seriesCount)
	}
}

func TestSeriesSplitUnboundedAndRollbackOnConflict(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	// Create unbounded daily series
	if r := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "Inf", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}, nil); r.Code != 201 {
		t.Fatalf("create inf: %d %s", r.Code, r.Body.String())
	}
	day3 := start.AddDate(0, 0, 2)
	// Place single booking on day 10 to trigger conflict when splitting from day3 into a new unbounded series
	day10 := start.AddDate(0, 0, 9)
	if _, err := db.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'block','admin',0,?,?)", day10.Unix(), day10.Unix()+1800); err != nil {
		t.Fatal(err)
	}
	conflictSplit := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "from", "original_starts": day3.Unix(), "version": 1,
		"room_id": 1, "title": "Inf Tail", "organizer": "admin", "private": false,
		"starts": day3.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}, nil)
	if conflictSplit.Code != 409 {
		t.Fatalf("expected 409 conflict on day10, got %d %s", conflictSplit.Code, conflictSplit.Body.String())
	}
	var seriesCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM booking_series").Scan(&seriesCount); err != nil || seriesCount != 1 {
		t.Fatalf("split left partial series: %d", seriesCount)
	}
	// Remove blocker and split into a bounded tail (count=5) -> old series must lose unbounded coverage and become Until before day3
	if _, err := db.Exec("DELETE FROM bookings"); err != nil {
		t.Fatal(err)
	}
	okSplit := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "from", "original_starts": day3.Unix(), "version": 1,
		"room_id": 1, "title": "Finite Tail", "organizer": "admin", "private": false,
		"starts": day3.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 5,
	}, nil)
	if okSplit.Code != 204 {
		t.Fatalf("split inf->finite failed: %d %s", okSplit.Code, okSplit.Body.String())
	}
	var cov int
	if err := db.QueryRow("SELECT COUNT(*) FROM materialization_coverage WHERE series_id=1").Scan(&cov); err != nil || cov != 0 {
		t.Fatalf("expected coverage cleared for truncated old series, got %d", cov)
	}
	// Materialize another year forward: old series 1 must NOT generate occurrences on or after day3!
	if err := materializeUnbounded(&WriteDB{db}, start, start.AddDate(1, 0, 10)); err != nil {
		t.Fatal(err)
	}
	var oldAfter int
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=1 AND original_starts>=?", day3.Unix()).Scan(&oldAfter); err != nil || oldAfter != 0 {
		t.Fatalf("truncated old series regenerated occurrences after split: %d", oldAfter)
	}
}

func TestCancelFromThenEditSeriesAndUntilTruncation(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	// Create Count=5 series
	if r := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "CountSeries", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 5,
	}, nil); r.Code != 201 {
		t.Fatalf("create count series: %d %s", r.Code, r.Body.String())
	}
	day4 := start.AddDate(0, 0, 3)
	if r := doSeriesReq(t, h, "POST", "/api/series/1/cancel", token, csrf, map[string]any{"scope": "from", "original_starts": day4.Unix()}, map[string]string{"If-Match": "1"}); r.Code != 204 {
		t.Fatalf("cancel from day4: %d %s", r.Code, r.Body.String())
	}
	// Audit preserved, tail rows removed from series_occurrences
	var tailRows, cancelAudits int
	if err := db.QueryRow("SELECT COUNT(*) FROM series_occurrences WHERE series_id=1 AND original_starts>=?", day4.Unix()).Scan(&tailRows); err != nil || tailRows != 0 {
		t.Fatalf("expected 0 tail rows after cancel_from, got %d %v", tailRows, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM occurrence_audit WHERE series_id=1 AND action='cancel' AND original_starts>=?", day4.Unix()).Scan(&cancelAudits); err != nil || cancelAudits != 2 {
		t.Fatalf("expected 2 cancel audit rows, got %d %v", cancelAudits, err)
	}
	// Editing entire series after cancel_from must succeed (not fail with exception_conflict)
	if r := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "all", "version": 2, "room_id": 1, "title": "Edited After CancelFrom", "organizer": "admin", "private": false,
		"starts": start.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 4,
	}, nil); r.Code != 204 {
		t.Fatalf("edit all after cancel_from failed: %d %s", r.Code, r.Body.String())
	}

	// Create Until-bounded series on Room 2, cancel from day3, verify Until truncated
	uStart := time.Date(2028, 5, 1, 10, 0, 0, 0, time.UTC)
	if r := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 2, "title": "UntilSeries", "organizer": "admin", "private": false,
		"starts": uStart.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "until": "2028-05-05",
	}, nil); r.Code != 201 {
		t.Fatalf("create until series: %d %s", r.Code, r.Body.String())
	}
	uDay3 := uStart.AddDate(0, 0, 2)
	if r := doSeriesReq(t, h, "POST", "/api/series/2/cancel", token, csrf, map[string]any{"scope": "from", "original_starts": uDay3.Unix()}, map[string]string{"If-Match": "1"}); r.Code != 204 {
		t.Fatalf("cancel from until day3: %d %s", r.Code, r.Body.String())
	}
	var untilRule string
	if err := db.QueryRow("SELECT rule FROM booking_series WHERE id=2").Scan(&untilRule); err != nil || !strings.Contains(untilRule, "2028-05-02") {
		t.Fatalf("expected Until truncated to 2028-05-02, got %s %v", untilRule, err)
	}
}

func TestCancelFromWeeklyUnboundedSeries(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	start := time.Now().UTC().Truncate(time.Second).Add(24 * time.Hour)
	cancelFrom := start
	weeks := 0
	for cancelFrom.Before(start.AddDate(0, 1, 0)) {
		cancelFrom = cancelFrom.AddDate(0, 0, 7)
		weeks++
	}
	created := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "Weekly", "organizer": "admin", "starts": start.Unix(),
		"duration_seconds": 1800, "frequency": recurrence.Weekly, "interval": 1, "weekdays": []time.Weekday{start.Weekday()},
	}, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create series: %d %s", created.Code, created.Body.String())
	}
	canceled := doSeriesReq(t, h, "POST", "/api/series/1/cancel", token, csrf,
		map[string]any{"scope": "from", "original_starts": cancelFrom.Unix()}, map[string]string{"If-Match": "1"})
	if canceled.Code != http.StatusNoContent {
		t.Fatalf("cancel from: %d %s", canceled.Code, canceled.Body.String())
	}
	if err := runConflictScan(&WriteDB{db}, cancelFrom); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("SELECT starts,ends FROM series_occurrences WHERE series_id=1 AND canceled=0 ORDER BY starts")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var starts, ends int64
	for i := 0; i < weeks; i++ {
		if !rows.Next() {
			t.Fatalf("missing retained occurrence %d: %v", i, rows.Err())
		}
		if err := rows.Scan(&starts, &ends); err != nil {
			t.Fatal(err)
		}
		if want := start.AddDate(0, 0, 7*i).Unix(); starts != want || ends != want+1800 {
			t.Fatalf("occurrence %d: got %d–%d, want %d–%d", i, starts, ends, want, want+1800)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("unexpected occurrence after cancellation: %v", rows.Err())
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		start time.Time
		want  int
	}{
		{cancelFrom.AddDate(0, 0, -7), http.StatusConflict},
		{cancelFrom, http.StatusCreated},
		{cancelFrom.AddDate(1, 0, 0), http.StatusCreated},
	} {
		booking := doSeriesReq(t, h, "POST", "/api/bookings", token, csrf, map[string]any{
			"room_id": 1, "title": "Single", "organizer": "admin", "starts": tc.start.Unix(), "ends": tc.start.Unix() + 1800,
		}, nil)
		if booking.Code != tc.want {
			t.Fatalf("booking at %s: got %d %s, want %d", tc.start, booking.Code, booking.Body.String(), tc.want)
		}
	}
}

func TestUnboundedPastStartAndFarPrefixSplitConflict(t *testing.T) {
	db, h, token, csrf := setupSeriesScopeTest(t, time.UTC)
	now := time.Now().UTC().Truncate(time.Second)
	pastStart := now.AddDate(0, 0, -3)
	// Insert unbounded series starting 3 days in the past (plus materialized past occurrences)
	if r := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 1, "title": "PastInf", "organizer": "admin", "private": false,
		"starts": pastStart.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}, nil); r.Code != 201 {
		t.Fatalf("create past inf: %d %s", r.Code, r.Body.String())
	}
	if err := materializeUnbounded(&WriteDB{db}, pastStart, now.AddDate(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	// Ended occurrences block all-scope edit; rejection leaves series and occurrence history unchanged.
	beforeSeries, beforeOccurrences, beforeAudit := snapshotSeriesScope(t, db, 1)
	endedEdit := doSeriesReq(t, h, "POST", "/api/series/1", token, csrf, map[string]any{
		"scope": "all", "version": 1, "room_id": 1, "title": "PastInf Edited", "organizer": "admin", "private": false,
		"starts": pastStart.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}, nil)
	if endedEdit.Code != http.StatusConflict || endedEdit.Body.String() != "booking_ended\n" {
		t.Fatalf("ended series edit: %d %q", endedEdit.Code, endedEdit.Body.String())
	}
	afterSeries, afterOccurrences, afterAudit := snapshotSeriesScope(t, db, 1)
	if beforeSeries != afterSeries || beforeOccurrences != afterOccurrences || beforeAudit != afterAudit {
		t.Fatal("rejected edit changed series, occurrences, or audit")
	}

	// Finite series > 12m out: create 10 daily occurrences starting 15 months from now, convert to unbounded with exception at +15m
	farStart := now.AddDate(1, 3, 0)
	if r := doSeriesReq(t, h, "POST", "/api/series", token, csrf, map[string]any{
		"room_id": 2, "title": "FarSeries", "organizer": "admin", "private": false,
		"starts": farStart.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 10,
	}, nil); r.Code != 201 {
		t.Fatalf("create far: %d %s", r.Code, r.Body.String())
	}
	// Make day 2 an exception beyond 12m horizon, then convert series 2 to unbounded (must preserve beyond-horizon exception)
	farDay2 := farStart.AddDate(0, 0, 1)
	if r := doSeriesReq(t, h, "POST", "/api/series/2/occurrences/"+jsonNum(farDay2.Unix()), token, csrf, map[string]any{
		"room_id": 2, "title": "Far Exc", "organizer": "admin", "private": false,
		"starts": farDay2.Unix(), "ends": farDay2.Unix() + 1800, "version": 1,
	}, nil); r.Code != 204 {
		t.Fatalf("far exc: %d", r.Code)
	}
	if r := doSeriesReq(t, h, "POST", "/api/series/2", token, csrf, map[string]any{
		"scope": "all", "version": 1, "room_id": 2, "title": "Far Now Unbounded", "organizer": "admin", "private": false,
		"starts": farStart.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1,
	}, nil); r.Code != 204 {
		t.Fatalf("convert far finite with exc to unbounded failed: %d %s", r.Code, r.Body.String())
	}
	// Split series 2 from day 5 (>12m out), trying to move new tail back onto day 3 of kept prefix (>12m out): must return 409!
	farDay3 := farStart.AddDate(0, 0, 2)
	farDay5 := farStart.AddDate(0, 0, 4)
	if r := doSeriesReq(t, h, "POST", "/api/series/2", token, csrf, map[string]any{
		"scope": "from", "original_starts": farDay5.Unix(), "version": 2,
		"room_id": 2, "title": "Overlap Far Prefix", "organizer": "admin", "private": false,
		"starts": farDay3.Unix(), "duration_seconds": 1800, "frequency": 1, "interval": 1, "count": 5,
	}, nil); r.Code != 409 {
		t.Fatalf("expected 409 overlapping far kept prefix, got %d %s", r.Code, r.Body.String())
	}
}
