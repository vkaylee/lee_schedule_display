package main

import (
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPresenceDiagnostics(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	sessionToken := strings.Repeat("a", 43)
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1); INSERT INTO devices(name,public_id) VALUES('diagnostic','0123456789abcdef0123456789abcdef')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'csrf',?)", tokenHash(sessionToken), time.Now().Unix()+3600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PRESENCE_TOKEN_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	saved := presenceTestConfig()
	saved.HasBearerToken = true
	sealed, err := sealPresenceToken(1, saved.URL, "stored-token")
	if err != nil {
		t.Fatal(err)
	}
	saved.EncryptedBearerToken = hex.EncodeToString(sealed)
	stored, _ := json.Marshal(displayConfig{Blocks: []displayBlock{{Type: "presence", W: 4, H: 3, Presence: saved}}})
	if _, err := db.Exec("UPDATE devices SET display_config=? WHERE id=1", string(stored)); err != nil {
		t.Fatal(err)
	}
	cache := newPresenceCache(time.UTC)
	var calls atomic.Int32
	var wantedToken = "stored-token"
	var body = `{"times":[]}`
	var status = 200
	var transportError error
	cache.client = &http.Client{Transport: presenceRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+wantedToken && wantedToken != "" || wantedToken == "" && r.Header.Get("Authorization") != "" {
			t.Error("wrong test credential")
		}
		if transportError != nil {
			return nil, transportError
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	mux := http.NewServeMux()
	registerPresenceTestHandler(mux, &ReadDB{db}, func(f http.HandlerFunc) http.HandlerFunc { return f }, func(w http.ResponseWriter, r *http.Request) (string, string, string, bool) {
		if r.Header.Get("X-Test-Anonymous") == "yes" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return "", "", "", false
		}
		return sessionToken, "admin", "csrf", true
	}, cache)
	request := func(config *presenceConfig, csrf string, anonymous bool) *httptest.ResponseRecorder {
		payload, _ := json.Marshal(config)
		r := httptest.NewRequest("POST", "/api/devices/1/presence/test", strings.NewReader(string(payload)))
		r.Header.Set("X-CSRF-Token", csrf)
		if anonymous {
			r.Header.Set("X-Test-Anonymous", "yes")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	draft := presenceTestConfig()
	check := func(code string) {
		t.Helper()
		w := request(draft, "csrf", false)
		if w.Code != 200 {
			t.Fatalf("test status %d: %s", w.Code, w.Body.String())
		}
		var result struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error"`
			EmployeeID string `json:"employeeId"`
			Date       string `json:"date"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Error != code || result.OK != (code == "") || result.EmployeeID != "001" || result.Date != time.Now().UTC().Format("2006-01-02") {
			t.Fatalf("wrong result %s", w.Body.String())
		}
		if strings.Contains(w.Body.String(), "token") || strings.Contains(w.Body.String(), "source.example") {
			t.Fatal("diagnostic leaked secret/source")
		}
	}
	check("")
	status = 401
	check("source_http_401")
	status = 200
	body = `{"times":null}`
	check("source_times")
	body = `{"times":[]}`
	transportError = presenceSourceError("source_private")
	check("source_private")
	transportError = &net.DNSError{IsTimeout: true}
	check("source_timeout")
	transportError = nil
	body = `{"times":["2000-01-01T08:00:00Z"]}`
	check("source_timestamp")
	body = `{"times":[]}`
	newToken := "draft-token"
	draft.BearerToken = &newToken
	wantedToken = newToken
	check("")
	empty := ""
	draft.BearerToken = &empty
	wantedToken = ""
	check("")
	for range cap(cache.requests) {
		cache.requests <- struct{}{}
	}
	if w := request(draft, "csrf", false); w.Code != 429 {
		t.Fatalf("busy test %d", w.Code)
	}
	for range cap(cache.requests) {
		<-cache.requests
	}
	draft.BearerToken = nil
	draft.URL = "http://other.example/{id}?date={date}"
	check("credential_url_changed")
	draft.URL = "http://127.0.0.1/{id}?date={date}"
	check("source_private")
	draft = presenceTestConfig()
	t.Setenv("PRESENCE_TOKEN_KEY", "")
	check("credential_unavailable")
	for _, tc := range []struct {
		csrf      string
		anonymous bool
		code      int
	}{{"wrong", false, 403}, {"csrf", true, 401}} {
		if w := request(draft, tc.csrf, tc.anonymous); w.Code != tc.code {
			t.Fatalf("access %d", w.Code)
		}
	}
	if _, err := db.Exec("UPDATE users SET is_admin=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	before := calls.Load()
	if w := request(draft, "csrf", false); w.Code != 403 {
		t.Fatal("nonadmin test allowed")
	}
	if calls.Load() != before {
		t.Fatal("unauthorized outbound call")
	}
	var after string
	if err := db.QueryRow("SELECT display_config FROM devices WHERE id=1").Scan(&after); err != nil || after != string(stored) {
		t.Fatal("test changed layout")
	}
	if len(cache.entries) != 0 {
		t.Fatal("test changed cache")
	}
}
