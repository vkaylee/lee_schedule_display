package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"lee_schedule_display/recurrence"
)

const seriesPreviewLimit = 100
const seriesPreviewOccurrenceLimit = 100
const maxSeriesExceptions = 1000

type seriesPreviewConflict struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id,omitempty"`
	RoomID    int64  `json:"room_id"`
	Starts    int64  `json:"starts"`
	Ends      int64  `json:"ends"`
	Title     string `json:"title,omitempty"`
	Organizer string `json:"organizer,omitempty"`
	Private   bool   `json:"private"`
}

type seriesPreviewOccurrence struct {
	OriginalStarts int64                   `json:"original_starts"`
	Starts         int64                   `json:"starts"`
	Ends           int64                   `json:"ends"`
	RoomID         int64                   `json:"room_id"`
	Action         string                  `json:"action,omitempty"`
	Conflicts      []seriesPreviewConflict `json:"conflicts"`
}

type seriesPreviewResult struct {
	CheckedFrom      int64                     `json:"checked_from"`
	CheckedThrough   int64                     `json:"checked_through"`
	TotalOccurrences int                       `json:"total_occurrences"`
	Unbounded        bool                      `json:"unbounded"`
	ScanUnhealthy    bool                      `json:"scan_unhealthy"`
	Occurrences      []seriesPreviewOccurrence `json:"occurrences"`
	Truncated        bool                      `json:"truncated"`
}

type resolvedSeriesOccurrence struct {
	originalStarts int64
	roomID         int64
	starts         int64
	ends           int64
	action         string // "", "skip", "override"
}

type seriesWindow struct {
	occurrences []recurrence.Occurrence
	anchor      time.Time
	horizon     time.Time
	from        time.Time
	end         time.Time
	unbounded   bool
}

func validateSeriesInputCore(b booking, rule recurrence.Rule) error {
	if b.RoomID <= 0 || b.Title == "" || strings.TrimSpace(b.Title) != b.Title || len(b.Title) > 256 || b.Organizer == "" || strings.TrimSpace(b.Organizer) != b.Organizer || len(b.Organizer) > 128 || rule.Start.Nanosecond() != 0 || rule.Duration%time.Second != 0 || rule.Location == nil {
		return errSeriesInvalid
	}
	return nil
}

func expandSeriesWindow(rule recurrence.Rule) (seriesWindow, error) {
	anchor := time.Now().In(rule.Location).Truncate(time.Second)
	if rule.Start.After(anchor) {
		anchor = rule.Start.In(rule.Location)
	}
	horizon := anchor.AddDate(1, 0, 0)
	unbounded := rule.Count == 0 && rule.Until.IsZero()
	end := time.Date(2401, 1, 2, 0, 0, 0, 0, time.UTC).Add(recurrence.MaxDuration)
	from := rule.Start
	if unbounded {
		if horizon.After(time.Date(2401, 1, 1, 0, 0, 0, 0, time.UTC)) {
			return seriesWindow{}, recurrence.ErrLimit
		}
		from = anchor
		end = horizon
	} else if err := recurrence.ValidateForStorage(rule); err != nil {
		return seriesWindow{}, err
	}
	occurrences, err := recurrence.Expand(rule, from, end)
	if err != nil {
		return seriesWindow{}, err
	}
	if len(occurrences) == 0 {
		return seriesWindow{}, errSeriesInvalid
	}
	return seriesWindow{
		occurrences: occurrences,
		anchor:      anchor,
		horizon:     horizon,
		from:        from,
		end:         end,
		unbounded:   unbounded,
	}, nil
}

func resolveSeriesExceptions(b booking, occurrences []recurrence.Occurrence, exceptions []seriesExceptionInput) ([]resolvedSeriesOccurrence, map[int64]bool, bool, error) {
	if len(exceptions) > maxSeriesExceptions {
		return nil, nil, false, errSeriesInvalid
	}
	if len(exceptions) == 0 {
		for i := 1; i < len(occurrences); i++ {
			if occurrences[i].Start.Before(occurrences[i-1].End) {
				return nil, nil, false, errSeriesConflict
			}
		}
		resolved := make([]resolvedSeriesOccurrence, len(occurrences))
		for i, o := range occurrences {
			s := o.Start.Unix()
			resolved[i] = resolvedSeriesOccurrence{originalStarts: s, roomID: b.RoomID, starts: s, ends: o.End.Unix()}
		}
		return resolved, map[int64]bool{b.RoomID: true}, false, nil
	}

	excByOrig := make(map[int64]seriesExceptionInput, len(exceptions))
	rooms := map[int64]bool{b.RoomID: true}
	for _, ex := range exceptions {
		if _, dup := excByOrig[ex.OriginalStarts]; dup {
			return nil, nil, false, errSeriesInvalid
		}
		switch ex.Action {
		case "skip":
			if ex.RoomID != 0 || ex.Starts != 0 || ex.Ends != 0 {
				return nil, nil, false, errSeriesInvalid
			}
		case "override":
			if ex.RoomID <= 0 || ex.Starts < 0 || ex.Ends <= ex.Starts || ex.Ends > 253402300799 {
				return nil, nil, false, errSeriesInvalid
			}
			rooms[ex.RoomID] = true
		default:
			return nil, nil, false, errSeriesInvalid
		}
		excByOrig[ex.OriginalStarts] = ex
	}

	resolved := make([]resolvedSeriesOccurrence, len(occurrences))
	occSeen := make(map[int64]bool, len(occurrences))
	activeCount := 0
	for i, o := range occurrences {
		s := o.Start.Unix()
		occSeen[s] = true
		if ex, ok := excByOrig[s]; ok {
			if ex.Action == "skip" {
				resolved[i] = resolvedSeriesOccurrence{originalStarts: s, roomID: b.RoomID, starts: s, ends: o.End.Unix(), action: "skip"}
				continue
			}
			resolved[i] = resolvedSeriesOccurrence{originalStarts: s, roomID: ex.RoomID, starts: ex.Starts, ends: ex.Ends, action: "override"}
			activeCount++
			continue
		}
		resolved[i] = resolvedSeriesOccurrence{originalStarts: s, roomID: b.RoomID, starts: s, ends: o.End.Unix()}
		activeCount++
	}
	for orig := range excByOrig {
		if !occSeen[orig] {
			return nil, nil, false, errSeriesInvalid
		}
	}
	if activeCount == 0 {
		return nil, nil, false, errSeriesInvalid
	}

	type activeSlot struct {
		roomID int64
		starts int64
		ends   int64
	}
	active := make([]activeSlot, 0, activeCount)
	for _, r := range resolved {
		if r.action != "skip" {
			active = append(active, activeSlot{roomID: r.roomID, starts: r.starts, ends: r.ends})
		}
	}
	sort.Slice(active, func(i, j int) bool {
		if active[i].roomID != active[j].roomID {
			return active[i].roomID < active[j].roomID
		}
		if active[i].starts != active[j].starts {
			return active[i].starts < active[j].starts
		}
		return active[i].ends < active[j].ends
	})
	selfOverlap := false
	for i := 1; i < len(active); i++ {
		if active[i].roomID == active[i-1].roomID && active[i].starts < active[i-1].ends {
			selfOverlap = true
			break
		}
	}
	return resolved, rooms, selfOverlap, nil
}

func validateActiveRoomsTx(tx *sql.Tx, rooms map[int64]bool) error {
	for rID := range rooms {
		var active bool
		if err := tx.QueryRow("SELECT active FROM rooms WHERE id=?", rID).Scan(&active); errors.Is(err, sql.ErrNoRows) || err == nil && !active {
			return errSeriesInvalid
		} else if err != nil {
			return err
		}
	}
	return nil
}

func materializeResolvedRoomsTx(tx *sql.Tx, w seriesWindow, primaryRoom int64, resolved []resolvedSeriesOccurrence) error {
	minAllowed := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	clampFrom := func(t time.Time) time.Time {
		if t.Before(minAllowed) {
			return minAllowed
		}
		return t
	}
	primaryFrom, primaryThrough := w.anchor.Add(-recurrence.MaxDuration), w.horizon
	if !w.unbounded {
		primaryFrom = w.occurrences[0].Start.Add(-recurrence.MaxDuration)
		primaryThrough = w.occurrences[len(w.occurrences)-1].End
	} else if w.occurrences[len(w.occurrences)-1].End.After(primaryThrough) {
		primaryThrough = w.occurrences[len(w.occurrences)-1].End
	}
	type bounds struct{ from, through time.Time }
	perRoom := map[int64]bounds{
		primaryRoom: {from: clampFrom(primaryFrom), through: primaryThrough},
	}
	for _, r := range resolved {
		if r.action != "override" {
			continue
		}
		ovFrom := clampFrom(time.Unix(r.starts, 0).Add(-recurrence.MaxDuration))
		ovThrough := time.Unix(r.ends, 0)
		b, exists := perRoom[r.roomID]
		if !exists {
			perRoom[r.roomID] = bounds{from: ovFrom, through: ovThrough}
			continue
		}
		if ovFrom.Before(b.from) {
			b.from = ovFrom
		}
		if ovThrough.After(b.through) {
			b.through = ovThrough
		}
		perRoom[r.roomID] = b
	}
	roomIDs := make([]int64, 0, len(perRoom))
	for rID := range perRoom {
		roomIDs = append(roomIDs, rID)
	}
	sort.Slice(roomIDs, func(i, j int) bool { return roomIDs[i] < roomIDs[j] })
	for _, rID := range roomIDs {
		b := perRoom[rID]
		if err := materializeUnboundedRoomTx(tx, b.from, b.through, rID); err != nil {
			return err
		}
	}
	return nil
}

func checkScanUnhealthyTx(tx *sql.Tx, rooms map[int64]bool) (bool, error) {
	var last sql.NullInt64
	var failed bool
	if err := tx.QueryRow("SELECT last_success,failed FROM conflict_scan_status WHERE id=1").Scan(&last, &failed); err != nil {
		return false, err
	}
	now := time.Now().Unix()
	if failed || !last.Valid || now < last.Int64 || now-last.Int64 > 7200 {
		return true, nil
	}
	for rID := range rooms {
		var rLast sql.NullInt64
		var rFailed sql.NullBool
		err := tx.QueryRow("SELECT last_success,failed FROM room_scan_status WHERE room_id=?", rID).Scan(&rLast, &rFailed)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return false, err
		}
		if rFailed.Bool || !rLast.Valid || now < rLast.Int64 || now-rLast.Int64 > 7200 {
			return true, nil
		}
	}
	return false, nil
}

func buildPreviewResultTx(tx *sql.Tx, b booking, w seriesWindow, resolved []resolvedSeriesOccurrence, scanUnhealthy bool) (seriesPreviewResult, error) {
	checkedFrom := w.anchor.Unix()
	checkedThrough := w.horizon.Unix()
	if !w.unbounded {
		checkedFrom = w.occurrences[0].Start.Unix()
		checkedThrough = w.occurrences[len(w.occurrences)-1].End.Unix()
	}
	result := seriesPreviewResult{
		CheckedFrom:      checkedFrom,
		CheckedThrough:   checkedThrough,
		TotalOccurrences: len(resolved),
		Unbounded:        w.unbounded,
		ScanUnhealthy:    scanUnhealthy,
		Occurrences:      make([]seriesPreviewOccurrence, 0, min(len(resolved), seriesPreviewOccurrenceLimit)),
	}
	for i, r := range resolved {
		if r.action == "skip" {
			continue
		}
		item := seriesPreviewOccurrence{
			OriginalStarts: r.originalStarts,
			Starts:         r.starts,
			Ends:           r.ends,
			RoomID:         r.roomID,
			Action:         r.action,
			Conflicts:      []seriesPreviewConflict{},
		}
		for j, other := range resolved {
			if i == j || other.action == "skip" || other.roomID != r.roomID {
				continue
			}
			if r.starts < other.ends && r.ends > other.starts {
				if len(item.Conflicts) == seriesPreviewLimit {
					result.Truncated = true
					break
				}
				c := seriesPreviewConflict{
					Kind:      "self",
					RoomID:    other.roomID,
					Starts:    other.starts,
					Ends:      other.ends,
					Title:     b.Title,
					Organizer: b.Organizer,
					Private:   b.Private,
				}
				if c.Private {
					c.Title, c.Organizer = "", ""
				}
				item.Conflicts = append(item.Conflicts, c)
			}
		}
		rows, queryErr := tx.Query(`SELECT 'booking',b.id,b.room_id,b.starts,b.ends,b.title,b.organizer,b.private FROM bookings b WHERE b.room_id=? AND b.canceled=0 AND b.starts<? AND b.ends>? UNION ALL SELECT 'series',s.id,COALESCE(o.room_id,s.room_id),o.starts,o.ends,CASE WHEN s.private=1 AND o.title IS NULL THEN '' ELSE COALESCE(o.title,s.title) END,CASE WHEN s.private=1 AND o.organizer IS NULL THEN '' ELSE COALESCE(o.organizer,s.organizer) END,COALESCE(o.private,s.private) FROM booking_series s JOIN series_occurrences o ON o.series_id=s.id WHERE s.canceled=0 AND o.canceled=0 AND COALESCE(o.room_id,s.room_id)=? AND o.starts<? AND o.ends>? ORDER BY 4 LIMIT ?`, r.roomID, r.ends, r.starts, r.roomID, r.ends, r.starts, seriesPreviewLimit+1)
		if queryErr != nil {
			return seriesPreviewResult{}, queryErr
		}
		for rows.Next() {
			var c seriesPreviewConflict
			if err := rows.Scan(&c.Kind, &c.ID, &c.RoomID, &c.Starts, &c.Ends, &c.Title, &c.Organizer, &c.Private); err != nil {
				rows.Close()
				return seriesPreviewResult{}, err
			}
			if c.Private {
				c.ID, c.Title, c.Organizer = 0, "", ""
			}
			if len(item.Conflicts) == seriesPreviewLimit {
				result.Truncated = true
				break
			}
			item.Conflicts = append(item.Conflicts, c)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return seriesPreviewResult{}, err
		}
		if err := rows.Close(); err != nil {
			return seriesPreviewResult{}, err
		}
		if len(item.Conflicts) > 0 {
			if len(result.Occurrences) < seriesPreviewOccurrenceLimit {
				result.Occurrences = append(result.Occurrences, item)
			} else {
				result.Truncated = true
			}
		}
	}
	return result, nil
}

func previewSeries(db *sql.DB, token, csrf string, b booking, rule recurrence.Rule) (seriesPreviewResult, error) {
	return previewSeriesWithExceptions(db, token, csrf, b, rule, nil)
}

func previewSeriesWithExceptions(db *sql.DB, token, csrf string, b booking, rule recurrence.Rule, exceptions []seriesExceptionInput) (seriesPreviewResult, error) {
	if err := validateSeriesInputCore(b, rule); err != nil {
		return seriesPreviewResult{}, err
	}
	w, err := expandSeriesWindow(rule)
	if err != nil {
		return seriesPreviewResult{}, err
	}
	resolved, rooms, selfOverlap, err := resolveSeriesExceptions(b, w.occurrences, exceptions)
	if err != nil {
		return seriesPreviewResult{}, err
	}
	if selfOverlap && len(exceptions) == 0 {
		return seriesPreviewResult{}, errSeriesConflict
	}
	tx, err := db.Begin()
	if err != nil {
		return seriesPreviewResult{}, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
		return seriesPreviewResult{}, err
	}
	var actor int64
	if err = tx.QueryRow("SELECT users.id FROM sessions JOIN users ON users.id=sessions.user_id WHERE sessions.token_hash=? AND sessions.csrf=? AND sessions.expires>? AND users.active=1", tokenHash(token), csrf, time.Now().Unix()).Scan(&actor); errors.Is(err, sql.ErrNoRows) {
		return seriesPreviewResult{}, errSeriesUnauthorized
	} else if err != nil {
		return seriesPreviewResult{}, err
	}
	if err = validateActiveRoomsTx(tx, rooms); err != nil {
		return seriesPreviewResult{}, err
	}
	if err = materializeResolvedRoomsTx(tx, w, b.RoomID, resolved); err != nil {
		return seriesPreviewResult{}, err
	}
	scanUnhealthy, err := checkScanUnhealthyTx(tx, rooms)
	if err != nil {
		return seriesPreviewResult{}, err
	}
	return buildPreviewResultTx(tx, b, w, resolved, scanUnhealthy)
}

func registerSeriesPreview(mux *http.ServeMux, db *sql.DB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck, zone *time.Location) {
	mux.HandleFunc("POST /api/series/preview", post(func(w http.ResponseWriter, r *http.Request) {
		token, username, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var allowed bool
		err := db.QueryRow(`SELECT is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('bookings.read','bookings.private.read','bookings.manage')) FROM users WHERE username=? AND active=1`, username).Scan(&allowed)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var x seriesInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 131072))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&x) != nil || decoder.Decode(&struct{}{}) != io.EOF || x.Starts < 0 || x.Starts > 253402300799 || x.Duration <= 0 || x.Duration > int64(recurrence.MaxDuration/time.Second) || x.IdempotencyKey != "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		rule := recurrence.Rule{Start: time.Unix(x.Starts, 0), Location: zone, Frequency: x.Frequency, Interval: x.Interval, Weekdays: x.Weekdays, MonthDay: x.MonthDay, Nth: x.Nth, NthWeekday: x.NthWeekday, Count: x.Count, Duration: time.Duration(x.Duration) * time.Second}
		if x.Until != "" {
			var err error
			rule.Until, err = time.Parse("2006-01-02", x.Until)
			if err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
		}
		result, err := previewSeriesWithExceptions(db, token, csrf, booking{RoomID: x.RoomID, Title: x.Title, Organizer: x.Organizer, Private: x.Private}, rule, x.Exceptions)
		switch {
		case err == nil:
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(result)
		case errors.Is(err, errSeriesUnauthorized):
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		case errors.Is(err, errSeriesConflict):
			http.Error(w, "conflict", http.StatusConflict)
		case errors.Is(err, errSeriesInvalid), errors.Is(err, recurrence.ErrInvalid), errors.Is(err, recurrence.ErrLimit), errors.Is(err, recurrence.ErrUnbounded), errors.Is(err, recurrence.ErrLocalTime):
			http.Error(w, "invalid recurrence or ambiguous/nonexistent local time", http.StatusBadRequest)
		default:
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}))
}
