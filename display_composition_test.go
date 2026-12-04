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
	legacy := `{"organization":"Legacy organization","logo":"/logo.png","width":1080,"height":1920,"cols":14,"rows":24,"blocks":[{"type":"branding","x":0,"y":0,"w":14,"h":1},{"type":"status","id":"status","roomId":1,"x":0,"y":1,"w":14,"h":23}]}`
	_, err = db.Exec(`INSERT INTO devices(name,public_id,display_config) VALUES('device',?,?)`, publicID, legacy)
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
	for _, path := range []string{"/api/devices/1/display", "/api/display/" + publicID} {
		w := request("GET", path, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"organization":"Legacy organization"`) || !strings.Contains(w.Body.String(), `"logo":"/logo.png"`) {
			t.Fatalf("legacy layout %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	if w := request("POST", "/api/devices/1/display", legacy); w.Code != http.StatusBadRequest {
		t.Fatalf("legacy root fields accepted on write: %d %s", w.Code, w.Body.String())
	}
	invalid := `{"version":2,"blocks":[{"type":"container","id":"layer_a","x":0,"y":0,"w":4,"h":4,"cols":4,"rows":4,"children":[{"type":"room","id":"room","roomId":2,"x":0,"y":0,"w":1,"h":1}]}]}`
	valid := strings.Replace(invalid, `"roomId":2`, `"roomId":1`, 1)
	valid = strings.Replace(valid, `"version":2`, `"version":2,"spacing":{"padding":0,"margin":{"top":0,"right":1,"bottom":128,"left":2}}`, 1)
	valid = strings.Replace(valid, `"children":[`, `"spacing":{"margin":0},"children":[`, 1)
	valid = strings.Replace(valid, `"roomId":1`, `"roomId":1,"spacing":{"padding":0}`, 1)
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
	for _, path := range []string{"/api/devices/1/display", "/api/display/" + publicID} {
		w := request("GET", path, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"spacing":{"padding":0,"margin":{"top":0,"right":1,"bottom":128,"left":2}}`) || !strings.Contains(w.Body.String(), `"spacing":{"margin":0}`) || !strings.Contains(w.Body.String(), `"spacing":{"padding":0}`) {
			t.Fatalf("spacing round trip %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	if w := request("POST", "/api/devices/1/display", strings.Replace(valid, `"padding":0`, `"padding":null`, 1)); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid spacing accepted: %d %s", w.Code, w.Body.String())
	}
	var stored string
	if err := db.QueryRow("SELECT display_config FROM devices WHERE id=1").Scan(&stored); err != nil || !strings.Contains(stored, `"padding":0`) {
		t.Fatalf("invalid spacing changed stored config: %s %v", stored, err)
	}
	var backup string
	if err := db.QueryRow("SELECT display_config FROM display_config_backups WHERE device_id=1").Scan(&backup); err != nil || backup != legacy {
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
	if err != nil || clone.Blocks[0].Children[0].RoomID != 0 || !strings.Contains(cloneRaw, `"padding":0`) || !strings.Contains(cloneRaw, `"margin":0`) || !strings.Contains(cloneRaw, `"bottom":128`) {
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

func TestDisplaySpacingAllWidgets(t *testing.T) {
	for _, block := range []string{
		`{"type":"clock","x":0,"y":0,"w":1,"h":1}`,
		`{"type":"branding","x":0,"y":0,"w":1,"h":1}`,
		`{"type":"room","id":"room","x":0,"y":0,"w":1,"h":1}`,
		`{"type":"status","id":"status","x":0,"y":0,"w":1,"h":1}`,
		`{"type":"upcoming","id":"upcoming","x":0,"y":0,"w":1,"h":1}`,
		`{"type":"footer","x":0,"y":0,"w":1,"h":1}`,
		`{"type":"text","id":"layer_text","x":0,"y":0,"w":1,"h":1,"padding":12,"margin":8}`,
		`{"type":"rectangle","id":"layer_rect","x":0,"y":0,"w":1,"h":1,"color":"#112233"}`,
		`{"type":"container","id":"layer_container","x":0,"y":0,"w":1,"h":1,"cols":1,"rows":1,"children":[]}`,
	} {
		block = strings.TrimSuffix(block, "}") + `,"spacing":{"padding":0,"margin":{"top":0,"right":1,"bottom":2,"left":128}}}`
		raw := `{"version":2,"spacing":{},"blocks":[` + block + `]}`
		var config displayConfig
		if err := json.Unmarshal([]byte(raw), &config); err != nil || !validDisplayConfig(config) {
			t.Fatalf("invalid widget spacing: %s: %v", raw, err)
		}
		encoded, err := json.Marshal(config)
		if err != nil || !strings.Contains(string(encoded), `"spacing":{}`) || !strings.Contains(string(encoded), `"padding":0`) || !strings.Contains(string(encoded), `"left":128`) {
			t.Fatalf("spacing lost: %s: %v", encoded, err)
		}
	}
}

func TestReadLegacyDisplayBranding(t *testing.T) {
	for _, tc := range []struct {
		name         string
		raw          string
		organization string
		logo         string
		valid        bool
	}{
		{"root branding", `{"organization":"Legacy","logo":"/logo.png","blocks":[{"type":"branding","x":0,"y":0,"w":1,"h":1}]}`, "Legacy", "/logo.png", true},
		{"widget branding wins", `{"organization":"Legacy","logo":"/old.png","blocks":[{"type":"branding","organization":"Current","logo":"/current.png","x":0,"y":0,"w":1,"h":1}]}`, "Current", "/current.png", true},
		{"invalid legacy logo", `{"organization":"Legacy","logo":"https://example.test/logo.png","blocks":[{"type":"branding","x":0,"y":0,"w":1,"h":1}]}`, "", "", false},
		{"unknown stored field", `{"unknown":true,"blocks":[]}`, "", "", false},
		{"invalid legacy field type", `{"organization":42,"blocks":[]}`, "", "", false},
		{"invalid version", `{"version":0,"organization":"Legacy","blocks":[]}`, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := readDisplayConfig(tc.raw)
			if (err == nil) != tc.valid {
				t.Fatalf("readDisplayConfig: %v", err)
			}
			if tc.valid && (c.Blocks[0].Organization != tc.organization || c.Blocks[0].Logo != tc.logo) {
				t.Fatalf("branding lost: %+v", c.Blocks[0])
			}
		})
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
