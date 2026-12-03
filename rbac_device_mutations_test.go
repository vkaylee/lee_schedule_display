package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDeleteDevice(t *testing.T) {
	cases := []struct {
		name, id, csrf, origin                     string
		admin, manage, revoked, noSession, expired bool
		want                                       int
	}{
		{name: "admin revoked", admin: true, revoked: true, want: 204},
		{name: "admin active", admin: true, want: 409},
		{name: "missing", admin: true, id: "999", want: 404},
		{name: "bad ID", admin: true, id: "bad", want: 400},
		{name: "zero ID", admin: true, id: "0", want: 400},
		{name: "negative ID", admin: true, id: "-1", want: 400},
		{name: "overflow ID", admin: true, id: "9223372036854775808", want: 400},
		{name: "viewer", revoked: true, want: 403},
		{name: "device manager", manage: true, revoked: true, want: 403},
		{name: "wrong CSRF", admin: true, revoked: true, csrf: "wrong", want: 403},
		{name: "missing CSRF", admin: true, revoked: true, csrf: "omit", want: 403},
		{name: "wrong Origin", admin: true, revoked: true, origin: "https://other.test", want: 403},
		{name: "missing session", admin: true, revoked: true, noSession: true, want: 401},
		{name: "expired session", admin: true, revoked: true, expired: true, want: 401},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if err := migrate(&WriteDB{db}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('actor',X'01',X'02',?);`, c.admin); err != nil {
				t.Fatal(err)
			}
			if c.manage {
				if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'devices.manage')"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.Exec(`INSERT INTO devices(name,revoked,display_config,public_id) VALUES('target',?,'{"blocks":[]}','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'); INSERT INTO devices(name,public_id) VALUES('keep','bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb')`, c.revoked); err != nil {
				t.Fatal(err)
			}
			token := strings.Repeat("d", 43)
			expires := time.Now().Add(time.Hour).Unix()
			if c.expired {
				expires = 1
			}
			if _, err := db.Exec("INSERT INTO sessions VALUES(?,1,'csrf',?)", tokenHash(token), expires); err != nil {
				t.Fatal(err)
			}
			h := handlerWithAuth(db, "https://example.test", netip.Addr{})
			id := c.id
			if id == "" {
				id = "1"
			}
			r := httptest.NewRequest("DELETE", "https://example.test/api/devices/"+id, nil)
			origin := c.origin
			if origin == "" {
				origin = "https://example.test"
			}
			r.Header.Set("Origin", origin)
			csrf := c.csrf
			if csrf == "" {
				csrf = "csrf"
			}
			if csrf != "omit" {
				r.Header.Set("X-CSRF-Token", csrf)
			}
			if !c.noSession {
				r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("status=%d want=%d: %s", w.Code, c.want, w.Body.String())
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM devices").Scan(&count); err != nil {
				t.Fatal(err)
			}
			wantCount := 2
			if c.want == 204 {
				wantCount = 1
			}
			if count != wantCount {
				t.Fatalf("device count=%d want=%d", count, wantCount)
			}
			if c.want != 204 {
				var name, config string
				var revoked bool
				if err := db.QueryRow("SELECT name,revoked,display_config FROM devices WHERE id=1").Scan(&name, &revoked, &config); err != nil || name != "target" || revoked != c.revoked || config != `{"blocks":[]}` {
					t.Fatalf("failed delete changed device: %q %v %q: %v", name, revoked, config, err)
				}
			} else {
				w = httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != 404 {
					t.Fatalf("repeated delete=%d", w.Code)
				}
				for _, path := range []string{"/api/devices/1/display", "/api/display/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
					get := httptest.NewRequest("GET", "https://example.test"+path, nil)
					get.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
					w = httptest.NewRecorder()
					h.ServeHTTP(w, get)
					if w.Code != 404 {
						t.Fatalf("old device %s=%d", path, w.Code)
					}
				}
			}
		})
	}
}

func TestDeleteDeviceRechecksStateAndAdmin(t *testing.T) {
	for _, change := range []string{"UPDATE users SET is_admin=0 WHERE id=1", "UPDATE devices SET revoked=0 WHERE id=1", "DELETE FROM sessions"} {
		t.Run(change, func(t *testing.T) {
			db, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if err := migrate(&WriteDB{db}); err != nil {
				t.Fatal(err)
			}
			token := strings.Repeat("r", 43)
			if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1); INSERT INTO devices(name,revoked) VALUES('target',1)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO sessions VALUES(?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			registerDeviceHandlersWithReadPool(mux, &WriteDB{db}, &ReadDB{db}, func(h http.HandlerFunc) http.HandlerFunc { return h }, func(_ http.ResponseWriter, _ *http.Request) (string, string, string, bool) {
				// Commit the competing change after the initial session check, before the mutation transaction.
				if _, err := db.Exec(change); err != nil {
					t.Fatal(err)
				}
				return token, "admin", "csrf", true
			})
			r := httptest.NewRequest("DELETE", "https://example.test/api/devices/1", nil)
			r.Header.Set("X-CSRF-Token", "csrf")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			want := 403
			if strings.Contains(change, "revoked") {
				want = 409
			}
			if strings.Contains(change, "sessions") {
				want = 401
			}
			if w.Code != want {
				t.Fatalf("status=%d want=%d: %s", w.Code, want, w.Body.String())
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM devices WHERE id=1").Scan(&count); err != nil || count != 1 {
				t.Fatalf("device lost: count=%d err=%v", count, err)
			}
		})
	}
}

func TestDeletedDeviceRequestsCannotAffectNewDevices(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1); INSERT INTO devices(name,revoked,public_id) VALUES('old',1,'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("s", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES(?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s=%d want=%d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	request("DELETE", "/api/devices/1", "", 204)
	request("POST", "/api/devices", `{"name":"new"}`, 201)
	var newID int64
	if err := db.QueryRow("SELECT id FROM devices WHERE name='new'").Scan(&newID); err != nil || newID <= 1 {
		t.Fatalf("reused ID %d: %v", newID, err)
	}
	request("POST", "/api/devices/1/display", `{"blocks":[]}`, 404)
	request("PUT", "/api/devices/1/name", `{"name":"wrong"}`, 404)
	request("GET", "/api/display/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "", 404)
	request("POST", "/api/devices/"+strconv.FormatInt(newID, 10)+"/clone", `{"name":"clone"}`, 201)
	var cloneID int64
	if err := db.QueryRow("SELECT id FROM devices WHERE name='clone'").Scan(&cloneID); err != nil || cloneID <= newID {
		t.Fatalf("clone ID=%d: %v", cloneID, err)
	}
	var name, config string
	if err := db.QueryRow("SELECT name,display_config FROM devices WHERE id=?", newID).Scan(&name, &config); err != nil || name != "new" || config != "" {
		t.Fatalf("new device changed: %q %q %v", name, config, err)
	}
}

func TestDeviceManageMutations(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('viewer',X'01',X'02',0); INSERT INTO devices(name,public_id) VALUES('original','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("v", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES(?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body, csrf string) int {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	cases := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/devices", `{"name":"new"}`, 201},
		{"PUT", "/api/devices/1/name", `{"name":"renamed"}`, 204},
		{"PUT", "/api/devices/1/language", `{"language":"en"}`, 204},
		{"POST", "/api/devices/1/revoke", "", 204},
		{"POST", "/api/devices/1/reactivate", "", 204},
	}
	for _, c := range cases {
		if got := request(c.method, c.path, c.body, "csrf"); got != http.StatusForbidden {
			t.Fatalf("%s without permission=%d", c.path, got)
		}
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'devices.manage')"); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := request(c.method, c.path, c.body, "wrong"); got != http.StatusForbidden {
			t.Fatalf("%s wrong csrf=%d", c.path, got)
		}
		if got := request(c.method, c.path, c.body, "csrf"); got != c.want {
			t.Fatalf("%s with permission=%d want=%d", c.path, got, c.want)
		}
	}
	if _, err := db.Exec("DELETE FROM role_permissions WHERE permission='devices.manage'"); err != nil {
		t.Fatal(err)
	}
	if got := request("PUT", "/api/devices/1/name", `{"name":"denied"}`, "csrf"); got != http.StatusForbidden {
		t.Fatalf("revoked=%d", got)
	}
	var name string
	if err := db.QueryRow("SELECT name FROM devices WHERE id=1").Scan(&name); err != nil || name != "renamed" {
		t.Fatalf("name=%q err=%v", name, err)
	}
}
