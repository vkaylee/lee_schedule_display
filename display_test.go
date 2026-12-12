package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestDisplayRoomNameWidgetValidation(t *testing.T) {
	base := displayBlock{Type: "roomName", ID: "room_label", RoomName: "Conférence · 会議室", X: 0, Y: 0, W: 6, H: 1}
	config := displayConfig{Blocks: []displayBlock{base}}
	if !validDisplayConfig(config) {
		t.Fatal("valid standalone room name rejected")
	}
	multiline := base
	multiline.RoomName = "Building C\\nNorth Wing"
	if !validDisplayConfig(displayConfig{Blocks: []displayBlock{multiline}}) {
		t.Fatal("multiline standalone room name rejected")
	}
	encoded, err := json.Marshal(config)
	if err != nil || !strings.Contains(string(encoded), `"roomName":"Conférence · 会議室"`) {
		t.Fatalf("room name not serialized: %s %v", encoded, err)
	}
	label := "FLOOR TWO"
	base.EyebrowLabel = &label
	encodedLabel, err := json.Marshal(base)
	if err != nil || !strings.Contains(string(encodedLabel), `"eyebrowLabel":"FLOOR TWO"`) || !validDisplayConfig(displayConfig{Blocks: []displayBlock{base}}) {
		t.Fatalf("custom eyebrow label invalid: %s %v", encodedLabel, err)
	}
	label = strings.Repeat("é", 65)
	if validDisplayConfig(displayConfig{Blocks: []displayBlock{base}}) {
		t.Fatal("oversized eyebrow label accepted")
	}
	for _, invalid := range []displayBlock{
		{Type: "roomName", ID: "room_label", X: 0, Y: 0, W: 6, H: 1},
		{Type: "roomName", ID: "room_label", RoomName: " ", X: 0, Y: 0, W: 6, H: 1},
		{Type: "roomName", ID: "room_label", RoomName: " Room ", X: 0, Y: 0, W: 6, H: 1},
		{Type: "roomName", ID: "room_label", RoomName: strings.Repeat("a", 129), X: 0, Y: 0, W: 6, H: 1},
		{Type: "roomName", ID: "room_label", RoomID: 1, RoomName: "Room", X: 0, Y: 0, W: 6, H: 1},
		{Type: "roomName", RoomName: "Room", X: 0, Y: 0, W: 6, H: 1},
	} {
		if validDisplayConfig(displayConfig{Blocks: []displayBlock{invalid}}) {
			t.Errorf("invalid room name widget accepted: %+v", invalid)
		}
	}
}

func TestDisplayStatePartsAPI(t *testing.T) {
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
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02'); INSERT INTO devices(name) VALUES('panel');`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'csrf',?)`, tokenHash(token), time.Now().Unix()+3600); err != nil {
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
	path := "/api/devices/1/display"
	prefix := `{"blocks":[{"type":"status","id":"status","x":0,"y":0,"w":1,"h":1,"stateParts":`
	states := `{"busy":{"visibility":{"title":false},"partStyles":{"state":{"fontScale":100},"progress":{"fontScale":0}}},"available":{"visibility":{"emptyMessage":true},"partStyles":{"emptyMessage":{"textColor":"#123456"}}},"unknown":{"visibility":{"unknownMessage":false}}}`
	payload := prefix + states + `}]}`
	if w := request("POST", path, payload); w.Code != 204 {
		t.Fatalf("save: %d %s", w.Code, w.Body.String())
	}
	saved := request("GET", path, "")
	if saved.Code != 200 || !strings.Contains(saved.Body.String(), `"title":false`) || !strings.Contains(saved.Body.String(), `"fontScale":100`) {
		t.Fatalf("load: %d %s", saved.Code, saved.Body.String())
	}
	if w := request("POST", "/api/devices/1/clone", `{"name":"copy"}`); w.Code != 201 {
		t.Fatalf("clone: %d %s", w.Code, w.Body.String())
	}
	clone := request("GET", "/api/devices/2/display", "")
	if clone.Code != 200 || clone.Body.String() != saved.Body.String() {
		t.Fatalf("clone mismatch: %d %s", clone.Code, clone.Body.String())
	}
	for _, invalid := range []string{
		`null`, `{"busy":null}`, `{"busy":{"visibility":null}}`, `{"busy":{"partStyles":null}}`, `{"busy":{"partStyles":{"title":null}}}`, `{"busy":{"partStyles":{"title":{"textColor":null}}}}`, `{"busy":{"partStyles":{"title":{"fontScale":null}}}}`, `{"other":{}}`, `{"busy":{"visibility":{"state":false}}}`, `{"busy":{"visibility":{"title":null}}}`, `{"busy":{"visibility":{"title":1}}}`,
		`{"busy":{"visibility":{"kicker":true}}}`, `{"available":{"partStyles":{"progress":{}}}}`, `{"unknown":{"visibility":{"title":true}}}`,
		`{"busy":{"unknown":{}}}`, `{"busy":{"partStyles":{"title":{"bad":1}}}}`, `{"busy":{"partStyles":{"title":{"fontScale":59}}}}`, `{"busy":{"partStyles":{"title":{"textColor":"red"}}}}`,
	} {
		if w := request("POST", path, prefix+invalid+`}]}`); w.Code != 400 {
			t.Errorf("accepted %s: %d %s", invalid, w.Code, w.Body.String())
		}
		if after := request("GET", path, ""); after.Code != 200 || after.Body.String() != saved.Body.String() {
			t.Fatalf("invalid save changed config: %s", invalid)
		}
	}
	wrongWidget := strings.Replace(payload, `"type":"status"`, `"type":"room"`, 1)
	if w := request("POST", path, wrongWidget); w.Code != 400 {
		t.Errorf("wrong widget: %d", w.Code)
	}
	// Pad valid JSON to exercise the exact request-body limit without changing its meaning.
	exact := payload + strings.Repeat(" ", 32768-len(payload))
	if w := request("POST", path, exact); w.Code != 204 {
		t.Errorf("boundary: %d %s", w.Code, w.Body.String())
	}
	if w := request("POST", path, exact+" "); w.Code != 400 && w.Code != 413 {
		t.Errorf("oversize: %d %s", w.Code, w.Body.String())
	}
	after := request("GET", path, "")
	if after.Code != 200 || after.Body.String() != saved.Body.String() {
		t.Fatalf("failed save changed config: %d %s", after.Code, after.Body.String())
	}
}

func TestDisplayLayerValidation(t *testing.T) {
	c := defaultDisplayConfig()
	c.Blocks = append(c.Blocks, displayBlock{Type: "rectangle", ID: "layer_box", X: 0, Y: 0, W: 4, H: 2, Color: "#ffffff"}, displayBlock{Type: "text", ID: "layer_text", X: 0, Y: 0, W: 4, H: 1, Text: "Hello"})
	c.Blocks[len(c.Blocks)-1].FontSize = 48
	c.Blocks[len(c.Blocks)-1].Padding = 12
	c.Blocks[len(c.Blocks)-1].Margin = 8
	c.Blocks[len(c.Blocks)-1].Align = "center"
	c.Blocks[len(c.Blocks)-1].VAlign = "bottom"
	if !validDisplayConfig(c) {
		t.Fatal("overlapping layers rejected")
	}
	for _, invalid := range []displayBlock{{FontSize: 7}, {FontSize: 257}, {Padding: -1}, {Padding: 129}, {Margin: -1}, {Margin: 129}, {Align: "justify"}, {VAlign: "baseline"}} {
		candidate := c
		candidate.Blocks = append([]displayBlock(nil), c.Blocks...)
		candidate.Blocks[len(candidate.Blocks)-1].FontSize = invalid.FontSize
		candidate.Blocks[len(candidate.Blocks)-1].Padding = invalid.Padding
		candidate.Blocks[len(candidate.Blocks)-1].Margin = invalid.Margin
		candidate.Blocks[len(candidate.Blocks)-1].Align = invalid.Align
		candidate.Blocks[len(candidate.Blocks)-1].VAlign = invalid.VAlign
		if validDisplayConfig(candidate) {
			t.Fatalf("invalid text style accepted: %+v", invalid)
		}
	}
	c.Blocks[len(c.Blocks)-1].ID = "layer_box"
	if validDisplayConfig(c) {
		t.Fatal("duplicate ID accepted")
	}
	c.Blocks[len(c.Blocks)-1].ID = "layer_text"
	c.Blocks[len(c.Blocks)-1].Text = strings.Repeat("a", 513)
	if validDisplayConfig(c) {
		t.Fatal("oversized text accepted")
	}
}

func TestDisplayWidgetStyleValidation(t *testing.T) {
	c := defaultDisplayConfig()
	c.Blocks[0].BgColor = "#112233"
	c.Blocks[0].TextColor = "#ffffff"
	c.Blocks[0].AccentColor = "#22cc88"
	c.Blocks[0].FontScale = 250
	c.Blocks[0].LetterSpacing = 4
	c.Blocks[0].Padding = 20
	c.Blocks[0].Align = "center"
	c.Blocks[0].VAlign = "top"
	c.Blocks[0].SubLayout = "reverse"
	c.Blocks[0].HideParts = []string{"zone"}
	c.Blocks[0].PartStyles = map[string]displayPartStyle{
		"time": {TextColor: "#112233", FontScale: 110},
		"zone": {TextColor: "#aabbcc", FontScale: 120},
		"date": {FontScale: 100},
	}
	c.Blocks[1].PartStyles = map[string]displayPartStyle{
		"name": {TextColor: "#223344", FontScale: 130},
	}
	c.Blocks[2].PartStyles = map[string]displayPartStyle{
		"name": {TextColor: "#334455", FontScale: 115},
	}
	c.Blocks[3].HideParts = []string{"kicker", "title", "organizer"}
	c.Blocks[3].PartStyles = map[string]displayPartStyle{
		"pill":      {TextColor: "#111111", FontScale: 90},
		"icon":      {TextColor: "#222222", FontScale: 110},
		"state":     {TextColor: "#333333", FontScale: 125},
		"kicker":    {TextColor: "#444444", FontScale: 105},
		"title":     {TextColor: "#123456", FontScale: 150},
		"organizer": {TextColor: "#654321", FontScale: 60},
		"until":     {TextColor: "#555555", FontScale: 100},
		"remaining": {TextColor: "#666666", FontScale: 95},
		"progress":  {TextColor: "#777777", FontScale: 140},
	}
	c.Blocks[4].HideParts = []string{"title", "organizer"}
	c.Blocks[4].PartStyles = map[string]displayPartStyle{
		"heading": {TextColor: "#112233", FontScale: 120},
		"time":    {TextColor: "#223344", FontScale: 115},
	}
	c.Blocks[5].PartStyles = map[string]displayPartStyle{
		"status": {TextColor: "#f8fafc", FontScale: 110},
	}
	c.Blocks = append(c.Blocks, displayBlock{
		Type:      "presence",
		X:         0,
		Y:         0,
		W:         4,
		H:         3,
		Presence:  presenceTestConfig(),
		HideParts: []string{"heading", "count", "id"},
		PartStyles: map[string]displayPartStyle{
			"heading": {TextColor: "#112233", FontScale: 105},
			"count":   {TextColor: "#223344", FontScale: 110},
			"id":      {TextColor: "#334455", FontScale: 95},
			"name":    {TextColor: "#0f172a", FontScale: 120},
			"status":  {TextColor: "#065f46", FontScale: 115},
		},
	})
	if !validDisplayConfig(c) {
		t.Fatal("valid widget style rejected")
	}
	for _, invalid := range []displayBlock{
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, BgColor: "red"},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, FontScale: 59},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, FontScale: 251},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, LetterSpacing: -5},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, LetterSpacing: 21},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, SubLayout: "floating"},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, HideParts: []string{"progress"}},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, HideParts: []string{"time"}},
		{Type: "branding", X: 3, Y: 0, W: 9, H: 1, HideParts: []string{"name"}},
		{Type: "room", ID: "room", X: 0, Y: 1, W: 12, H: 1, HideParts: []string{"name"}},
		{Type: "status", ID: "status", X: 0, Y: 2, W: 7, H: 4, HideParts: []string{"state"}},
		{Type: "upcoming", ID: "upcoming", X: 7, Y: 2, W: 5, H: 4, HideParts: []string{"heading"}},
		{Type: "upcoming", ID: "upcoming", X: 7, Y: 2, W: 5, H: 4, HideParts: []string{"time"}},
		{Type: "footer", X: 0, Y: 6, W: 12, H: 1, HideParts: []string{"status"}},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, HideParts: []string{"zone", "zone"}},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, PartStyles: map[string]displayPartStyle{"progress": {FontScale: 110}}},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, PartStyles: map[string]displayPartStyle{"zone": {TextColor: "blue"}}},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, PartStyles: map[string]displayPartStyle{"zone": {FontScale: 59}}},
		{Type: "clock", X: 0, Y: 0, W: 3, H: 1, PartStyles: map[string]displayPartStyle{"zone": {FontScale: 251}}},
		{Type: "text", ID: "layer_text", X: 0, Y: 0, W: 4, H: 1, Text: "hi", PartStyles: map[string]displayPartStyle{"title": {FontScale: 110}}},
		{Type: "rectangle", ID: "layer_box", X: 0, Y: 0, W: 4, H: 1, Color: "#ffffff", PartStyles: map[string]displayPartStyle{"title": {FontScale: 110}}},
		{Type: "presence", X: 0, Y: 0, W: 4, H: 3, Presence: presenceTestConfig(), HideParts: []string{"name"}},
		{Type: "presence", X: 0, Y: 0, W: 4, H: 3, Presence: presenceTestConfig(), HideParts: []string{"status"}},
		{Type: "presence", X: 0, Y: 0, W: 4, H: 3, Presence: presenceTestConfig(), PartStyles: map[string]displayPartStyle{"unknown": {FontScale: 110}}},
	} {
		candidate := displayConfig{Blocks: []displayBlock{invalid}}
		if validDisplayConfig(candidate) {
			t.Fatalf("invalid widget style accepted: %+v", invalid)
		}
	}
}

func TestDisplayResolutionValidation(t *testing.T) {
	c := defaultDisplayConfig()
	if !validDisplayConfig(c) {
		t.Fatal("legacy configuration rejected")
	}
	for _, tc := range []struct {
		w, h, cols, rows int
	}{
		{0, 0, 12, 7},
		{1920, 1080, 24, 14},
		{1280, 720, 24, 14},
		{3840, 2160, 24, 14},
		{1080, 1920, 14, 24},
		{1024, 768, 21, 16},
		{1000, 1000, 18, 18},
	} {
		cols, rows := gridForResolution(tc.w, tc.h)
		if cols != tc.cols || rows != tc.rows {
			t.Fatalf("gridForResolution(%d, %d) = (%d, %d), want (%d, %d)", tc.w, tc.h, cols, rows, tc.cols, tc.rows)
		}
	}
	c.Width, c.Height = 1920, 1080
	c.Blocks = fitBlocksToGrid(c.Blocks, 12, 7, 24, 14)
	if !validDisplayConfig(c) {
		t.Fatal("valid resolution rejected")
	}
	c.Cols, c.Rows = 24, 14
	if !validDisplayConfig(c) {
		t.Fatal("matching auto grid rejected")
	}
	for _, invalid := range []displayConfig{
		{Blocks: c.Blocks, Width: 1920},
		{Blocks: c.Blocks, Width: 8193, Height: 1080},
		{Blocks: c.Blocks, Cols: 16},
		{Blocks: c.Blocks, Rows: 10},
		{Blocks: c.Blocks, Width: 1920, Height: 1080, Rows: 7},
		{Blocks: c.Blocks, Width: 1920, Height: 1080, Cols: 12},
		{Blocks: []displayBlock{{Type: "branding", X: 0, Y: 0, W: 1, H: 1, Organization: strings.Repeat("a", 129)}}},
		{Blocks: []displayBlock{{Type: "branding", X: 0, Y: 0, W: 1, H: 1, Logo: "https://evil.test/logo.png"}}},
		{Blocks: []displayBlock{{Type: "clock", X: 0, Y: 0, W: 1, H: 1, Organization: "unexpected"}}},
		{Blocks: []displayBlock{{Type: "room", ID: "r1", X: 0, Y: 14, W: 1, H: 1}}, Width: 1920, Height: 1080},
		{Blocks: []displayBlock{{Type: "room", ID: "r1", X: 24, Y: 0, W: 1, H: 1}}, Width: 1920, Height: 1080},
	} {
		if validDisplayConfig(invalid) {
			t.Fatalf("invalid configuration accepted: %+v", invalid)
		}
	}
	legacy, err := readDisplayConfig(`{"width":1920,"height":1080,"rows":7,"blocks":[{"type":"clock","x":0,"y":0,"w":3,"h":1},{"type":"footer","x":0,"y":6,"w":12,"h":1}]}`)
	if err != nil {
		t.Fatalf("legacy config failed to migrate on read: %v", err)
	}
	if legacy.Cols != 24 || legacy.Rows != 14 || legacy.Blocks[0].W != 6 || legacy.Blocks[0].H != 2 || legacy.Blocks[1].Y != 12 || legacy.Blocks[1].W != 24 || legacy.Blocks[1].H != 2 {
		t.Fatalf("unexpected migrated legacy config: %+v", legacy)
	}
}

func TestDisplayPublicPrivacyAndConfiguration(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	token := strings.Repeat("a", 43)
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02'); INSERT INTO rooms(name,show_title,show_organizer) VALUES('Room',1,1); INSERT INTO devices(name) VALUES('panel');`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(?,1,'csrf',?)`, tokenHash(token), now+3600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'public title','public organizer',0,?,?)`, now+300, now+600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id) VALUES(1,'series secret','series organizer',1,'{}',1); INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(1,?,?,?)`, now+700, now+700, now+800); err != nil {
		t.Fatal(err)
	}
	initial := defaultDisplayConfig()
	for i := range initial.Blocks {
		if initial.Blocks[i].ID != "" {
			initial.Blocks[i].RoomID = 1
		}
	}
	initialRaw, _ := json.Marshal(initial)
	if _, err := db.Exec(`UPDATE devices SET display_config=? WHERE id=1`, string(initialRaw)); err != nil {
		t.Fatal(err)
	}
	publicID := strings.Repeat("a", 32)
	if _, err := db.Exec("UPDATE devices SET public_id=? WHERE id=1", publicID); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(method, path, body string, admin bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		if admin {
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			r.Header.Set("X-CSRF-Token", "csrf")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := request("GET", "/api/display/"+publicID, "", false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"title":"public title"`) || !strings.Contains(w.Body.String(), `"organizer":"public organizer"`) || strings.Contains(w.Body.String(), "series secret") || strings.Contains(w.Body.String(), "series organizer") || !strings.Contains(w.Body.String(), `"private":true`) || !strings.Contains(w.Body.String(), fmt.Sprintf(`"starts":%d`, now+700)) || !strings.Contains(w.Body.String(), `"room":"Room"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Header())
	}
	config := defaultDisplayConfig()
	config.Blocks[2].RoomID = 1
	config.Blocks[3].RoomID = 1
	config.Blocks[3].PartStyles = map[string]displayPartStyle{
		"title":     {TextColor: "#112233", FontScale: 135},
		"organizer": {TextColor: "#445566", FontScale: 90},
	}
	config.Blocks[4].RoomID = 1
	config.Blocks[1].Organization = "Example"
	config.Blocks[1].Logo = "/logo.png"
	config.Width, config.Height = 1920, 1080
	config.Blocks = append(config.Blocks, displayBlock{Type: "rectangle", ID: "layer_box", X: 0, Y: 0, W: 4, H: 2, Color: "#123456"}, displayBlock{Type: "text", ID: "layer_text", X: 0, Y: 0, W: 4, H: 1, Text: "<b>hello</b>"})
	raw, _ := json.Marshal(config)
	if w = request("POST", "/api/devices/1/display", string(raw), false); w.Code != 401 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = request("POST", "/api/devices/1/display", string(raw), true); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = request("GET", "/api/display/"+publicID, "", false); w.Code != 200 || !strings.Contains(w.Body.String(), `"organization":"Example"`) || !strings.Contains(w.Body.String(), `"logo":"/logo.png"`) || !strings.Contains(w.Body.String(), `"width":1920`) || !strings.Contains(w.Body.String(), `"height":1080`) || !strings.Contains(w.Body.String(), `"cols":24`) || !strings.Contains(w.Body.String(), `"rows":14`) || !strings.Contains(w.Body.String(), `"partStyles":{"organizer":{"textColor":"#445566","fontScale":90},"title":{"textColor":"#112233","fontScale":135}}`) {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request("GET", "/api/devices/1/display", "", true)
	var loaded displayConfig
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &loaded) != nil || len(loaded.Blocks) != len(config.Blocks) || loaded.Blocks[len(loaded.Blocks)-1].Text != "<b>hello</b>" || loaded.Blocks[len(loaded.Blocks)-2].Color != "#123456" || loaded.Blocks[1].Organization != "Example" || loaded.Blocks[1].Logo != "/logo.png" || loaded.Blocks[3].PartStyles["title"].TextColor != "#112233" || loaded.Blocks[3].PartStyles["title"].FontScale != 135 {
		t.Fatal(w.Code, w.Body.String())
	}
	many := defaultDisplayConfig()
	for i := range many.Blocks {
		if many.Blocks[i].RoomID == 0 && (many.Blocks[i].Type == "room" || many.Blocks[i].Type == "status" || many.Blocks[i].Type == "upcoming") {
			many.Blocks[i].RoomID = 1
		}
	}
	for i := 0; i < 24; i++ {
		many.Blocks = append(many.Blocks, displayBlock{
			Type: "status", ID: fmt.Sprintf("status_%d", i), RoomID: 1, X: 0, Y: 0, W: 4, H: 2,
			PartStyles: map[string]displayPartStyle{
				"pill":      {TextColor: "#112233", FontScale: 110},
				"icon":      {TextColor: "#223344", FontScale: 120},
				"title":     {TextColor: "#334455", FontScale: 130},
				"organizer": {TextColor: "#445566", FontScale: 90},
				"until":     {TextColor: "#556677", FontScale: 105},
				"remaining": {TextColor: "#667788", FontScale: 95},
				"progress":  {TextColor: "#778899", FontScale: 140},
			},
		})
	}
	manyRaw, _ := json.Marshal(many)
	if len(manyRaw) <= 8192 {
		t.Fatalf("expected large payload > 8192 bytes, got %d", len(manyRaw))
	}
	if w = request("POST", "/api/devices/1/display", string(manyRaw), true); w.Code != 204 {
		t.Fatalf("large valid payload rejected: %d %s", w.Code, w.Body.String())
	}
	if w = request("POST", "/api/devices/1/display", string(raw), true); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := db.Exec(`INSERT INTO devices(name) VALUES('second')`); err != nil {
		t.Fatal(err)
	}
	if w = request("GET", "/api/devices/2/display", "", true); w.Code != 200 || strings.Contains(w.Body.String(), `"width"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := db.Exec("UPDATE rooms SET active=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	config.Blocks[1].Organization = "Changed"
	raw, _ = json.Marshal(config)
	if w = request("POST", "/api/devices/1/display", string(raw), true); w.Code != 204 {
		t.Fatalf("unchanged inactive room: %d %s", w.Code, w.Body.String())
	}
	config.Blocks = append(config.Blocks, displayBlock{Type: "room", ID: "new-room", RoomID: 1, W: 1, H: 1})
	raw, _ = json.Marshal(config)
	if w = request("POST", "/api/devices/1/display", string(raw), true); w.Code != 400 {
		t.Fatalf("new inactive room: %d %s", w.Code, w.Body.String())
	}
	config.Blocks = config.Blocks[:len(config.Blocks)-1]
	config.Blocks[1].X = 24
	raw, _ = json.Marshal(config)
	if w = request("POST", "/api/devices/1/display", string(raw), true); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	config.Blocks[1].X = 3
	config.Rows = 7
	raw, _ = json.Marshal(config)
	if w = request("POST", "/api/devices/1/display", string(raw), true); w.Code != 400 {
		t.Fatalf("manual grid override accepted: %d %s", w.Code, w.Body.String())
	}
	if _, err := db.Exec("UPDATE devices SET revoked=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if w = request("GET", "/api/display/"+publicID, "", false); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestPublicDisplayRoomVisibilityFlagsAndOccurrenceOverrides(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if _, err := db.Exec(`
		INSERT INTO users(username,salt,password_hash) VALUES('admin',X'01',X'02');
		INSERT INTO rooms(id,name,active,show_title,show_organizer) VALUES
			(1,'Title Only',1,1,0),
			(2,'Organizer Only',1,0,1),
			(3,'Times Only',1,0,0);
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES
			(1,'Standup','Alice',0,?,?),
			(2,'Review','Bob',0,?,?),
			(3,'Hidden Title','Hidden Org',1,?,?);
	`, now+60, now+120, now+60, now+120, now+60, now+120); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO booking_series(id,room_id,title,organizer,private,rule,actor_id) VALUES
			(1,1,'Series Base','Base Org',0,'{}',1);
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO series_occurrences(series_id,original_starts,starts,ends,title,organizer,private) VALUES
			(1,?,?,?,'Override Title','Override Org',0),
			(1,?,?,?,'Private Override','Secret Org',1);
	`, now+200, now+200, now+260, now+300, now+300, now+360); err != nil {
		t.Fatal(err)
	}
	c := defaultDisplayConfig()
	c.Blocks = []displayBlock{
		{Type: "room", ID: "r1", RoomID: 1, X: 0, Y: 0, W: 4, H: 1},
		{Type: "status", ID: "s2", RoomID: 2, X: 0, Y: 1, W: 4, H: 2},
		{Type: "upcoming", ID: "u3", RoomID: 3, X: 0, Y: 3, W: 4, H: 2},
	}
	raw, _ := json.Marshal(c)
	publicID := strings.Repeat("b", 32)
	if _, err := db.Exec(`INSERT INTO devices(name,public_id,display_config) VALUES('panel',?,?)`, publicID, string(raw)); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handlerWithAuth(db, "", netip.Addr{}).ServeHTTP(w, httptest.NewRequest("GET", "/api/display/"+publicID, nil))
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Rooms map[string]publicRoom `json:"rooms"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	r1 := resp.Rooms["1"].Entries
	if len(r1) != 3 || r1[0].Title != "Standup" || r1[0].Organizer != "" || r1[0].Private ||
		r1[1].Title != "Override Title" || r1[1].Organizer != "" || r1[1].Private ||
		r1[2].Title != "" || r1[2].Organizer != "" || !r1[2].Private {
		t.Fatalf("room 1 entries: %+v", r1)
	}
	r2 := resp.Rooms["2"].Entries
	if len(r2) != 1 || r2[0].Title != "" || r2[0].Organizer != "Bob" || r2[0].Private {
		t.Fatalf("room 2 entries: %+v", r2)
	}
	r3 := resp.Rooms["3"].Entries
	if len(r3) != 1 || r3[0].Title != "" || r3[0].Organizer != "" || r3[0].Private {
		t.Fatalf("room 3 entries: %+v", r3)
	}
	if strings.Contains(w.Body.String(), "Hidden") || strings.Contains(w.Body.String(), "Secret Org") || strings.Contains(w.Body.String(), "Private Override") {
		t.Fatalf("exposed hidden/private data: %s", w.Body.String())
	}
}
