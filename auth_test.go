package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestProxySetupLimit(t *testing.T) {
	proxy := netip.MustParseAddr("192.0.2.10")
	for _, tc := range []struct {
		name, remote string
		trusted      netip.Addr
		headers      []string
		want         int
	}{
		{"missing", "192.0.2.10:123", proxy, nil, 400},
		{"empty", "192.0.2.10:123", proxy, []string{""}, 400},
		{"malformed", "192.0.2.10:123", proxy, []string{"192.0.2.1:42"}, 400},
		{"list", "192.0.2.10:123", proxy, []string{"192.0.2.1, 192.0.2.2"}, 400},
		{"multiple", "192.0.2.10:123", proxy, []string{"192.0.2.1", "192.0.2.2"}, 400},
		{"ipv6 zone", "[2001:db8::10]:123", netip.MustParseAddr("2001:db8::10"), []string{"fe80::1%eth0"}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := authHandler(nil, "https://example.test", tc.trusted, time.UTC)
			r := httptest.NewRequest("POST", "/api/setup", strings.NewReader("{}"))
			r.RemoteAddr = tc.remote
			r.Header.Set("Origin", "https://example.test")
			for _, v := range tc.headers {
				r.Header.Add("X-Real-IP", v)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name, remote string
		trusted      netip.Addr
		clients      []string
		want         []int
	}{
		{"proxy clients", "192.0.2.10:123", proxy, []string{"198.51.100.1", "198.51.100.1", "198.51.100.1", "198.51.100.1", "198.51.100.1", "198.51.100.1", "198.51.100.2"}, []int{409, 409, 409, 409, 409, 429, 409}},
		{"ipv6 clients", "[2001:db8::10]:123", netip.MustParseAddr("2001:db8::10"), []string{"2001:db8::1", "2001:db8::2", "2001:db8::3", "2001:db8::4", "2001:db8::5", "2001:db8::6", "2001:db8:0:1::1"}, []int{409, 409, 409, 409, 409, 429, 409}},
		{"spoof", "192.0.2.11:123", proxy, []string{"198.51.100.1", "198.51.100.2", "198.51.100.3", "198.51.100.4", "198.51.100.5", "198.51.100.6"}, []int{409, 409, 409, 409, 409, 429}},
		{"default", "192.0.2.10:123", netip.Addr{}, []string{"198.51.100.1", "198.51.100.2", "198.51.100.3", "198.51.100.4", "198.51.100.5", "198.51.100.6"}, []int{409, 409, 409, 409, 409, 429}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := authHandler(nil, "https://example.test", tc.trusted, time.UTC)
			for i, client := range tc.clients {
				r := httptest.NewRequest("POST", "/api/setup", strings.NewReader("{}"))
				r.RemoteAddr = tc.remote
				r.Header.Set("Origin", "https://example.test")
				r.Header.Set("X-Real-IP", client)
				r.Header.Set("X-Forwarded-For", client)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != tc.want[i] {
					t.Fatalf("request %d: status = %d, want %d", i, w.Code, tc.want[i])
				}
			}
		})
	}
}

func TestLoginLimitCapacity(t *testing.T) {
	now := time.Now()
	limit := &loginLimit{attempts: make(map[string][]time.Time)}
	for i := 0; i < 10000; i++ {
		limit.attempts[netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}).String()] = []time.Time{now}
	}
	if limit.allow("192.0.2.1") {
		t.Fatal("new client allowed while table is full")
	}
	for i := 0; i < 4; i++ {
		if !limit.allow("10.0.0.0") {
			t.Fatal("existing client blocked below its limit")
		}
	}
	if limit.allow("10.0.0.0") {
		t.Fatal("existing client exceeded its limit")
	}
	limit.attempts["10.0.0.1"] = []time.Time{now.Add(-16 * time.Minute)}
	if !limit.allow("192.0.2.1") {
		t.Fatal("expired entry did not free capacity")
	}
}

func TestLoginLimitConcurrent(t *testing.T) {
	limit := &loginLimit{attempts: make(map[string][]time.Time)}
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Go(func() {
			if limit.allow("192.0.2.1") {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 5 {
		t.Fatalf("allowed %d requests, want 5", allowed.Load())
	}
}

func TestFailedLoginLimitWindowsAndReset(t *testing.T) {
	limit := newFailedLoginLimit(2)
	now := time.Now()
	ip := "192.0.2.1"
	for i := 0; i < 3; i++ {
		limit.recordFailure(ip, "alice", now.Add(time.Duration(i)*time.Second))
	}
	if !limit.blocked(ip, "alice", now.Add(3*time.Second)) {
		t.Fatal("fourth attempt should be blocked after three failures")
	}
	if limit.blocked(ip, "bob", now.Add(3*time.Second)) || limit.blocked("192.0.2.2", "alice", now.Add(3*time.Second)) {
		t.Fatal("different identity must have independent limit")
	}
	limit.reset(ip, "alice")
	if limit.blocked(ip, "alice", now.Add(3*time.Second)) {
		t.Fatal("successful login should reset identity failures")
	}
}

func TestFailedLoginLimitLongWindowAndNormalization(t *testing.T) {
	limit := newFailedLoginLimit(2)
	now := time.Now()
	for i := 0; i < 2; i++ {
		limit.recordFailure("192.0.2.1", " Alice ", now.Add(time.Duration(i)*30*time.Second))
	}
	if limit.blocked("192.0.2.1", "Alice", now.Add(31*time.Second)) {
		t.Fatal("trimmed username must share failure bucket")
	}
	limit.reset("192.0.2.1", "Alice")
	for i := 0; i < 10; i++ {
		limit.recordFailure("192.0.2.1", "é", now.Add(time.Duration(i)*31*time.Second))
	}
	if !limit.blocked("192.0.2.1", "é", now.Add(5*time.Minute)) {
		t.Fatal("canonically equivalent usernames must share bucket and 15-minute limit")
	}
	if limit.blocked("192.0.2.1", "é", now.Add(16*time.Minute)) {
		t.Fatal("expired failures should no longer block")
	}
}

func TestFailedLoginLimitCleanupAndCapacity(t *testing.T) {
	limit := newFailedLoginLimit(1)
	now := time.Now()
	limit.recordFailure("192.0.2.1", "alice", now)
	limit.cleanup(now.Add(14 * time.Minute))
	if len(limit.attempts) != 1 {
		t.Fatal("cleanup removed an active bucket")
	}
	limit.cleanup(now.Add(15 * time.Minute))
	if len(limit.attempts) != 0 {
		t.Fatal("cleanup retained expired bucket")
	}
	limit.recordFailure("192.0.2.1", "alice", now.Add(16*time.Minute))
	limit.recordFailure("192.0.2.1", "bob", now.Add(16*time.Minute))
	if len(limit.attempts) != 1 {
		t.Fatal("capacity should reject new identity instead of growing map")
	}
	if !limit.blocked("192.0.2.1", "bob", now.Add(16*time.Minute)) {
		t.Fatal("new identity should fail closed while at capacity")
	}
}

func TestFailedLoginLimitConcurrent(t *testing.T) {
	limit := newFailedLoginLimit(10)
	var recorded atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Go(func() {
			if limit.recordFailure("192.0.2.1", "alice", time.Now()) {
				recorded.Add(1)
			}
		})
	}
	wg.Wait()
	if recorded.Load() != 3 {
		t.Fatalf("recorded %d failures, want short-window cap 3", recorded.Load())
	}
}

func TestFailedLoginLimitJanitor(t *testing.T) {
	limit := newFailedLoginLimit(2)
	now := time.Now()
	limit.recordFailure("192.0.2.1", "alice", now)
	ticks := make(chan time.Time)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		limit.runJanitor(ctx, ticks)
		close(done)
	}()
	ticks <- now.Add(15 * time.Minute)
	close(ticks)
	<-done
	cancel()
	if len(limit.attempts) != 0 {
		t.Fatal("janitor did not clean expired bucket")
	}
}

func TestNormalizeLoginUsername(t *testing.T) {
	if got := normalizeLoginUsername("  é  "); got != "é" {
		t.Fatalf("normalized username = %q, want NFC-trimmed %q", got, "é")
	}
}

func TestHTTPOrigins(t *testing.T) {
	for _, tc := range []struct {
		origin string
		valid  bool
	}{
		{"http://localhost:8080", true},
		{"http://127.0.0.1:8080", true},
		{"http://192.168.2.162:8080", true},
		{"http://schedule.local:8080", true},
		{"http://example.test", true},
		{"https://example.test", true},
		{"https://example.test/path", false},
		{"http://:8080", false},
		{"ftp://example.test", false},
		{"http://user@example.test", false},
		{"http://example.test?a=1", false},
		{"http://example.test#frag", false},
	} {
		if validOrigin(tc.origin) != tc.valid {
			t.Errorf("validOrigin(%q) != %v", tc.origin, tc.valid)
		}
	}
}

func TestAuthenticationOverLocalHTTP(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		origin, cookieName string
		secure             bool
	}{
		{"http://localhost:8080", "__Host-session", true},
		{"https://example.test", "__Host-session", true},
		{"http://192.168.2.162:8080", "dev-session", false},
		{"http://schedule.local:8080", "dev-session", false},
	} {
		origin := tc.origin
		h := authHandler(db, origin, netip.Addr{}, time.UTC)
		r := httptest.NewRequest("POST", "http://localhost:8080/api/login", strings.NewReader(`{"username":"admin","password":"long-password-123"}`))
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d", origin, w.Code)
		}
		cookie := w.Result().Cookies()[0]
		if cookie.Name != tc.cookieName || cookie.Secure != tc.secure {
			t.Fatalf("session cookie = %q, Secure=%v", cookie.Name, cookie.Secure)
		}
		r = httptest.NewRequest("GET", "http://localhost:8080/api/session", nil)
		r.AddCookie(cookie)
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s session: %d", origin, w.Code)
		}
	}
}

func TestTokenLifetimeConfigurationAndRefresh(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO users(username,salt,password_hash,is_admin,ldap_subject) VALUES('member',X'01',X'02',0,'example.test/member')"); err != nil {
		t.Fatal(err)
	}
	h := authHandler(db, "https://example.test", netip.Addr{}, time.UTC)
	request := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1234"
		if method != http.MethodGet {
			r.Header.Set("Origin", "https://example.test")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
			if strings.HasSuffix(path, "/refresh") || path == "/api/logout" {
				r.AddCookie(&http.Cookie{Name: "__Host-refresh-csrf", Value: csrf})
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := request("POST", "/api/login", `{"username":"admin","password":"long-password-123"}`, nil, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", login.Code, login.Body.String())
	}
	var loginBody struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &loginBody); err != nil {
		t.Fatal(err)
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 3 {
		t.Fatalf("login cookies = %d, want access, refresh, and refresh CSRF", len(cookies))
	}
	access, refresh := cookies[0], cookies[1]
	var csrfCookie *http.Cookie
	for _, cookie := range cookies {
		if cookie.Name == "__Host-refresh-csrf" {
			csrfCookie = cookie
		}
	}
	if csrfCookie == nil || csrfCookie.HttpOnly {
		t.Fatal("refresh CSRF cookie missing or HttpOnly")
	}
	if access.Name != "__Host-session" || refresh.Name != "__Host-refresh" || access.MaxAge < 15*60-2 || access.MaxAge > 15*60 || refresh.MaxAge < 12*60*60-2 || refresh.MaxAge > 12*60*60 {
		t.Fatalf("unexpected cookies: %#v", cookies)
	}
	got := request("GET", "/api/admin/token-lifetime", "", access, "")
	if got.Code != http.StatusOK || got.Body.String() != "{\"access_minutes\":15,\"refresh_hours\":12}\n" {
		t.Fatalf("default settings = %d %q", got.Code, got.Body.String())
	}
	nonAdminToken := strings.Repeat("m", 43)
	if _, err := db.Exec("INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,2,'member-csrf',?)", tokenHash(nonAdminToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	memberCookie := &http.Cookie{Name: "__Host-session", Value: nonAdminToken}
	if res := request("GET", "/api/admin/token-lifetime", "", memberCookie, ""); res.Code != http.StatusForbidden {
		t.Fatalf("non-admin GET token-lifetime = %d, want 403", res.Code)
	}
	if res := request("PUT", "/api/admin/token-lifetime", `{"access_minutes":10,"refresh_hours":12}`, memberCookie, "member-csrf"); res.Code != http.StatusForbidden {
		t.Fatalf("non-admin PUT token-lifetime = %d, want 403", res.Code)
	}
	updated := request("PUT", "/api/admin/token-lifetime", `{"access_minutes":20,"refresh_hours":24}`, access, loginBody.CSRF)
	if updated.Code != http.StatusNoContent {
		t.Fatalf("update status = %d, body=%s", updated.Code, updated.Body.String())
	}
	for _, invalidPayload := range []string{
		`{"access_minutes":60,"refresh_hours":1}`,
		`{"access_minutes":0,"refresh_hours":12}`,
		`{"access_minutes":10080,"refresh_hours":168}`,
		`{"access_minutes":10081,"refresh_hours":169}`,
		`{"access_minutes":15,"refresh_hours":721}`,
	} {
		if invalid := request("PUT", "/api/admin/token-lifetime", invalidPayload, access, loginBody.CSRF); invalid.Code != http.StatusBadRequest {
			t.Fatalf("invalid duration %s status = %d", invalidPayload, invalid.Code)
		}
	}
	maximum := request("PUT", "/api/admin/token-lifetime", `{"access_minutes":10080,"refresh_hours":169}`, access, loginBody.CSRF)
	if maximum.Code != http.StatusNoContent {
		t.Fatalf("maximum duration status = %d, body=%s", maximum.Code, maximum.Body.String())
	}
	if reset := request("PUT", "/api/admin/token-lifetime", `{"access_minutes":20,"refresh_hours":24}`, access, loginBody.CSRF); reset.Code != http.StatusNoContent {
		t.Fatalf("reset duration status = %d", reset.Code)
	}
	// Missing X-CSRF-Token header even when cookie is present must return 403
	headerMissingReq := httptest.NewRequest("POST", "https://example.test/api/session/refresh", nil)
	headerMissingReq.Header.Set("Origin", "https://example.test")
	headerMissingReq.AddCookie(refresh)
	headerMissingReq.AddCookie(csrfCookie)
	headerMissingRes := httptest.NewRecorder()
	h.ServeHTTP(headerMissingRes, headerMissingReq)
	if headerMissingRes.Code != http.StatusForbidden {
		t.Fatalf("refresh without X-CSRF-Token header = %d, want 403", headerMissingRes.Code)
	}

	refreshed := request("POST", "/api/session/refresh", "", refresh, csrfCookie.Value)
	if refreshed.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body=%s", refreshed.Code, refreshed.Body.String())
	}
	rotated := refreshed.Result().Cookies()
	if len(rotated) != 3 || rotated[0].Value == access.Value || rotated[1].Value == refresh.Value || rotated[0].MaxAge < 20*60-2 || rotated[0].MaxAge > 20*60 || rotated[1].MaxAge < 24*60*60-2 || rotated[1].MaxAge > 24*60*60 || rotated[2].Name != "__Host-refresh-csrf" || rotated[2].HttpOnly || rotated[2].Value == csrfCookie.Value {
		t.Fatalf("unexpected rotated cookies: %#v", rotated)
	}
	if stale := request("GET", "/api/session", "", access, ""); stale.Code != http.StatusUnauthorized {
		t.Fatalf("old access token status = %d", stale.Code)
	}
	newSession := request("GET", "/api/session", "", rotated[0], "")
	if newSession.Code != http.StatusOK {
		t.Fatalf("new access session status = %d", newSession.Code)
	}
	newAdminSettings := request("GET", "/api/admin/token-lifetime", "", rotated[0], "")
	if newAdminSettings.Code != http.StatusOK {
		t.Fatalf("admin settings with rotated token status = %d", newAdminSettings.Code)
	}
	var refreshedBody struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(refreshed.Body.Bytes(), &refreshedBody); err != nil {
		t.Fatal(err)
	}
	if language := request("PUT", "/api/session/language", `{"language":"en"}`, rotated[0], refreshedBody.CSRF); language.Code != http.StatusNoContent {
		t.Fatalf("language update with rotated token status = %d body=%s", language.Code, language.Body.String())
	}
	if rejected := request("POST", "/api/session/refresh", "", refresh, ""); rejected.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d", rejected.Code)
	}
	if replay := request("POST", "/api/session/refresh", "", refresh, csrfCookie.Value); replay.Code != http.StatusUnauthorized {
		t.Fatalf("replayed refresh status = %d", replay.Code)
	}

	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	start := make(chan struct{})
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			response := request("POST", "/api/session/refresh", "", rotated[1], rotated[2].Value)
			statuses <- response.Code
		}()
	}
	close(start)
	wg.Wait()
	close(statuses)
	wins, losses := 0, 0
	var gotStatuses []int
	for status := range statuses {
		gotStatuses = append(gotStatuses, status)
		switch status {
		case http.StatusOK:
			wins++
		case http.StatusUnauthorized, http.StatusServiceUnavailable:
			losses++
		}
	}
	if wins != 1 || losses != 1 {
		t.Fatalf("concurrent refresh results: success=%d failed=%d statuses=%v", wins, losses, gotStatuses)
	}
}

func TestExpiredAccessStillAllowsRefreshAfterSessionCheck(t *testing.T) {
	db, err := sql.Open("sqlite", sqliteDSN(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	h := authHandler(db, "https://example.test", netip.Addr{}, time.UTC)
	login := httptest.NewRequest("POST", "https://example.test/api/login", strings.NewReader(`{"username":"admin","password":"long-password-123"}`))
	login.Header.Set("Origin", "https://example.test")
	login.RemoteAddr = "192.0.2.1:1234"
	loginRes := httptest.NewRecorder()
	h.ServeHTTP(loginRes, login)
	if loginRes.Code != http.StatusOK {
		t.Fatalf("login = %d", loginRes.Code)
	}
	var access, refresh, csrf *http.Cookie
	for _, c := range loginRes.Result().Cookies() {
		switch c.Name {
		case "__Host-session":
			access = c
		case "__Host-refresh":
			refresh = c
		case "__Host-refresh-csrf":
			csrf = c
		}
	}
	if _, err := db.Exec("UPDATE sessions SET expires=? WHERE token_hash=?", time.Now().Add(-time.Minute).Unix(), tokenHash(access.Value)); err != nil {
		t.Fatal(err)
	}
	sessionReq := httptest.NewRequest("GET", "https://example.test/api/session", nil)
	sessionReq.AddCookie(access)
	sessionRes := httptest.NewRecorder()
	h.ServeHTTP(sessionRes, sessionReq)
	if sessionRes.Code != http.StatusUnauthorized {
		t.Fatalf("expired session status = %d, want 401", sessionRes.Code)
	}
	refreshReq := httptest.NewRequest("POST", "https://example.test/api/session/refresh", nil)
	refreshReq.Header.Set("Origin", "https://example.test")
	refreshReq.Header.Set("X-CSRF-Token", csrf.Value)
	refreshReq.AddCookie(refresh)
	refreshReq.AddCookie(csrf)
	refreshRes := httptest.NewRecorder()
	h.ServeHTTP(refreshRes, refreshReq)
	if refreshRes.Code != http.StatusOK {
		t.Fatalf("refresh after expired session check = %d, want 200", refreshRes.Code)
	}
}

func TestSQLiteForeignKeysEnabledAfterReconnect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "foreign-keys.db")
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(3)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	connections := make([]*sql.Conn, 0, 3)
	for range 3 {
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		connections = append(connections, conn)
	}
	for _, conn := range connections {
		var enabled int
		if err := conn.QueryRowContext(context.Background(), "PRAGMA foreign_keys").Scan(&enabled); err != nil || enabled != 1 {
			t.Fatalf("foreign_keys=%d err=%v", enabled, err)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var enabled int
	if err := conn.QueryRowContext(context.Background(), "PRAGMA foreign_keys").Scan(&enabled); err != nil || enabled != 1 {
		t.Fatalf("reconnected foreign_keys=%d err=%v", enabled, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	oldToken, newToken, refreshToken := strings.Repeat("o", 43), strings.Repeat("n", 43), strings.Repeat("r", 43)
	if _, err := db.Exec("INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'csrf',?)", tokenHash(oldToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO refresh_sessions(session_hash,refresh_hash,access_hash,csrf,refresh_expires) VALUES(?,?,?,'csrf',?)", tokenHash(oldToken), tokenHash(refreshToken), tokenHash(oldToken), time.Now().Add(12*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE sessions SET token_hash=? WHERE token_hash=?", tokenHash(newToken), tokenHash(oldToken)); err != nil {
		t.Fatal(err)
	}
	var linked int
	if err := db.QueryRow("SELECT count(*) FROM refresh_sessions WHERE session_hash=?", tokenHash(newToken)).Scan(&linked); err != nil || linked != 1 {
		t.Fatalf("cascaded refresh mapping count=%d err=%v", linked, err)
	}
}

func TestConcurrentRefreshWithMultipleConnections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.db")
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(4)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	h := authHandler(db, "https://example.test", netip.Addr{}, time.UTC)
	login := httptest.NewRequest("POST", "https://example.test/api/login", strings.NewReader(`{"username":"admin","password":"long-password-123"}`))
	login.Header.Set("Origin", "https://example.test")
	login.RemoteAddr = "192.0.2.1:1234"
	loginResponse := httptest.NewRecorder()
	h.ServeHTTP(loginResponse, login)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d", loginResponse.Code)
	}
	cookies := loginResponse.Result().Cookies()
	var refresh, csrf *http.Cookie
	for _, cookie := range cookies {
		switch cookie.Name {
		case "__Host-refresh":
			refresh = cookie
		case "__Host-refresh-csrf":
			csrf = cookie
		}
	}
	if refresh == nil || csrf == nil {
		t.Fatal("login omitted refresh cookies")
	}
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r := httptest.NewRequest("POST", "https://example.test/api/session/refresh", nil)
			r.Header.Set("Origin", "https://example.test")
			r.Header.Set("X-CSRF-Token", csrf.Value)
			r.AddCookie(refresh)
			r.AddCookie(csrf)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			responses <- w
		}()
	}
	close(start)
	wg.Wait()
	close(responses)
	wins, transient, unauthorized := 0, 0, 0
	for response := range responses {
		switch response.Code {
		case http.StatusOK:
			wins++
			rotated := response.Result().Cookies()
			if len(rotated) != 3 {
				t.Fatalf("winner cookies = %d, want 3", len(rotated))
			}
			r := httptest.NewRequest("GET", "https://example.test/api/session", nil)
			r.AddCookie(rotated[0])
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("winning access token status = %d", w.Code)
			}
		case http.StatusServiceUnavailable:
			transient++
		case http.StatusUnauthorized:
			unauthorized++
		default:
			t.Fatalf("unexpected refresh status = %d", response.Code)
		}
	}
	if wins != 1 || transient+unauthorized != 1 {
		t.Fatalf("refresh results: success=%d transient=%d unauthorized=%d", wins, transient, unauthorized)
	}
}

func TestLegacySessionLogoutAndGooseMigration(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	sql1, err := embeddedMigrations.ReadFile("migrations/00001_initial_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(sql1)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')));
INSERT INTO goose_db_version(version_id,is_applied) VALUES(0,1),(1,1);`); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("l", 43)
	if _, err := db.Exec("INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'legacy-csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	var refreshCount int
	if err := db.QueryRow("SELECT count(*) FROM refresh_sessions").Scan(&refreshCount); err != nil || refreshCount != 0 {
		t.Fatalf("legacy refresh sessions=%d err=%v", refreshCount, err)
	}
	h := authHandler(db, "https://example.test", netip.Addr{}, time.UTC)
	r := httptest.NewRequest("POST", "https://example.test/api/logout", nil)
	r.Header.Set("Origin", "https://example.test")
	r.Header.Set("X-CSRF-Token", "legacy-csrf")
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent || countSessions(t, db) != 0 {
		t.Fatalf("legacy logout status=%d sessions=%d", w.Code, countSessions(t, db))
	}
}

func TestLogoutWorksWithExpiredAccessAndLiveRefresh(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	h := authHandler(db, "https://example.test", netip.Addr{}, time.UTC)
	login := httptest.NewRequest("POST", "https://example.test/api/login", strings.NewReader(`{"username":"admin","password":"long-password-123"}`))
	login.Header.Set("Origin", "https://example.test")
	login.RemoteAddr = "192.0.2.1:1234"
	loginResponse := httptest.NewRecorder()
	h.ServeHTTP(loginResponse, login)
	cookies := loginResponse.Result().Cookies()
	var access, refresh, csrf *http.Cookie
	for _, cookie := range cookies {
		switch cookie.Name {
		case "__Host-session":
			access = cookie
		case "__Host-refresh":
			refresh = cookie
		case "__Host-refresh-csrf":
			csrf = cookie
		}
	}
	if access == nil || refresh == nil || csrf == nil {
		t.Fatal("login omitted session cookies")
	}
	if _, err := db.Exec("UPDATE sessions SET expires=? WHERE token_hash=?", time.Now().Add(-time.Minute).Unix(), tokenHash(access.Value)); err != nil {
		t.Fatal(err)
	}
	logout := httptest.NewRequest("POST", "https://example.test/api/logout", nil)
	logout.Header.Set("Origin", "https://example.test")
	logout.Header.Set("X-CSRF-Token", csrf.Value)
	logout.AddCookie(refresh)
	logout.AddCookie(csrf)
	logoutResponse := httptest.NewRecorder()
	h.ServeHTTP(logoutResponse, logout)
	if logoutResponse.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, body=%s", logoutResponse.Code, logoutResponse.Body.String())
	}
	if count := countSessions(t, db); count != 0 {
		t.Fatalf("sessions after logout = %d, want 0", count)
	}
}

func TestExpiredRefreshCleanupPreservesLiveSessions(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, tc := range []struct {
		name            string
		access, refresh time.Time
		wantSessions    int
		wantRefresh     int
	}{
		{"refresh-expired-access-live", now.Add(time.Hour), now.Add(-time.Minute), 1, 0},
		{"access-expired-refresh-live", now.Add(-time.Minute), now.Add(time.Hour), 1, 1},
		{"both-expired", now.Add(-time.Minute), now.Add(-time.Hour), 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec("DELETE FROM refresh_sessions"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("DELETE FROM sessions"); err != nil {
				t.Fatal(err)
			}
			token := strings.Repeat("a", 43)
			if _, err := db.Exec("INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'csrf',?)", tokenHash(token), tc.access.Unix()); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO refresh_sessions(session_hash,refresh_hash,access_hash,csrf,refresh_expires) VALUES(?,?,?,'csrf',?)", tokenHash(token), tokenHash(strings.Repeat("b", 43)), tokenHash(token), tc.refresh.Unix()); err != nil {
				t.Fatal(err)
			}
			if err := cleanupExpiredSessions(context.Background(), &WriteDB{db}, now); err != nil {
				t.Fatal(err)
			}
			var sCount, rCount int
			if err := db.QueryRow("SELECT count(*) FROM sessions").Scan(&sCount); err != nil || sCount != tc.wantSessions {
				t.Fatalf("session count=%d err=%v, want %d", sCount, err, tc.wantSessions)
			}
			if err := db.QueryRow("SELECT count(*) FROM refresh_sessions").Scan(&rCount); err != nil || rCount != tc.wantRefresh {
				t.Fatalf("refresh count=%d err=%v, want %d", rCount, err, tc.wantRefresh)
			}
		})
	}
}

func countSessions(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestServerReadTimeout(t *testing.T) {
	server := newServer(nil)
	if server.ReadTimeout <= 0 || server.ReadTimeout > 30*time.Second {
		t.Fatalf("ReadTimeout = %s", server.ReadTimeout)
	}
}

func TestAuthentication(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "admin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(&WriteDB{db}, "other", "long-password-123"); err == nil {
		t.Fatal("second bootstrap succeeded")
	}
	h := authHandler(db, "https://example.test", netip.Addr{}, time.UTC)
	request := func(method, path, body, origin string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1234"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/api/session", "", "", nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/login", `{}`, "", nil, ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/login", `{"username":"admin","password":"wrong"}`, "https://example.test", nil, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	w := request("POST", "/api/login", `{"username":"admin","password":"long-password-123"}`, "https://example.test", nil, "")
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	var response struct {
		Username string `json:"username"`
		CSRF     string `json:"csrf_token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Username != "admin" || response.CSRF == "" {
		t.Fatalf("response: %s %v", w.Body.String(), err)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 3 || cookies[0].Name != "__Host-session" || cookies[0].Path != "/" || cookies[0].Domain != "" || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[1].Name != "__Host-refresh" || !cookies[1].HttpOnly || cookies[2].Name != "__Host-refresh-csrf" || cookies[2].HttpOnly {
		t.Fatal(cookies)
	}
	cookie := cookies[0]
	duplicate := httptest.NewRequest("GET", "https://example.test/api/session", nil)
	duplicate.AddCookie(cookie)
	duplicate.AddCookie(cookie)
	duplicatedResponse := httptest.NewRecorder()
	h.ServeHTTP(duplicatedResponse, duplicate)
	if duplicatedResponse.Code != http.StatusUnauthorized {
		t.Fatalf("duplicate cookie: %d", duplicatedResponse.Code)
	}
	if w := request("GET", "/api/session", "", "", cookie, ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/logout", "", "https://example.test", cookie, "bad"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/logout", "", "https://example.test", cookie, response.CSRF); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/api/session", "", "", cookie, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	w = request("POST", "/api/login", `{"username":"admin","password":"long-password-123"}`, "https://example.test", nil, "")
	if w.Code != 200 {
		t.Fatalf("successful login should reset identity, got %d", w.Code)
	}
	for i := 0; i < 3; i++ {
		if w := request("POST", "/api/login", `{"username":"admin","password":"wrong"}`, "https://example.test", nil, ""); w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	if w := request("POST", "/api/login", `{"username":"other","password":"wrong"}`, "https://example.test", nil, ""); w.Code != 401 {
		t.Fatalf("different username should have independent bucket, got %d", w.Code)
	}
	if w := request("POST", "/api/login", `{"username":"admin","password":"wrong"}`, "https://example.test", nil, ""); w.Code != 429 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/api/login", `{}`, "https://evil.test", nil, ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
}

func TestInitialWebSetup(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	writeDB := &WriteDB{db}
	readDB := &ReadDB{db}
	if err := migrate(writeDB); err != nil {
		t.Fatal(err)
	}
	setup, token, err := initSetupState(readDB)
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatal("expected non-empty setup token on empty users table")
	}
	h := handlerWithDatabasePoolsSetup(writeDB, readDB, "https://example.test", netip.Addr{}, time.UTC, setup)
	request := func(method, path, body, origin string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.50:1234"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	checkNeedsSetup := func(want bool) {
		t.Helper()
		w := request("GET", "/api/setup/status", "", "", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", w.Header().Get("Cache-Control"))
		}
		var status struct {
			NeedsSetup bool `json:"needs_setup"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		if status.NeedsSetup != want {
			t.Fatalf("needs_setup = %v, want %v", status.NeedsSetup, want)
		}
	}

	checkNeedsSetup(true)

	if w := request("POST", "/api/setup", `{}`, "https://evil.test", nil); w.Code != http.StatusForbidden {
		t.Fatalf("wrong origin status = %d, want 403", w.Code)
	}
	if w := request("POST", "/api/setup", `{"token":"wrong-token","username":"admin","password":"long-password-123"}`, "https://example.test", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", w.Code)
	}
	if w := request("POST", "/api/setup", fmt.Sprintf(`{"token":%q,"username":"admin","password":"short"}`, token), "https://example.test", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("short password status = %d, want 400", w.Code)
	}
	checkNeedsSetup(true)

	w := request("POST", "/api/setup", fmt.Sprintf(`{"token":%q,"username":"superadmin","password":"long-password-123"}`, token), "https://example.test", nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("valid setup status = %d %s, want 201", w.Code, w.Body.String())
	}
	checkNeedsSetup(false)

	if w := request("POST", "/api/setup", fmt.Sprintf(`{"token":%q,"username":"other","password":"long-password-123"}`, token), "https://example.test", nil); w.Code != http.StatusConflict {
		t.Fatalf("second setup status = %d, want 409", w.Code)
	}

	loginResp := request("POST", "/api/login", `{"username":"superadmin","password":"long-password-123"}`, "https://example.test", nil)
	if loginResp.Code != http.StatusOK {
		t.Fatalf("login after setup = %d %s", loginResp.Code, loginResp.Body.String())
	}
	var sessionBody struct {
		IsAdmin bool `json:"is_admin"`
	}
	if err := json.Unmarshal(loginResp.Body.Bytes(), &sessionBody); err != nil || !sessionBody.IsAdmin {
		t.Fatalf("expected is_admin=true, got %s (%v)", loginResp.Body.String(), err)
	}
	if w := request("GET", "/api/users", "", "", loginResp.Result().Cookies()); w.Code != http.StatusOK {
		t.Fatalf("GET /api/users = %d, want 200", w.Code)
	}

	_, tokenAfter, err := initSetupState(readDB)
	if err != nil {
		t.Fatal(err)
	}
	if tokenAfter != "" {
		t.Fatalf("expected empty setup token when users exist, got %q", tokenAfter)
	}
}

func TestSetupRateLimitAndCLIBootstrapRace(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	writeDB := &WriteDB{db}
	readDB := &ReadDB{db}
	if err := migrate(writeDB); err != nil {
		t.Fatal(err)
	}
	h := authHandlerWithReadPool(writeDB, readDB, "https://example.test", netip.Addr{}, time.UTC)
	for i := 0; i < 5; i++ {
		r := httptest.NewRequest("POST", "https://example.test/api/setup", strings.NewReader(`{"token":"bad","username":"admin","password":"long-password-123"}`))
		r.RemoteAddr = "192.0.2.99:1234"
		r.Header.Set("Origin", "https://example.test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "https://example.test/api/setup", strings.NewReader(`{"token":"bad","username":"admin","password":"long-password-123"}`))
	r.RemoteAddr = "192.0.2.99:1234"
	r.Header.Set("Origin", "https://example.test")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("rate-limited setup status = %d, want 429", w.Code)
	}

	if err := bootstrap(writeDB, "cliadmin", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	statusReq := httptest.NewRequest("GET", "https://example.test/api/setup/status", nil)
	statusRes := httptest.NewRecorder()
	h.ServeHTTP(statusRes, statusReq)
	if statusRes.Code != http.StatusOK || !strings.Contains(statusRes.Body.String(), `"needs_setup":false`) {
		t.Fatalf("expected needs_setup=false after CLI bootstrap, got %d %s", statusRes.Code, statusRes.Body.String())
	}
}
