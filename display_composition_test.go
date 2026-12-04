package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDisplayCompositionAPI(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 43)
	publicID := strings.Repeat("b", 32)
	_, err = db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1); INSERT INTO rooms(name,active) VALUES('active',1),('inactive',0)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO devices(name,public_id,display_config) VALUES('device',?, '{"blocks":[]}')`, publicID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'csrf',?)`, tokenHash(token), time.Now().Unix()+3600)
	if err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	invalid := `{"version":2,"blocks":[{"type":"container","id":"layer_a","x":0,"y":0,"w":4,"h":4,"cols":4,"rows":4,"children":[{"type":"room","id":"room","roomId":2,"x":0,"y":0,"w":1,"h":1}]}]}`
	valid := strings.Replace(invalid, `"roomId":2`, `"roomId":1`, 1)
	if w := request("POST", "/api/devices/1/display", invalid); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM display_config_backups").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	for _, raw := range []string{valid, valid} {
		if w := request("POST", "/api/devices/1/display", raw); w.Code != 204 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	var backup string
	if err := db.QueryRow("SELECT display_config FROM display_config_backups WHERE device_id=1").Scan(&backup); err != nil || backup != `{"blocks":[]}` {
		t.Fatal(backup, err)
	}
	if w := request("POST", "/api/devices/1/display", `{"blocks":[]}`); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("GET", "/api/display/"+publicID, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"room":"active"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := db.Exec("UPDATE rooms SET active=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if w := request("POST", "/api/devices/1/display", valid); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/api/devices/1/clone", `{"name":"clone"}`); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var cloneRaw string
	if err := db.QueryRow("SELECT display_config FROM devices WHERE name='clone'").Scan(&cloneRaw); err != nil {
		t.Fatal(err)
	}
	clone, err := readDisplayConfig(cloneRaw)
	if err != nil || clone.Blocks[0].Children[0].RoomID != 0 {
		t.Fatal(cloneRaw, err)
	}
	if _, err := db.Exec("DELETE FROM devices WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM display_config_backups").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestDisplayCompositionSharedFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/widget-composition.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Valid   []json.RawMessage `json:"valid"`
		Invalid []json.RawMessage `json:"invalid"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, group := range []struct {
		values []json.RawMessage
		valid  bool
	}{{fixture.Valid, true}, {fixture.Invalid, false}} {
		for _, value := range group.values {
			var c displayConfig
			err := json.Unmarshal(value, &c)
			if got := err == nil && validDisplayConfig(c); got != group.valid {
				t.Errorf("valid=%v want=%v: %s", got, group.valid, value)
			}
		}
	}
}

func TestDisplayCompositionStatePartsRoundTrip(t *testing.T) {
	raw := `{"version":2,"blocks":[{"type":"container","id":"layer_a","x":0,"y":0,"w":4,"h":4,"cols":4,"rows":4,"children":[{"type":"status","id":"status","x":0,"y":0,"w":1,"h":1,"stateParts":{"busy":{"visibility":{"title":false},"partStyles":{"title":{"textColor":"#123456"}}}}}]}]}`
	config, err := readDisplayConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip displayConfig
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	state := roundTrip.Blocks[0].Children[0].StateParts["busy"]
	if state.Visibility["title"] == nil || *state.Visibility["title"] || state.PartStyles["title"].TextColor != "#123456" {
		t.Fatalf("state parts lost: %s", encoded)
	}
}

func TestDisplayCompositionValidation(t *testing.T) {
	cases := []struct {
		raw   string
		valid bool
	}{
		{`{"version":2,"blocks":[{"type":"container","id":"layer_a","x":0,"y":0,"w":4,"h":4,"cols":4,"rows":4,"children":[]}]}`, true},
		{`{"version":1,"blocks":[{"type":"container","id":"layer_a","x":0,"y":0,"w":4,"h":4,"cols":4,"rows":4,"children":[]}]}`, false},
		{`{"version":3,"blocks":[]}`, false},
		{`{"version":0,"blocks":[]}`, false},
		{`{"version":null,"blocks":[]}`, false},
		{`{"version":2,"blocks":[],"unknown":true}`, false},
		{`{"version":2,"blocks":[{"type":"clock","x":0,"y":0,"w":1,"h":1,"children":[]}]}`, false},
		{`{"version":2,"blocks":[{"type":"container","id":"layer_a","x":0,"y":0,"w":4,"h":4,"cols":4,"rows":4}]}`, false},
		{`{"version":2,"blocks":[{"type":"container","id":"layer_a","x":0,"y":0,"w":4,"h":4,"cols":4,"rows":4,"children":[{"type":"clock","x":4,"y":0,"w":1,"h":1}]}]}`, false},
	}
	for _, tc := range cases {
		var c displayConfig
		err := json.Unmarshal([]byte(tc.raw), &c)
		if got := err == nil && validDisplayConfig(c); got != tc.valid {
			t.Errorf("valid=%v, want %v: %s", got, tc.valid, tc.raw)
		}
	}
}
