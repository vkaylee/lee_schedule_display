package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type statsPayload struct {
	Read  databasePoolStats `json:"read"`
	Write databasePoolStats `json:"write"`
}

func openDatabaseStatsTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "dbstats.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02')"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("z", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	return db, token
}

func readStatsEvent(t *testing.T, r *bufio.Reader) statsPayload {
	t.Helper()
	eventLine, err := r.ReadString('\n')
	if err != nil || eventLine != "event: stats\n" {
		t.Fatalf("event line: %q %v", eventLine, err)
	}
	dataLine, err := r.ReadString('\n')
	if err != nil || !strings.HasPrefix(dataLine, "data: ") {
		t.Fatalf("data line: %q %v", dataLine, err)
	}
	sep, err := r.ReadString('\n')
	if err != nil || sep != "\n" {
		t.Fatalf("separator: %q %v", sep, err)
	}
	var p statsPayload
	if err := json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSuffix(dataLine, "\n"), "data: ")), &p); err != nil {
		t.Fatalf("json: %v", err)
	}
	return p
}

func adminStub(token string) sessionCheck {
	return func(w http.ResponseWriter, r *http.Request) (string, string, string, bool) {
		return token, "admin", "csrf", true
	}
}

func TestDatabaseStatsRejectsUnauthenticated(t *testing.T) {
	db, _ := openDatabaseStatsTestDB(t)
	reject := sessionCheck(func(w http.ResponseWriter, r *http.Request) (string, string, string, bool) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return "", "", "", false
	})
	h := newDatabaseStatsStream(&ReadDB{db}, &WriteDB{db}, reject, time.Hour, 256)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/admin/database/events", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestDatabaseStatsRejectsForbidden(t *testing.T) {
	db, _ := openDatabaseStatsTestDB(t)
	if _, err := db.Exec("INSERT INTO users(username,salt,password_hash,is_admin) VALUES('user2',X'03',X'04',0)"); err != nil {
		t.Fatal(err)
	}
	nonAdminToken := strings.Repeat("x", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,2,'csrf2',?)", tokenHash(nonAdminToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	stub := sessionCheck(func(w http.ResponseWriter, r *http.Request) (string, string, string, bool) {
		return nonAdminToken, "user2", "csrf2", true
	})
	h := newDatabaseStatsStream(&ReadDB{db}, &WriteDB{db}, stub, time.Hour, 256)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/admin/database/events", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
}

func TestDatabaseStatsSnapshotOnConnect(t *testing.T) {
	db, token := openDatabaseStatsTestDB(t)
	h := newDatabaseStatsStream(&ReadDB{db}, &WriteDB{db}, adminStub(token), time.Hour, 256)
	server := httptest.NewServer(h)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/admin/database/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}
	p := readStatsEvent(t, bufio.NewReader(resp.Body))
	// Verify both pools report non-negative values.
	for _, pool := range []databasePoolStats{p.Read, p.Write} {
		if pool.Open < 0 || pool.InUse < 0 || pool.Idle < 0 || pool.WaitCount < 0 || pool.WaitDurationNS < 0 {
			t.Fatalf("unexpected negative pool stat: %+v", pool)
		}
	}
}

func TestDatabaseStatsPeriodicUpdate(t *testing.T) {
	db, token := openDatabaseStatsTestDB(t)
	h := newDatabaseStatsStream(&ReadDB{db}, &WriteDB{db}, adminStub(token), 20*time.Millisecond, 256)
	server := httptest.NewServer(h)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/admin/database/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	readStatsEvent(t, r)
	readStatsEvent(t, r) // second event arrives after one tick
}

func TestDatabaseStatsStreamLimit(t *testing.T) {
	db, token := openDatabaseStatsTestDB(t)
	h := newDatabaseStatsStream(&ReadDB{db}, &WriteDB{db}, adminStub(token), time.Hour, 1)
	server := httptest.NewServer(h)
	defer server.Close()
	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()
	req1, _ := http.NewRequestWithContext(ctx1, http.MethodGet, server.URL+"/api/admin/database/events", nil)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("first stream status = %d", resp1.StatusCode)
	}
	readStatsEvent(t, bufio.NewReader(resp1.Body)) // ensure slot is taken
	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/api/admin/database/events", nil)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second stream status = %d, want 503", resp2.StatusCode)
	}
}

func TestDatabaseStatsRevocationStopsStream(t *testing.T) {
	db, token := openDatabaseStatsTestDB(t)
	h := newDatabaseStatsStream(&ReadDB{db}, &WriteDB{db}, adminStub(token), 20*time.Millisecond, 256)
	server := httptest.NewServer(h)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/admin/database/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	readStatsEvent(t, r)
	if _, err := db.Exec("DELETE FROM sessions WHERE token_hash=?", tokenHash(token)); err != nil {
		t.Fatal(err)
	}
	// After revocation the next tick closes the stream.
	_, err = r.ReadString('\n')
	if err == nil {
		t.Fatal("stream remained open after revocation")
	}
}
