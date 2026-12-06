package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type presenceRoundTrip func(*http.Request) (*http.Response, error)

func (f presenceRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func presenceTestConfig() *presenceConfig {
	return &presenceConfig{URL: "https://source.example/presence/{id}?date={date}", IntervalSeconds: 60, Employees: []presenceEmployee{{ID: "001", Name: "Test employee"}}}
}

func TestPresenceConfigAndURL(t *testing.T) {
	config := presenceTestConfig()
	if !validPresenceConfig(config) {
		t.Fatal("valid config rejected")
	}
	block := displayBlock{Type: "presence", W: 4, H: 3, Presence: config}
	if !validDisplayConfig(displayConfig{Blocks: []displayBlock{block}}) {
		t.Fatal("valid widget rejected")
	}
	for _, template := range []string{
		"http://source.example/{id}?date={date}", "https://{id}.example/?date={date}",
		"https://source.example/{id}", "https://user:pass@source.example/{id}?date={date}",
		"https://127.0.0.1/{id}?date={date}", "https://[::1]/{id}?date={date}",
		"https://source.example/{id}?date={date}#fragment", "https://source.example/{bad}/{id}?date={date}",
	} {
		if _, err := presenceURL(template, "001", "2026-12-06"); err == nil {
			t.Errorf("accepted URL %s", template)
		}
	}
	for _, mutate := range []func(*presenceConfig){
		func(c *presenceConfig) { c.Employees = nil },
		func(c *presenceConfig) { c.Employees = append(c.Employees, c.Employees[0]) },
		func(c *presenceConfig) { c.Employees[0].ID = " " },
		func(c *presenceConfig) { c.IntervalSeconds = 29 },
		func(c *presenceConfig) { c.IntervalSeconds = 3601 },
	} {
		candidate := presenceTestConfig()
		mutate(candidate)
		if validPresenceConfig(candidate) {
			t.Fatalf("accepted invalid config %+v", candidate)
		}
	}
	u, err := presenceURL("https://source.example/{id}?id={id}&date={date}", "001/a?b&c#d", "2026-12-06")
	if err != nil || u.Query().Get("id") != "001/a?b&c#d" || len(u.Query()) != 2 || u.Host != "source.example" || !strings.Contains(u.EscapedPath(), "%2F") {
		t.Fatalf("unsafe escaping: %v %v", u, err)
	}
	if escaped, err := presenceURL("https://source.example/{id}?date={date}", "A{B}", "2026-12-06"); err != nil || escaped.Path != "/A{B}" {
		t.Fatalf("brace ID rejected: %v %v", escaped, err)
	}
	for _, raw := range []string{"0.1.2.3", "127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.2", "169.254.169.254", "100.64.0.1", "192.0.2.1", "198.18.0.1", "224.0.0.1", "240.0.0.1", "::1", "::ffff:127.0.0.1", "fc00::1", "fe80::1", "64:ff9b::a00:1", "2001:db8::1", "2002:a00:1::1"} {
		if publicPresenceIP(netip.MustParseAddr(raw)) {
			t.Errorf("accepted nonpublic address %s", raw)
		}
	}
	for _, raw := range []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111"} {
		if !publicPresenceIP(netip.MustParseAddr(raw)) {
			t.Errorf("rejected public address %s", raw)
		}
	}
	if conn, err := dialPresence(context.Background(), "tcp", "127.0.0.1:443"); err == nil {
		_ = conn.Close()
		t.Fatal("dial allowed loopback")
	}
	client := newPresenceClient()
	if client.Transport.(*http.Transport).Proxy != nil || client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("proxy or redirects enabled")
	}
}

func TestPresenceSourceContract(t *testing.T) {
	zone := time.FixedZone("test", 7*3600)
	for _, tc := range []struct {
		body    string
		code    int
		present bool
		ok      bool
	}{
		{`{"times":[]}`, 200, false, true},
		{`{"times":["2026-12-06T08:00:00+07:00"]}`, 200, true, true},
		{`{"times":["2026-12-05T18:00:00Z"]}`, 200, true, true},
		{`{}`, 200, false, false}, {`{"times":null}`, 200, false, false},
		{`{"times":[null]}`, 200, false, false}, {`{"times":{}}`, 200, false, false},
		{`{"times":["08:00:00"]}`, 200, false, false},
		{`{"times":["2026-12-05T08:00:00+07:00"]}`, 200, false, false},
		{`{"times":[]} {}`, 200, false, false},
		{strings.Repeat(" ", 65537), 200, false, false},
		{`{"times":[]}`, 500, false, false}, {`{"times":[]}`, 302, false, false},
	} {
		t.Run(tc.body[:min(len(tc.body), 60)], func(t *testing.T) {
			client := &http.Client{Transport: presenceRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.Header.Get("Accept") != "application/json" || r.URL.Query().Get("date") != "2026-12-06" {
					t.Error("wrong request contract")
				}
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}
			present, err := fetchPresence(context.Background(), client, presenceTestConfig().URL, "001", "2026-12-06", zone)
			if (err == nil) != tc.ok || err == nil && present != tc.present {
				t.Fatalf("present=%v err=%v", present, err)
			}
		})
	}
}

func waitPresenceRefresh(t *testing.T, c *presenceCache) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		busy := false
		for _, entry := range c.entries {
			busy = busy || entry.busy
		}
		c.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("refresh did not complete")
}

func TestPresenceCache(t *testing.T) {
	zone := time.FixedZone("test", 7*3600)
	cache := newPresenceCache(zone)
	now := time.Date(2026, 12, 6, 8, 0, 0, 0, zone)
	cache.now = func() time.Time { return now }
	var calls atomic.Int32
	var failed atomic.Bool
	gate := make(chan struct{})
	cache.client = &http.Client{Transport: presenceRoundTrip(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		<-gate
		code := 200
		if failed.Load() {
			code = 503
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"times":["2026-12-06T08:00:00+07:00"]}`))}, nil
	})}
	config := presenceTestConfig()
	initial := cache.snapshot(config, now)
	if initial.Employees["001"].Present != nil {
		t.Fatal("cold cache reported absence")
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() { defer wg.Done(); cache.snapshot(config, now) }()
	}
	wg.Wait()
	close(gate)
	waitPresenceRefresh(t, cache)
	if calls.Load() != 1 {
		t.Fatalf("duplicate requests: %d", calls.Load())
	}
	fresh := cache.snapshot(config, now)
	if fresh.Employees["001"].Present == nil || !*fresh.Employees["001"].Present || fresh.Employees["001"].Stale {
		t.Fatal("missing fresh presence")
	}
	failed.Store(true)
	cache.mu.Lock()
	for _, entry := range cache.entries {
		entry.next = time.Time{}
	}
	cache.mu.Unlock()
	cache.snapshot(config, now)
	waitPresenceRefresh(t, cache)
	stale := cache.snapshot(config, now).Employees["001"]
	if stale.Present == nil || !*stale.Present || !stale.Stale {
		t.Fatal("failure erased same-day result")
	}
	tomorrow := cache.snapshot(config, now.AddDate(0, 0, 1)).Employees["001"]
	if tomorrow.Present != nil {
		t.Fatal("yesterday presence leaked")
	}
	waitPresenceRefresh(t, cache)
}

func TestPresenceCacheEvictsActiveEntries(t *testing.T) {
	cache := newPresenceCache(time.UTC)
	now := time.Now()
	for i := range 4096 {
		var key [32]byte
		key[0], key[1] = byte(i), byte(i>>8)
		cache.entries[key] = &presenceCacheEntry{lastUsed: now, next: now.Add(time.Minute)}
	}
	var calls atomic.Int32
	cache.client = &http.Client{Transport: presenceRoundTrip(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"times":[]}`))}, nil
	})}
	cache.snapshot(presenceTestConfig(), now)
	waitPresenceRefresh(t, cache)
	if calls.Load() != 1 || len(cache.entries) != 4096 {
		t.Fatalf("new roster starved or cache unbounded: calls=%d entries=%d", calls.Load(), len(cache.entries))
	}
}

func TestPresenceDisplayAPI(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 43)
	_, err = db.Exec(`INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02'); INSERT INTO devices(name,public_id) VALUES('panel','0123456789abcdef0123456789abcdef');`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'csrf',?)`, tokenHash(token), time.Now().Unix()+3600)
	if err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		if auth {
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	config := displayConfig{Blocks: []displayBlock{{Type: "presence", W: 4, H: 3, Presence: presenceTestConfig()}}}
	// Empty roster avoids any outbound network requests in API tests.
	config.Blocks[0].Presence.Employees = []presenceEmployee{}
	payload, _ := json.Marshal(config)
	if w := request("POST", "/api/devices/1/display", string(payload), true); w.Code != 204 {
		t.Fatalf("save %d %s", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/devices/1/display", "", true); w.Code != 200 || !strings.Contains(w.Body.String(), "source.example") {
		t.Fatalf("editor roundtrip %d %s", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/display/0123456789abcdef0123456789abcdef", "", false); w.Code != 200 || strings.Contains(w.Body.String(), "source.example") || strings.Contains(w.Body.String(), `"url"`) || !strings.Contains(w.Body.String(), `"presence"`) {
		t.Fatalf("public redaction %d %s", w.Code, w.Body.String())
	}
	_, err = db.Exec(`INSERT INTO roles(name) VALUES('display-editor'); INSERT INTO role_permissions(role_id,permission) SELECT id,'displays.manage' FROM roles WHERE name='display-editor'; DELETE FROM user_roles WHERE user_id=1; INSERT INTO user_roles(user_id,role_id) SELECT 1,id FROM roles WHERE name='display-editor'; UPDATE users SET is_admin=0 WHERE id=1;`)
	if err != nil {
		t.Fatal(err)
	}
	if w := request("POST", "/api/devices/1/display", string(payload), true); w.Code != 204 {
		t.Fatalf("unchanged source should save: %d %s", w.Code, w.Body.String())
	}
	changed := strings.Replace(string(payload), "source.example", "other.example", 1)
	if w := request("POST", "/api/devices/1/display", changed, true); w.Code != 403 {
		t.Fatalf("nonadmin changed source %d %s", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/devices/1/display", "", true); strings.Contains(w.Body.String(), "other.example") {
		t.Fatal("forbidden mutation persisted")
	}
	if w := request("POST", "/api/devices/1/display", string(payload), false); w.Code != 401 {
		t.Fatalf("anonymous write %d", w.Code)
	}
	for _, changed := range []string{
		strings.Replace(string(payload), `"intervalSeconds":60`, `"intervalSeconds":30`, 1),
		strings.Replace(string(payload), `"employees":[]`, `"employees":[{"id":"001","name":"Employee"}]`, 1),
		`{"blocks":[]}`,
	} {
		if w := request("POST", "/api/devices/1/display", changed, true); w.Code != 403 {
			t.Fatalf("nonadmin changed presence config: %d %s", w.Code, w.Body.String())
		}
	}
	if _, err := db.Exec("UPDATE devices SET revoked=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/api/display/0123456789abcdef0123456789abcdef", "", false); w.Code != 404 {
		t.Fatalf("revoked display accessible: %d", w.Code)
	}
}
