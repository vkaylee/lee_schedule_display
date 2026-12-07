package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type presenceRoundTrip func(*http.Request) (*http.Response, error)

func (f presenceRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func presenceTestConfig() *presenceConfig {
	return &presenceConfig{URL: "https://source.example/presence/{id}?date={date}", IntervalSeconds: 10, Employees: []presenceEmployee{{ID: "001", Name: "Test employee"}}}
}

func TestPresenceConfigAndURL(t *testing.T) {
	config := presenceTestConfig()
	if !validPresenceConfig(config) {
		t.Fatal("valid config rejected")
	}
	for _, name := range []string{"Nguyễn Văn\nAn", "Nguyễn Văn\r\nAn"} {
		candidate := presenceTestConfig()
		candidate.Employees[0].Name = name
		if !validPresenceConfig(candidate) {
			t.Fatal("multiline employee name rejected")
		}
		data, err := json.Marshal(candidate)
		var decoded presenceConfig
		if err != nil || json.Unmarshal(data, &decoded) != nil || decoded.Employees[0].Name != name {
			t.Fatal("multiline employee name changed in JSON round trip")
		}
	}
	for _, source := range []string{"http://source.example/{id}?date={date}", "http://source.example?id={id}&date={date}", "https://source.example/{id}?date={date}"} {
		candidate := *config
		candidate.URL = source
		if !validPresenceConfig(&candidate) {
			t.Fatalf("valid HTTP/HTTPS config rejected: %s", source)
		}
		u, err := presenceURL(source, "001/a&b", "2026-12-06")
		if err != nil || u.Host != "source.example" || u.Query().Get("date") != "2026-12-06" {
			t.Fatalf("invalid substitution: %v %v", u, err)
		}
	}
	block := displayBlock{Type: "presence", W: 4, H: 3, Presence: config}
	if !validDisplayConfig(displayConfig{Blocks: []displayBlock{block}}) {
		t.Fatal("valid widget rejected")
	}
	for _, template := range []string{
		"ftp://source.example/{id}?date={date}", "https://{id}.example/?date={date}",
		"http://{id}.example/?date={date}", "http://user:pass@source.example/{id}?date={date}",
		"http://127.0.0.1/{id}?date={date}", "http://169.254.169.254/{id}?date={date}",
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
		func(c *presenceConfig) { c.Employees[0].ID = "001\n002" },
		func(c *presenceConfig) { c.Employees[0].ID = "001\r002" },
		func(c *presenceConfig) { c.Employees[0].Name = "Name\x00Other" },
		func(c *presenceConfig) { c.Employees[0].Name = " Name" },
		func(c *presenceConfig) { c.Employees[0].Name = "Name\n" },
		func(c *presenceConfig) { c.Employees[0].Name = strings.Repeat("é", 65) },
		func(c *presenceConfig) { c.Employees[0].Contact = " 0901234567" },
		func(c *presenceConfig) { c.Employees[0].Contact = "0901234567\n123" },
		func(c *presenceConfig) { c.Employees[0].Contact = "0901234567\x00123" },
		func(c *presenceConfig) { c.Employees[0].Contact = strings.Repeat("é", 65) },
		func(c *presenceConfig) { c.IntervalSeconds = 9 },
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

func TestPresenceSourcePin(t *testing.T) {
	for _, raw := range []string{
		"source.example:80=192.168.50.11/32", "source.example:80=192.168.50.11,192.168.50.12",
		"source.example=192.168.50.11", "http://source.example:80=192.168.50.11",
		"source.example:0=192.168.50.11", "source.example:65536=192.168.50.11",
		"source.example:080=192.168.50.11", "source.example:80=127.0.0.1",
		"source.example:80=169.254.169.254", "source.example:80=8.8.8.8",
		"source.example:80=::ffff:192.168.50.11", "source.example:80=fc00::1",
		"192.168.50.11:80=192.168.50.11", "source.example\n:80=192.168.50.11",
		"*:80=192.168.50.11", "source.example:80=192.168.50.11=other",
	} {
		if _, _, err := presenceSourcePin(raw); err == nil {
			t.Errorf("accepted invalid source pin %q", raw)
		}
	}
	t.Setenv("PRESENCE_SOURCE_PIN", "")
	if pinned, err := presencePinnedAddress("source.example:80"); err != nil || pinned != "" {
		t.Fatalf("pin enabled by default: %q %v", pinned, err)
	}
	t.Setenv("PRESENCE_SOURCE_PIN", "SOURCE.example:80=192.168.50.11")
	for _, address := range []string{"source.example:80", "SOURCE.EXAMPLE:80"} {
		if pinned, err := presencePinnedAddress(address); err != nil || pinned != "192.168.50.11:80" {
			t.Fatalf("exact hostname/port not pinned: %q %v", pinned, err)
		}
	}
	for _, address := range []string{"source.example:443", "other.example:80", "sub.source.example:80", "source.example.attacker:80", "source.example.:80", "192.168.50.11:80", "127.0.0.1:80", "169.254.169.254:80"} {
		if pinned, err := presencePinnedAddress(address); err != nil || pinned != "" {
			t.Errorf("pin escaped hostname/port scope for %q: %q %v", address, pinned, err)
		}
	}
	for _, host := range []string{"127.0.0.1", "169.254.169.254", "192.168.50.12", "192.168.50.11"} {
		if conn, err := dialPresence(context.Background(), "tcp", host+":80"); err == nil {
			_ = conn.Close()
			t.Errorf("pin allowed direct blocked IP %s", host)
		}
	}
	t.Setenv("PRESENCE_SOURCE_PIN", "bad")
	if _, err := presencePinnedAddress("source.example:80"); err == nil {
		t.Fatal("invalid configuration did not fail closed")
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
			for _, scheme := range []string{"https", "http"} {
				template := strings.Replace(presenceTestConfig().URL, "https:", scheme+":", 1)
				present, err := fetchPresence(context.Background(), client, template, "001", "2026-12-06", zone, "")
				if (err == nil) != tc.ok || err == nil && present != tc.present {
					t.Fatalf("%s present=%v err=%v", scheme, present, err)
				}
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
	retained := cache.snapshot(config, now).Employees["001"]
	if retained.Present == nil || !*retained.Present || retained.Stale || calls.Load() != 1 {
		t.Fatal("confirmed presence was polled again or expired")
	}
	otherInterval := *config
	otherInterval.IntervalSeconds = 30
	cache.snapshot(&otherInterval, now.Add(30*time.Second))
	waitPresenceRefresh(t, cache)
	if calls.Load() != 1 {
		t.Fatal("same-day presence not shared across intervals")
	}
	tomorrow := cache.snapshot(config, now.AddDate(0, 0, 1)).Employees["001"]
	if tomorrow.Present != nil {
		t.Fatal("yesterday presence leaked")
	}
	waitPresenceRefresh(t, cache)
}

func TestPresenceRetriesAbsentAndFailedEmployees(t *testing.T) {
	cache := newPresenceCache(time.UTC)
	now := time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC)
	var calls atomic.Int32
	var fail atomic.Bool
	cache.client = &http.Client{Transport: presenceRoundTrip(func(_ *http.Request) (*http.Response, error) {
		calls.Add(1)
		code := 200
		if fail.Load() {
			code = 503
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"times":[]}`))}, nil
	})}
	config := presenceTestConfig()
	cache.snapshot(config, now)
	waitPresenceRefresh(t, cache)
	cache.snapshot(config, now.Add(9*time.Second))
	if calls.Load() != 1 {
		t.Fatal("absence polled before ten seconds")
	}
	fail.Store(true)
	cache.snapshot(config, now.Add(10*time.Second))
	waitPresenceRefresh(t, cache)
	status := cache.snapshot(config, now).Employees["001"]
	if calls.Load() != 2 || status.Present == nil || *status.Present || !status.Stale {
		t.Fatal("failed refresh lost previous absence or was not retried")
	}
	cache.mu.Lock()
	for _, entry := range cache.entries {
		entry.next = time.Time{}
	}
	cache.mu.Unlock()
	cache.snapshot(config, now)
	waitPresenceRefresh(t, cache)
	if calls.Load() != 3 {
		t.Fatal("failed employee not retried")
	}
	config.Employees = append(config.Employees, presenceEmployee{ID: "new", Name: "New employee"})
	cache.snapshot(config, now)
	waitPresenceRefresh(t, cache)
	if calls.Load() != 4 {
		t.Fatal("new employee was not fetched")
	}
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
	privateDraft := presenceTestConfig()
	privateDraft.URL = "http://127.0.0.1/{id}?date={date}"
	privateBody, _ := json.Marshal(privateDraft)
	if w := request("POST", "/api/devices/1/presence/test", string(privateBody), true); w.Code != 200 || !strings.Contains(w.Body.String(), "source_private") {
		t.Fatalf("diagnostic route %d %s", w.Code, w.Body.String())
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
	t.Setenv("PRESENCE_TOKEN_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	withToken := strings.Replace(string(payload), `"intervalSeconds":10`, `"intervalSeconds":10,"bearerToken":"synthetic-token=="`, 1)
	if w := request("POST", "/api/devices/1/display", withToken, true); w.Code != 204 {
		t.Fatalf("save token %d %s", w.Code, w.Body.String())
	}
	var sealed string
	var stored string
	if err := db.QueryRow("SELECT json_extract(display_config,'$.blocks[0].presence.encryptedBearerToken') FROM devices WHERE id=1").Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sealed), "synthetic-token") {
		t.Fatal("credential stored unencrypted")
	}
	if err := db.QueryRow("SELECT display_config FROM devices WHERE id=1").Scan(&stored); err != nil || strings.Contains(stored, "bearerToken") || strings.Contains(stored, "synthetic-token") {
		t.Fatal("credential leaked into layout")
	}
	if w := request("GET", "/api/devices/1/display", "", true); w.Code != 200 || !strings.Contains(w.Body.String(), `"hasBearerToken":true`) || strings.Contains(w.Body.String(), "synthetic-token") || strings.Contains(w.Body.String(), `"bearerToken"`) || strings.Contains(w.Body.String(), "encryptedBearerToken") {
		t.Fatalf("credential readback: %d %s", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/display/0123456789abcdef0123456789abcdef", "", false); w.Code != 200 || strings.Contains(w.Body.String(), "Bearer") || strings.Contains(w.Body.String(), "synthetic-token") {
		t.Fatalf("public credential leak: %d %s", w.Code, w.Body.String())
	}
	for _, changed := range []string{
		strings.Replace(string(payload), "source.example", "other.example", 1),
		strings.Replace(withToken, "synthetic-token==", `bad\r\nHeader`, 1),
		strings.Replace(string(payload), `"intervalSeconds":10`, `"intervalSeconds":10,"encryptedBearerToken":"00"`, 1),
	} {
		if w := request("POST", "/api/devices/1/display", changed, true); w.Code != 400 {
			t.Fatalf("unsafe credential change %d %s", w.Code, w.Body.String())
		}
	}
	if w := request("POST", "/api/devices/1/display", string(payload), true); w.Code != 204 {
		t.Fatal("omitted token not preserved")
	}
	var retained string
	if err := db.QueryRow("SELECT json_extract(display_config,'$.blocks[0].presence.encryptedBearerToken') FROM devices WHERE id=1").Scan(&retained); err != nil || string(retained) != string(sealed) {
		t.Fatal("omitted token changed")
	}
	t.Setenv("PRESENCE_TOKEN_KEY", "")
	if w := request("POST", "/api/devices/1/display", withToken, true); w.Code != 503 {
		t.Fatalf("missing key %d", w.Code)
	}
	t.Setenv("PRESENCE_TOKEN_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	_, err = db.Exec(`INSERT INTO roles(name) VALUES('display-editor'); INSERT INTO role_permissions(role_id,permission) SELECT id,'displays.manage' FROM roles WHERE name='display-editor'; DELETE FROM user_roles WHERE user_id=1; INSERT INTO user_roles(user_id,role_id) SELECT 1,id FROM roles WHERE name='display-editor'; UPDATE users SET is_admin=0 WHERE id=1;`)
	if err != nil {
		t.Fatal(err)
	}
	if w := request("POST", "/api/devices/1/display", string(payload), true); w.Code != 204 {
		t.Fatalf("unchanged source should save: %d %s", w.Code, w.Body.String())
	}
	if _, err := db.Exec("INSERT INTO role_permissions(role_id,permission) SELECT id,'devices.manage' FROM roles WHERE name='display-editor'"); err != nil {
		t.Fatal(err)
	}
	if w := request("POST", "/api/devices/1/clone", `{"name":"Denied clone"}`, true); w.Code != 403 {
		t.Fatalf("nonadmin cloned presence %d %s", w.Code, w.Body.String())
	}
	for _, body := range []string{withToken, strings.Replace(withToken, "synthetic-token==", "", 1)} {
		if w := request("POST", "/api/devices/1/display", body, true); w.Code != 403 {
			t.Fatalf("nonadmin changed credential %d", w.Code)
		}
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
		strings.Replace(string(payload), `"intervalSeconds":10`, `"intervalSeconds":30`, 1),
		strings.Replace(string(payload), `"employees":[]`, `"employees":[{"id":"001","name":"Employee"}]`, 1),
		`{"blocks":[]}`,
	} {
		if w := request("POST", "/api/devices/1/display", changed, true); w.Code != 403 {
			t.Fatalf("nonadmin changed presence config: %d %s", w.Code, w.Body.String())
		}
	}
	if _, err := db.Exec("UPDATE users SET is_admin=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	cloned := request("POST", "/api/devices/1/clone", `{"name":"Allowed clone"}`, true)
	if cloned.Code != 201 {
		t.Fatalf("admin clone %d %s", cloned.Code, cloned.Body.String())
	}
	var clone struct {
		ID       int64  `json:"id"`
		PublicID string `json:"public_id"`
	}
	if err := json.Unmarshal(cloned.Body.Bytes(), &clone); err != nil {
		t.Fatal(err)
	}
	var cloneSealed string
	if err := db.QueryRow("SELECT json_extract(display_config,'$.blocks[0].presence.encryptedBearerToken') FROM devices WHERE id=?", clone.ID).Scan(&cloneSealed); err != nil {
		t.Fatal(err)
	}
	cloneBytes, _ := hex.DecodeString(cloneSealed)
	if token, err := openPresenceToken(clone.ID, presenceTestConfig().URL, cloneBytes); err != nil || token != "synthetic-token==" {
		t.Fatal("clone lost credential")
	}
	missingConfig := displayConfig{Blocks: []displayBlock{{Type: "presence", W: 4, H: 3, Presence: presenceTestConfig()}}}
	missingConfig.Blocks[0].Presence.HasBearerToken = true
	missingPayload, _ := json.Marshal(missingConfig)
	if _, err := db.Exec("UPDATE devices SET display_config=? WHERE id=?", string(missingPayload), clone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if w := request("POST", "/api/devices/"+strconv.FormatInt(clone.ID, 10)+"/display", string(missingPayload), true); w.Code != 204 {
		t.Fatalf("unchanged missing credential save %d %s", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/devices/"+strconv.FormatInt(clone.ID, 10)+"/display", "", true); !strings.Contains(w.Body.String(), `"hasBearerToken":true`) {
		t.Fatal("save erased required credential marker")
	}
	if w := request("GET", "/api/display/"+clone.PublicID, "", false); w.Code != 200 || strings.Contains(w.Body.String(), "Bearer") || !strings.Contains(w.Body.String(), `"employees":{}`) {
		t.Fatal("missing credential public failure")
	}
	if _, err := db.Exec("UPDATE users SET is_admin=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	// Missing credential on an authenticated config must fail closed, not become no-auth.
	if w := request("POST", "/api/devices/"+strconv.FormatInt(clone.ID, 10)+"/clone", `{"name":"Missing credential clone"}`, true); w.Code != 503 {
		t.Fatalf("missing credential clone %d", w.Code)
	}
	var upgrade displayConfig
	if err := json.Unmarshal(payload, &upgrade); err != nil {
		t.Fatal(err)
	}
	upgrade.Version = 2
	upgradePayload, _ := json.Marshal(upgrade)
	if w := request("POST", "/api/devices/1/display", string(upgradePayload), true); w.Code != 204 {
		t.Fatalf("v2 upgrade %d %s", w.Code, w.Body.String())
	}
	var backup string
	if err := db.QueryRow("SELECT display_config FROM display_config_backups WHERE device_id=1").Scan(&backup); err != nil || strings.Contains(backup, "encryptedBearerToken") || strings.Contains(backup, "synthetic-token") {
		t.Fatal("layout backup retained credential")
	}
	clearToken := strings.Replace(string(upgradePayload), `"intervalSeconds":10`, `"intervalSeconds":10,"bearerToken":""`, 1)
	if w := request("POST", "/api/devices/1/display", clearToken, true); w.Code != 204 {
		t.Fatalf("clear token %d %s", w.Code, w.Body.String())
	}
	var credentialCount int
	if err := db.QueryRow("SELECT count(*) FROM devices WHERE id=1 AND json_extract(display_config,'$.blocks[0].presence.encryptedBearerToken') IS NOT NULL").Scan(&credentialCount); err != nil || credentialCount != 0 {
		t.Fatal("clear left stored credential")
	}
	if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='presence_credentials'").Scan(&credentialCount); err != nil || credentialCount != 0 {
		t.Fatal("separate credential table still exists")
	}
	if _, err := db.Exec("UPDATE devices SET revoked=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/api/display/0123456789abcdef0123456789abcdef", "", false); w.Code != 404 {
		t.Fatalf("revoked display accessible: %d", w.Code)
	}
}

func TestPresenceBearerTransportAndCache(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		var calls atomic.Int32
		cache := newPresenceCache(time.UTC)
		cache.client = &http.Client{Transport: presenceRoundTrip(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			if (r.Header.Get("Authorization") != "Bearer synthetic-token==" && r.Header.Get("Authorization") != "Bearer rotated-token") || r.URL.Scheme != scheme {
				t.Error("missing or incorrect authorization")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"times":["2026-12-06T08:00:00Z"]}`))}, nil
		})}
		config := presenceTestConfig()
		config.URL = strings.Replace(config.URL, "https:", scheme+":", 1)
		config.sourceToken = "synthetic-token=="
		now := time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC)
		cache.snapshot(config, now)
		waitPresenceRefresh(t, cache)
		config.sourceToken = "rotated-token"
		if status := cache.snapshot(config, now).Employees["001"]; status.Present != nil {
			t.Fatal("cache reused result from old credential")
		}
		// Change transport only after the prior request completed.
		waitPresenceRefresh(t, cache)
		if calls.Load() != 2 {
			t.Fatal("rotation did not refetch")
		}
	}
}

func TestPresenceCredentialEncryption(t *testing.T) {
	t.Setenv("PRESENCE_TOKEN_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	source := presenceTestConfig().URL
	sealed, err := sealPresenceToken(1, source, "synthetic-token==")
	if err != nil {
		t.Fatal(err)
	}
	token, err := openPresenceToken(1, source, sealed)
	if err != nil || token != "synthetic-token==" {
		t.Fatal("credential roundtrip failed")
	}
	for _, binding := range []struct {
		id     int64
		source string
	}{{2, source}, {1, source + "&other=1"}} {
		if _, err := openPresenceToken(binding.id, binding.source, sealed); err == nil {
			t.Fatal("credential binding bypass")
		}
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := openPresenceToken(1, source, sealed); err == nil {
		t.Fatal("tampering accepted")
	}
	for _, value := range []string{"=", "a b", "a\r\nX-Test:yes", "a=b", strings.Repeat("a", 4097)} {
		if validPresenceToken(value) {
			t.Fatal("invalid token accepted")
		}
	}
	for _, value := range []string{"", "abc._~+/-==", strings.Repeat("a", 4096)} {
		if !validPresenceToken(value) {
			t.Fatal("valid token rejected")
		}
	}
	t.Setenv("PRESENCE_TOKEN_KEY", "")
	if _, err := sealPresenceToken(1, source, "synthetic"); err == nil {
		t.Fatal("missing key accepted")
	}
}
