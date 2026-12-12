package main

import (
	"bytes"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type displayPartStyle struct {
	TextColor string `json:"textColor,omitempty"`
	FontScale int    `json:"fontScale,omitempty"`
}

type displayStatePartsMap map[string]displayStateParts

func (states *displayStatePartsMap) UnmarshalJSON(data []byte) error {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	var containsNull func(any) bool
	containsNull = func(value any) bool {
		if value == nil {
			return true
		}
		if object, ok := value.(map[string]any); ok {
			for _, child := range object {
				if containsNull(child) {
					return true
				}
			}
		}
		return false
	}
	if containsNull(value) {
		return errors.New("null state parts value")
	}
	type plain displayStatePartsMap
	var decoded plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*states = displayStatePartsMap(decoded)
	return nil
}

type displayStateParts struct {
	Visibility map[string]*bool            `json:"visibility,omitempty"`
	PartStyles map[string]displayPartStyle `json:"partStyles,omitempty"`
}

type displaySpacing struct {
	Padding json.RawMessage `json:"padding,omitempty"`
	Margin  json.RawMessage `json:"margin,omitempty"`
}

func (s *displaySpacing) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return errors.New("invalid spacing")
	}
	for key, value := range fields {
		if (key != "padding" && key != "margin") || !validSpacingValue(value) {
			return errors.New("invalid spacing value")
		}
	}
	*s = displaySpacing{Padding: fields["padding"], Margin: fields["margin"]}
	return nil
}

func validSpacingValue(raw json.RawMessage) bool {
	validNumber := func(value json.RawMessage) bool {
		var n float64
		return string(value) != "null" && json.Unmarshal(value, &n) == nil && n >= 0 && n <= 128 && math.Trunc(n) == n
	}
	if validNumber(raw) {
		return true
	}
	var edges map[string]json.RawMessage
	if err := json.Unmarshal(raw, &edges); err != nil || len(edges) != 4 {
		return false
	}
	for _, edge := range []string{"top", "right", "bottom", "left"} {
		if !validNumber(edges[edge]) {
			return false
		}
	}
	return true
}

type displayBlock struct {
	Spacing       *displaySpacing `json:"spacing,omitempty"`
	Children      []displayBlock  `json:"children,omitempty"`
	Cols          *int            `json:"cols,omitempty"`
	Rows          *int            `json:"rows,omitempty"`
	hasChildren   bool
	hasCols       bool
	hasRows       bool
	Type          string                      `json:"type"`
	X             int                         `json:"x"`
	Y             int                         `json:"y"`
	W             int                         `json:"w"`
	H             int                         `json:"h"`
	ID            string                      `json:"id,omitempty"`
	RoomID        int64                       `json:"roomId,omitempty"`
	RoomName      string                      `json:"roomName,omitempty"`
	EyebrowLabel  *string                     `json:"eyebrowLabel,omitempty"`
	Text          string                      `json:"text,omitempty"`
	Color         string                      `json:"color,omitempty"`
	BgColor       string                      `json:"bgColor,omitempty"`
	TextColor     string                      `json:"textColor,omitempty"`
	AccentColor   string                      `json:"accentColor,omitempty"`
	FontSize      int                         `json:"fontSize,omitempty"`
	FontScale     int                         `json:"fontScale,omitempty"`
	LetterSpacing int                         `json:"letterSpacing,omitempty"`
	Padding       int                         `json:"padding,omitempty"`
	Margin        int                         `json:"margin,omitempty"`
	Align         string                      `json:"align,omitempty"`
	VAlign        string                      `json:"valign,omitempty"`
	SubLayout     string                      `json:"subLayout,omitempty"`
	HideParts     []string                    `json:"hideParts,omitempty"`
	PartStyles    map[string]displayPartStyle `json:"partStyles,omitempty"`
	StateParts    displayStatePartsMap        `json:"stateParts,omitempty"`
	Organization  string                      `json:"organization,omitempty"`
	Logo          string                      `json:"logo,omitempty"`
	Presence      *presenceConfig             `json:"presence,omitempty"`
}

func (b *displayBlock) UnmarshalJSON(raw []byte) error {
	type block displayBlock
	var v block
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if spacing, ok := fields["spacing"]; ok && string(spacing) == "null" {
		return errors.New("invalid spacing")
	}
	*b = displayBlock(v)
	_, b.hasChildren = fields["children"]
	_, b.hasCols = fields["cols"]
	_, b.hasRows = fields["rows"]
	return nil
}

func (b displayBlock) MarshalJSON() ([]byte, error) {
	type block displayBlock
	raw, err := json.Marshal(block(b))
	if err != nil {
		return nil, err
	}
	if b.Type != "container" {
		return raw, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	children, err := json.Marshal(b.Children)
	if err != nil {
		return nil, err
	}
	fields["children"] = children
	return json.Marshal(fields)
}

type displayConfig struct {
	Spacing *displaySpacing `json:"spacing,omitempty"`
	Version int             `json:"version,omitempty"`
	Blocks  []displayBlock  `json:"blocks"`
	Width   int             `json:"width,omitempty"`
	Height  int             `json:"height,omitempty"`
	Cols    int             `json:"cols,omitempty"`
	Rows    int             `json:"rows,omitempty"`
}

func (c *displayConfig) UnmarshalJSON(raw []byte) error {
	type config displayConfig
	decoded := config(*c)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if spacing, ok := fields["spacing"]; ok && string(spacing) == "null" {
		return errors.New("invalid spacing")
	}
	if version, ok := fields["version"]; ok && (string(version) == "null" || decoded.Version < 1 || decoded.Version > 2) {
		return errors.New("invalid display version")
	}
	*c = displayConfig(decoded)
	return nil
}

const (
	defaultDisplayCols = 12
	defaultDisplayRows = 7
	autoGridTargetArea = 336.0
	autoGridMin        = 8
	autoGridMax        = 32
)

func gridForResolution(width, height int) (int, int) {
	if width <= 0 || height <= 0 {
		return defaultDisplayCols, defaultDisplayRows
	}
	aspect := float64(width) / float64(height)
	clamp := func(v int) int {
		if v < autoGridMin {
			return autoGridMin
		}
		if v > autoGridMax {
			return autoGridMax
		}
		return v
	}
	cols := clamp(int(math.Round(math.Sqrt(autoGridTargetArea * aspect))))
	rows := clamp(int(math.Round(math.Sqrt(autoGridTargetArea / aspect))))
	return cols, rows
}

func scaleGridSpan(pos, size, fromMax, toMax int) (int, int) {
	if fromMax <= 0 {
		fromMax = 1
	}
	if toMax <= 0 {
		toMax = 1
	}
	if pos < 0 {
		pos = 0
	}
	if pos >= fromMax {
		pos = fromMax - 1
	}
	if size < 1 {
		size = 1
	}
	end := pos + size
	if end > fromMax {
		end = fromMax
	}
	start := int(math.Round(float64(pos) * float64(toMax) / float64(fromMax)))
	if start < 0 {
		start = 0
	}
	if start >= toMax {
		start = toMax - 1
	}
	finish := int(math.Round(float64(end) * float64(toMax) / float64(fromMax)))
	if finish <= start {
		finish = start + 1
	}
	if finish > toMax {
		finish = toMax
	}
	return start, finish - start
}

func fitBlocksToGrid(blocks []displayBlock, fromCols, fromRows, toCols, toRows int) []displayBlock {
	if fromCols == toCols && fromRows == toRows {
		return blocks
	}
	out := make([]displayBlock, len(blocks))
	for i, b := range blocks {
		b.X, b.W = scaleGridSpan(b.X, b.W, fromCols, toCols)
		b.Y, b.H = scaleGridSpan(b.Y, b.H, fromRows, toRows)
		out[i] = b
	}
	return out
}

func defaultDisplayConfig() displayConfig {
	return displayConfig{Blocks: []displayBlock{{Type: "clock", X: 0, Y: 0, W: 3, H: 1}, {Type: "branding", X: 3, Y: 0, W: 9, H: 1}, {Type: "room", ID: "room", X: 0, Y: 1, W: 12, H: 1}, {Type: "status", ID: "status", X: 0, Y: 2, W: 7, H: 4}, {Type: "upcoming", ID: "upcoming", X: 7, Y: 2, W: 5, H: 4}, {Type: "footer", X: 0, Y: 6, W: 12, H: 1}}}
}

var layerID = regexp.MustCompile(`^layer_[a-zA-Z0-9_-]{1,58}$`)
var widgetID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var layerColor = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)

var widgetHideParts = map[string]map[string]bool{
	"clock":    {"zone": true, "date": true},
	"branding": {"eyebrow": true, "logo": true},
	"room":     {"eyebrow": true, "accentBar": true},
	"roomName": {"eyebrow": true, "accentBar": true},
	"status":   {"pill": true, "icon": true, "kicker": true, "title": true, "organizer": true, "until": true, "remaining": true, "progress": true},
	"upcoming": {"count": true, "title": true, "organizer": true, "relative": true, "duration": true},
	"footer":   {"badge": true, "zone": true},
	"presence": {"heading": true, "count": true, "id": true, "contact": true},
}

var widgetStyleParts = map[string]map[string]bool{
	"clock":    {"time": true, "zone": true, "date": true},
	"branding": {"eyebrow": true, "name": true, "logo": true},
	"room":     {"eyebrow": true, "name": true, "accentBar": true},
	"roomName": {"eyebrow": true, "name": true, "accentBar": true},
	"status":   {"pill": true, "icon": true, "state": true, "kicker": true, "title": true, "organizer": true, "until": true, "remaining": true, "progress": true},
	"upcoming": {"heading": true, "count": true, "time": true, "title": true, "organizer": true, "relative": true, "duration": true},
	"footer":   {"status": true, "badge": true, "zone": true},
	"presence": {"heading": true, "count": true, "id": true, "name": true, "contact": true, "status": true},
}

func validHexOpt(value string) bool {
	return value == "" || layerColor.MatchString(value)
}

func validHideParts(widgetType string, parts []string) bool {
	allowed := widgetHideParts[widgetType]
	if len(parts) > len(allowed) {
		return false
	}
	seen := map[string]bool{}
	for _, part := range parts {
		if !allowed[part] || seen[part] {
			return false
		}
		seen[part] = true
	}
	return true
}

func validPartStyles(widgetType string, styles map[string]displayPartStyle) bool {
	allowed := widgetStyleParts[widgetType]
	if len(styles) > len(allowed) {
		return false
	}
	for part, style := range styles {
		if !allowed[part] || !validHexOpt(style.TextColor) || style.FontScale < 0 || style.FontScale > 250 || (style.FontScale > 0 && style.FontScale < 60) {
			return false
		}
	}
	return true
}

var statusStateParts = map[string]map[string]bool{
	"busy":      {"pill": true, "icon": true, "state": true, "title": true, "organizer": true, "until": true, "remaining": true, "progress": true},
	"available": {"pill": true, "icon": true, "state": true, "kicker": true, "title": true, "organizer": true, "until": true, "remaining": true, "emptyMessage": true},
	"unknown":   {"pill": true, "icon": true, "state": true, "unknownMessage": true},
}

func validStateParts(widgetType string, states map[string]displayStateParts) bool {
	if states == nil {
		return true
	}
	if widgetType != "status" {
		return false
	}
	for state, overrides := range states {
		allowed := statusStateParts[state]
		if allowed == nil {
			return false
		}
		for part, visible := range overrides.Visibility {
			if !allowed[part] || part == "state" || visible == nil {
				return false
			}
		}
		for part, style := range overrides.PartStyles {
			if !allowed[part] || !validHexOpt(style.TextColor) || style.FontScale < 0 || style.FontScale > 250 || (style.FontScale > 0 && style.FontScale < 60) {
				return false
			}
		}
	}
	return true
}

func validDisplayConfig(c displayConfig) bool {
	if c.Blocks == nil || c.Version < 0 || c.Version > 2 {
		return false
	}
	if (c.Width == 0) != (c.Height == 0) || c.Width < 0 || c.Height < 0 || c.Width > 8192 || c.Height > 8192 {
		return false
	}
	maxCols, maxRows := defaultDisplayCols, 24
	if c.Width == 0 {
		if c.Cols != 0 || c.Rows != 0 {
			return false
		}
	} else {
		autoCols, autoRows := gridForResolution(c.Width, c.Height)
		if (c.Cols != 0 && c.Cols != autoCols) || (c.Rows != 0 && c.Rows != autoRows) {
			return false
		}
		maxCols, maxRows = autoCols, autoRows
	}
	seen := map[string]bool{}
	count := 0
	var validate func([]displayBlock, int, int, int) bool
	validate = func(blocks []displayBlock, maxCols, maxRows, depth int) bool {
		for _, a := range blocks {
			count++
			if a.Type == "presence" && !validPresenceConfig(a.Presence) || a.Type != "presence" && a.Presence != nil {
				return false
			}
			if !validStateParts(a.Type, a.StateParts) {
				return false
			}
			if count > 32 || depth > 4 {
				return false
			}
			if a.Type == "container" {
				if c.Version != 2 || !layerID.MatchString(a.ID) || !a.hasChildren || a.Children == nil || a.Cols == nil || a.Rows == nil || *a.Cols < 1 || *a.Cols > 32 || *a.Rows < 1 || *a.Rows > 32 || !validHexOpt(a.BgColor) || a.Padding < 0 || a.Padding > 128 || a.RoomID != 0 || a.Text != "" || a.Color != "" || a.TextColor != "" || a.AccentColor != "" || a.FontSize != 0 || a.FontScale != 0 || a.LetterSpacing != 0 || a.Margin != 0 || a.Align != "" || a.VAlign != "" || a.SubLayout != "" || len(a.HideParts) > 0 || len(a.PartStyles) > 0 || a.Organization != "" || a.Logo != "" || seen[a.ID] || a.X < 0 || a.Y < 0 || a.W < 1 || a.H < 1 || a.X >= maxCols || a.Y >= maxRows || a.W > maxCols-a.X || a.H > maxRows-a.Y {
					return false
				}
				seen[a.ID] = true
				if !validate(a.Children, *a.Cols, *a.Rows, depth+1) {
					return false
				}
				continue
			}
			if a.hasChildren || a.hasCols || a.hasRows || a.Children != nil || a.Cols != nil || a.Rows != nil {
				return false
			}
			if a.EyebrowLabel != nil && (a.Type != "roomName" || len(*a.EyebrowLabel) > 128) {
				return false
			}
			key := a.Type
			switch a.Type {
			case "clock", "branding", "room", "roomName", "status", "upcoming", "footer", "presence":
				if a.Type == "branding" {
					if len(a.Organization) > 128 || len(a.Logo) > 256 {
						return false
					}
					if a.Logo != "" {
						u, err := url.Parse(a.Logo)
						if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || !strings.HasPrefix(a.Logo, "/") || strings.HasPrefix(a.Logo, "//") || strings.ContainsAny(a.Logo, "\\%") {
							return false
						}
					}
				} else if a.Type != "roomName" && (a.Organization != "" || a.Logo != "") {
					return false
				}
				roomWidget := a.Type == "room" || a.Type == "status" || a.Type == "upcoming"
				identifiedWidget := roomWidget || a.Type == "roomName"
				if a.Type == "roomName" && (strings.TrimSpace(a.RoomName) == "" || len(a.RoomName) > 128 || strings.Trim(a.RoomName, " \\t") != a.RoomName) || a.Type != "roomName" && a.RoomName != "" {
					return false
				}
				if identifiedWidget {
					if !widgetID.MatchString(a.ID) || a.RoomID < 0 || a.RoomID > 9007199254740991 || !roomWidget && a.RoomID != 0 {
						return false
					}
					key = a.ID
				} else if a.ID != "" || a.RoomID != 0 || a.RoomName != "" {
					return false
				}
				if a.Text != "" || a.Color != "" || a.FontSize != 0 || a.Margin != 0 ||
					!validHexOpt(a.BgColor) || !validHexOpt(a.TextColor) || !validHexOpt(a.AccentColor) ||
					a.FontScale < 0 || a.FontScale > 250 || (a.FontScale > 0 && a.FontScale < 60) ||
					a.LetterSpacing < -4 || a.LetterSpacing > 20 ||
					a.Padding < 0 || a.Padding > 128 ||
					(a.Align != "" && a.Align != "left" && a.Align != "center" && a.Align != "right") ||
					(a.VAlign != "" && a.VAlign != "top" && a.VAlign != "center" && a.VAlign != "bottom") ||
					(a.SubLayout != "" && a.SubLayout != "default" && a.SubLayout != "reverse" && a.SubLayout != "compact") ||
					!validHideParts(a.Type, a.HideParts) ||
					!validPartStyles(a.Type, a.PartStyles) {
					return false
				}
			case "text":
				if a.RoomID != 0 || !layerID.MatchString(a.ID) || len(a.Text) > 512 || a.Color != "" ||
					!validHexOpt(a.BgColor) || !validHexOpt(a.TextColor) || a.AccentColor != "" ||
					a.FontScale != 0 || a.SubLayout != "" || len(a.HideParts) > 0 || len(a.PartStyles) > 0 ||
					a.LetterSpacing < -4 || a.LetterSpacing > 20 ||
					a.FontSize < 0 || a.FontSize > 256 || (a.FontSize > 0 && a.FontSize < 8) ||
					a.Padding < 0 || a.Padding > 128 || a.Margin < 0 || a.Margin > 128 ||
					(a.Align != "" && a.Align != "left" && a.Align != "center" && a.Align != "right") ||
					(a.VAlign != "" && a.VAlign != "top" && a.VAlign != "center" && a.VAlign != "bottom") {
					return false
				}
				key = a.ID
			case "rectangle":
				if a.RoomID != 0 || !layerID.MatchString(a.ID) || !layerColor.MatchString(a.Color) || a.Text != "" ||
					a.BgColor != "" || a.TextColor != "" || a.AccentColor != "" ||
					a.FontSize != 0 || a.FontScale != 0 || a.LetterSpacing != 0 ||
					a.Padding != 0 || a.Margin != 0 || a.Align != "" || a.VAlign != "" ||
					a.SubLayout != "" || len(a.HideParts) > 0 || len(a.PartStyles) > 0 {
					return false
				}
				key = a.ID
			default:
				return false
			}
			if seen[key] || a.X < 0 || a.Y < 0 || a.W < 1 || a.H < 1 || a.X >= maxCols || a.Y >= maxRows || a.W > maxCols-a.X || a.H > maxRows-a.Y {
				return false
			}
			seen[key] = true
		}
		return true
	}
	return validate(c.Blocks, maxCols, maxRows, 1)
}

func walkDisplayBlocks(blocks []displayBlock, visit func(*displayBlock) error) error {
	for i := range blocks {
		if err := visit(&blocks[i]); err != nil {
			return err
		}
		if err := walkDisplayBlocks(blocks[i].Children, visit); err != nil {
			return err
		}
	}
	return nil
}

func registerDisplayHandlersWithReadPool(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck, timezone *time.Location) {
	presence := newPresenceCache(timezone)
	registerPresenceTestHandler(mux, readDB, post, session, presence)
	idOf := func(r *http.Request) (int64, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if id <= 0 {
			return 0, errors.New("invalid id")
		}
		return id, err
	}
	mux.HandleFunc("GET /api/devices/{id}/display", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		_, username, _, ok := session(w, r)
		if !ok {
			return
		}
		var allowed bool
		err := readDB.QueryRow(`SELECT is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('devices.read','devices.link.read','devices.manage','displays.manage')) FROM users WHERE username=? AND active=1`, username).Scan(&allowed)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		id, err := idOf(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		var raw string
		err = readDB.QueryRow("SELECT display_config FROM devices WHERE id=? AND revoked=0", id).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		c, err := readDisplayConfig(raw)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if config := findPresenceConfig(c); config != nil {
			config.HasBearerToken = config.HasBearerToken || config.EncryptedBearerToken != ""
			config.EncryptedBearerToken = ""
			config.BearerToken = nil
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(c)
	})
	mux.HandleFunc("POST /api/devices/{id}/display", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		id, err := idOf(r)
		var c displayConfig
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		d.DisallowUnknownFields()
		if err != nil || d.Decode(&c) != nil || d.Decode(&struct{}{}) != io.EOF || !validDisplayConfig(c) {
			http.Error(w, "invalid request", 400)
			return
		}
		if c.Width > 0 {
			c.Cols, c.Rows = gridForResolution(c.Width, c.Height)
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		var actor int64
		var allowed bool
		err = tx.QueryRow(`SELECT users.id, users.is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission='displays.manage') FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.csrf=? AND sessions.expires>? AND users.active=1`, tokenHash(token), tokenHash(token), tokenHash(token), csrf, time.Now().Unix()).Scan(&actor, &allowed)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if !allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var previousRaw string
		err = tx.QueryRow("SELECT display_config FROM devices WHERE id=? AND revoked=0", id).Scan(&previousRaw)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		previous, err := readDisplayConfig(previousRaw)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		previousPresence, candidatePresence := findPresenceConfig(previous), findPresenceConfig(c)
		if candidatePresence != nil && candidatePresence.EncryptedBearerToken != "" {
			http.Error(w, "invalid request", 400)
			return
		}
		oldSource, newSource := "", ""
		if previousPresence != nil {
			oldSource = previousPresence.URL
		}
		if candidatePresence != nil {
			newSource = candidatePresence.URL
		}
		tokenChanged := candidatePresence != nil && candidatePresence.BearerToken != nil
		if oldSource != newSource || tokenChanged || candidatePresence != nil && (previousPresence == nil || candidatePresence.IntervalSeconds != previousPresence.IntervalSeconds || !samePresenceEmployees(candidatePresence, previousPresence)) {
			var admin bool
			if err := tx.QueryRow("SELECT is_admin FROM users WHERE id=? AND active=1", actor).Scan(&admin); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if !admin {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		// Never reuse credentials for a changed destination without explicit replacement/clear.
		if candidatePresence != nil && (previousPresence != nil && (previousPresence.HasBearerToken || previousPresence.EncryptedBearerToken != "")) && oldSource != newSource && !tokenChanged {
			http.Error(w, "replace or clear source credential when changing URL", http.StatusBadRequest)
			return
		}
		if candidatePresence != nil {
			candidatePresence.HasBearerToken = false
			if previousPresence != nil {
				candidatePresence.EncryptedBearerToken = previousPresence.EncryptedBearerToken
				candidatePresence.HasBearerToken = previousPresence.HasBearerToken || previousPresence.EncryptedBearerToken != ""
			}
			if tokenChanged {
				candidatePresence.EncryptedBearerToken = ""
				candidatePresence.HasBearerToken = *candidatePresence.BearerToken != ""
				if candidatePresence.HasBearerToken {
					sealed, err := sealPresenceToken(id, newSource, *candidatePresence.BearerToken)
					if err != nil {
						http.Error(w, "source credential storage unavailable", http.StatusServiceUnavailable)
						return
					}
					candidatePresence.EncryptedBearerToken = hex.EncodeToString(sealed)
				}
			}
			candidatePresence.BearerToken = nil
		}
		raw, err := json.Marshal(c)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if previous.Version == 2 && c.Version != 2 {
			http.Error(w, "version conflict", http.StatusConflict)
			return
		}
		oldRooms := make(map[string]displayBlock)
		_ = walkDisplayBlocks(previous.Blocks, func(block *displayBlock) error {
			if block.RoomID > 0 {
				oldRooms[block.ID] = *block
			}
			return nil
		})
		err = walkDisplayBlocks(c.Blocks, func(block *displayBlock) error {
			old := oldRooms[block.ID]
			if block.RoomID == 0 || old.RoomID == block.RoomID && old.Type == block.Type {
				return nil
			}
			var active bool
			err := tx.QueryRow("SELECT active FROM rooms WHERE id=?", block.RoomID).Scan(&active)
			if errors.Is(err, sql.ErrNoRows) || err == nil && !active {
				return errors.New("invalid room")
			}
			return err
		})
		if err != nil {
			if err.Error() == "invalid room" {
				http.Error(w, "invalid room", 400)
			} else {
				http.Error(w, "internal error", 500)
			}
			return
		}

		if c.Version == 2 {
			if old := findPresenceConfig(previous); old != nil {
				old.BearerToken = nil
				old.EncryptedBearerToken = ""
				backup, err := json.Marshal(previous)
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				previousRaw = string(backup)
			}
			if _, err = tx.Exec("INSERT INTO display_config_backups(device_id,display_config) VALUES(?,?) ON CONFLICT(device_id) DO NOTHING", id, previousRaw); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
		}
		result, err := tx.Exec("UPDATE devices SET display_config=? WHERE id=? AND revoked=0", string(raw), id)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		n, err := result.RowsAffected()
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if n == 0 {
			http.NotFound(w, r)
			return
		}
		if tx.Commit() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		publishScheduleChange(db)
		w.WriteHeader(204)
	}))
	mux.HandleFunc("GET /api/display/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		value := r.PathValue("id")
		if len(value) != 32 || strings.Trim(value, "0123456789abcdef") != "" {
			http.NotFound(w, r)
			return
		}
		tx, err := readDB.BeginTx(r.Context())
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = tx.Rollback() }()
		var raw, language, name string
		var deviceID int64
		err = tx.QueryRow("SELECT id,display_config,language,name FROM devices WHERE public_id=? AND revoked=0", value).Scan(&deviceID, &raw, &language, &name)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		c, err := readDisplayConfig(raw)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		now := time.Now().Unix()
		rooms := make(map[string]publicRoom)
		_ = walkDisplayBlocks(c.Blocks, func(block *displayBlock) error {
			if block.RoomID > 0 {
				key := strconv.FormatInt(block.RoomID, 10)
				if _, ok := rooms[key]; !ok {
					rooms[key] = loadPublicRoom(tx, block.RoomID, now)
				}
			}
			return nil
		})
		if err = tx.Commit(); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		config := findPresenceConfig(c)
		if config != nil {
			token, err := storedPresenceToken(deviceID, config)
			if err != nil {
				// Credential failure must not fall back to an unauthenticated request.
				config = nil
			} else {
				config.sourceToken = token
			}
		}
		presenceData := presence.snapshot(config, time.Unix(now, 0))
		hidePresenceSource(&c)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Presence *presenceSnapshot     `json:"presence"`
			Config   displayConfig         `json:"config"`
			Language string                `json:"language"`
			Name     string                `json:"name"`
			Now      int64                 `json:"now"`
			Rooms    map[string]publicRoom `json:"rooms"`
		}{presenceData, c, language, name, now, rooms})
	})
}
