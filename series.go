package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"lee_schedule_display/recurrence"
)

var errSeriesConflict = errors.New("series conflict")
var errSeriesInvalid = errors.New("invalid series")
var errSeriesUnauthorized = errors.New("unauthorized")
var errSeriesForbidden = errors.New("forbidden")

type seriesExceptionInput struct {
	OriginalStarts int64  `json:"original_starts"`
	Action         string `json:"action"`
	RoomID         int64  `json:"room_id,omitempty"`
	Starts         int64  `json:"starts,omitempty"`
	Ends           int64  `json:"ends,omitempty"`
}

type seriesCreateOptions struct {
	Exceptions     []seriesExceptionInput
	IdempotencyKey string
}

func seriesCreatePayloadHash(b booking, encodedRule []byte, exceptions []seriesExceptionInput) ([]byte, error) {
	sorted := make([]seriesExceptionInput, len(exceptions))
	copy(sorted, exceptions)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].OriginalStarts < sorted[j].OriginalStarts })
	canonical, err := json.Marshal(struct {
		RoomID     int64                  `json:"room_id"`
		Title      string                 `json:"title"`
		Organizer  string                 `json:"organizer"`
		Private    bool                   `json:"private"`
		Rule       json.RawMessage        `json:"rule"`
		Exceptions []seriesExceptionInput `json:"exceptions,omitempty"`
	}{b.RoomID, b.Title, b.Organizer, b.Private, json.RawMessage(encodedRule), sorted})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(canonical)
	return sum[:], nil
}

func storeSeries(db *WriteDB, token, csrf string, b booking, rule recurrence.Rule) error {
	_, _, err := storeSeriesWithOptions(db, token, csrf, b, rule, seriesCreateOptions{})
	return err
}

func storeSeriesWithOptions(db *WriteDB, token, csrf string, b booking, rule recurrence.Rule, opts seriesCreateOptions) (seriesPreviewResult, bool, error) {
	if err := validateSeriesInputCore(b, rule); err != nil {
		return seriesPreviewResult{}, false, err
	}
	if len(opts.IdempotencyKey) > 128 || strings.TrimSpace(opts.IdempotencyKey) != opts.IdempotencyKey {
		return seriesPreviewResult{}, false, errSeriesInvalid
	}
	w, err := expandSeriesWindow(rule)
	if err != nil {
		return seriesPreviewResult{}, false, err
	}
	resolved, rooms, selfOverlap, err := resolveSeriesExceptions(b, w.occurrences, opts.Exceptions)
	if err != nil {
		return seriesPreviewResult{}, false, err
	}
	if selfOverlap && len(opts.Exceptions) == 0 {
		return seriesPreviewResult{}, false, errSeriesConflict
	}
	encoded, err := json.Marshal(struct {
		Rule     recurrence.Rule `json:"rule"`
		Location string          `json:"location"`
	}{rule, rule.Location.String()})
	if err != nil {
		return seriesPreviewResult{}, false, err
	}
	payloadHash, err := seriesCreatePayloadHash(b, encoded, opts.Exceptions)
	if err != nil {
		return seriesPreviewResult{}, false, err
	}

	tx, err := db.Begin()
	if err != nil {
		return seriesPreviewResult{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
		return seriesPreviewResult{}, false, err
	}
	actor, allowed, err := txActorPermission(tx, token, csrf, "bookings.manage")
	if errors.Is(err, sql.ErrNoRows) {
		return seriesPreviewResult{}, false, errSeriesUnauthorized
	} else if err != nil {
		return seriesPreviewResult{}, false, err
	}
	if !allowed {
		return seriesPreviewResult{}, false, errSeriesForbidden
	}
	if opts.IdempotencyKey != "" {
		var storedHash []byte
		err = tx.QueryRow("SELECT payload_hash FROM series_creation_keys WHERE actor_id=? AND idempotency_key=?", actor, opts.IdempotencyKey).Scan(&storedHash)
		if err == nil {
			if !bytes.Equal(storedHash, payloadHash) {
				return seriesPreviewResult{}, false, errSeriesConflict
			}
			return seriesPreviewResult{}, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return seriesPreviewResult{}, false, err
		}
	}
	if err = validateActiveRoomsTx(tx, rooms); err != nil {
		return seriesPreviewResult{}, false, err
	}
	if err = materializeResolvedRoomsTx(tx, w, b.RoomID, resolved); err != nil {
		return seriesPreviewResult{}, false, err
	}

	if selfOverlap {
		scanUnhealthy, scanErr := checkScanUnhealthyTx(tx, rooms)
		if scanErr != nil {
			return seriesPreviewResult{}, false, scanErr
		}
		preview, prevErr := buildPreviewResultTx(tx, b, w, resolved, scanUnhealthy)
		if prevErr != nil {
			return seriesPreviewResult{}, false, prevErr
		}
		return preview, true, errSeriesConflict
	}

	if preview, hasPreview, err := checkSeriesConflictsTx(tx, b, w, resolved, rooms, opts.Exceptions); err != nil {
		return preview, hasPreview, err
	}
	if err = insertSeriesTx(tx, actor, b, encoded, payloadHash, w, resolved, opts.IdempotencyKey); err != nil {
		return seriesPreviewResult{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return seriesPreviewResult{}, false, err
	}
	publishScheduleChange(db)
	return seriesPreviewResult{}, false, nil
}

func checkSeriesConflictsTx(tx *sql.Tx, b booking, w seriesWindow, resolved []resolvedSeriesOccurrence, rooms map[int64]bool, exceptions []seriesExceptionInput) (seriesPreviewResult, bool, error) {
	if _, err := tx.Exec("CREATE TEMP TABLE pending_occurrences(room_id INTEGER NOT NULL, starts INTEGER NOT NULL, ends INTEGER NOT NULL, is_exc INTEGER NOT NULL)"); err != nil {
		return seriesPreviewResult{}, false, err
	}
	activeEntries := make([]resolvedSeriesOccurrence, 0, len(resolved))
	for _, r := range resolved {
		if r.action != "skip" {
			activeEntries = append(activeEntries, r)
		}
	}
	for i := 0; i < len(activeEntries); {
		var query strings.Builder
		query.WriteString("INSERT INTO pending_occurrences VALUES ")
		args := make([]any, 0, 800)
		for n := 0; i < len(activeEntries) && n < 200; n++ {
			if n > 0 {
				query.WriteByte(',')
			}
			query.WriteString("(?,?,?,?)")
			isExc := 0
			if activeEntries[i].action == "override" {
				isExc = 1
			}
			args = append(args, activeEntries[i].roomID, activeEntries[i].starts, activeEntries[i].ends, isExc)
			i++
		}
		if _, err := tx.Exec(query.String(), args...); err != nil {
			return seriesPreviewResult{}, false, err
		}
	}
	var conflict bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM pending_occurrences p JOIN bookings b ON b.room_id=p.room_id AND b.canceled=0 AND b.starts<p.ends AND b.ends>p.starts UNION ALL SELECT 1 FROM pending_occurrences p JOIN booking_series s ON s.canceled=0 JOIN series_occurrences o ON o.series_id=s.id AND COALESCE(o.room_id,s.room_id)=p.room_id AND o.canceled=0 AND o.starts<p.ends AND o.ends>p.starts WHERE p.is_exc=1 OR o.version>1 OR (p.starts<? AND p.ends>? AND o.starts<? AND o.ends>?) OR (p.starts<s.checked_through AND o.starts<s.checked_through))`, w.horizon.Unix(), w.anchor.Unix(), w.horizon.Unix(), w.anchor.Unix()).Scan(&conflict)
	if err != nil {
		return seriesPreviewResult{}, false, err
	}
	if conflict {
		if len(exceptions) > 0 {
			scanUnhealthy, scanErr := checkScanUnhealthyTx(tx, rooms)
			if scanErr != nil {
				return seriesPreviewResult{}, false, scanErr
			}
			preview, prevErr := buildPreviewResultTx(tx, b, w, resolved, scanUnhealthy)
			if prevErr != nil {
				return seriesPreviewResult{}, false, prevErr
			}
			return preview, true, errSeriesConflict
		}
		return seriesPreviewResult{}, false, errSeriesConflict
	}
	if _, err = tx.Exec("DROP TABLE pending_occurrences"); err != nil {
		return seriesPreviewResult{}, false, err
	}
	return seriesPreviewResult{}, false, nil
}

func insertSeriesTx(tx *sql.Tx, actor int64, b booking, encoded, payloadHash []byte, w seriesWindow, resolved []resolvedSeriesOccurrence, idempotencyKey string) error {
	result, err := tx.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id,checked_through) VALUES(?,?,?,?,?,?,?)", b.RoomID, b.Title, b.Organizer, b.Private, string(encoded), actor, w.horizon.Unix())
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	for i := 0; i < len(resolved); {
		var query strings.Builder
		query.WriteString("INSERT INTO series_occurrences(series_id,original_starts,starts,ends,canceled,skipped,room_id) VALUES ")
		args := make([]any, 0, 700)
		for n := 0; i < len(resolved) && n < 100; n++ {
			if n > 0 {
				query.WriteByte(',')
			}
			query.WriteString("(?,?,?,?,?,?,?)")
			r := resolved[i]
			canceled, skipped := 0, 0
			var roomArg any
			switch r.action {
			case "skip":
				canceled, skipped = 1, 1
			case "override":
				roomArg = r.roomID
			}
			args = append(args, id, r.originalStarts, r.starts, r.ends, canceled, skipped, roomArg)
			i++
		}
		if _, err = tx.Exec(query.String(), args...); err != nil {
			return err
		}
	}
	nowUnix := time.Now().Unix()
	for idx, r := range resolved {
		if r.action == "skip" || r.action == "override" {
			var detail string
			if r.action == "override" && idx < len(w.occurrences) {
				detail = encodeScheduleDiff(tx, b.RoomID, b.Title, b.Organizer, b.Private, r.originalStarts, w.occurrences[idx].End.Unix(), r.roomID, b.Title, b.Organizer, b.Private, r.starts, r.ends)
			}
			if _, err = tx.Exec("INSERT INTO occurrence_audit(actor_id,series_id,original_starts,action,detail,created_at) VALUES(?,?,?,?,?,?)", actor, id, r.originalStarts, r.action, detail, nowUnix); err != nil {
				return err
			}
		}
	}
	if w.unbounded {
		if _, err = tx.Exec("INSERT INTO materialization_coverage(series_id,starts,ends) VALUES(?,?,?)", id, w.anchor.Unix(), w.horizon.Unix()); err != nil {
			return err
		}
	}
	if idempotencyKey != "" {
		if _, err = tx.Exec("INSERT INTO series_creation_keys(actor_id,idempotency_key,payload_hash,series_id,created_at) VALUES(?,?,?,?,?)", actor, idempotencyKey, payloadHash, id, nowUnix); err != nil {
			return err
		}
	}
	_, err = tx.Exec("INSERT INTO series_audit(actor_id,series_id,action,created_at) VALUES(?,?,'create',?)", actor, id, nowUnix)
	return err
}

type seriesInput struct {
	RoomID         int64                  `json:"room_id"`
	Title          string                 `json:"title"`
	Organizer      string                 `json:"organizer"`
	Private        bool                   `json:"private"`
	Starts         int64                  `json:"starts"`
	Duration       int64                  `json:"duration_seconds"`
	Frequency      recurrence.Frequency   `json:"frequency"`
	Interval       int                    `json:"interval"`
	Weekdays       []time.Weekday         `json:"weekdays"`
	MonthDay       int                    `json:"month_day"`
	Nth            int                    `json:"nth"`
	NthWeekday     time.Weekday           `json:"nth_weekday"`
	Until          string                 `json:"until"`
	Count          int                    `json:"count"`
	Exceptions     []seriesExceptionInput `json:"exceptions"`
	IdempotencyKey string                 `json:"idempotency_key"`
}

func registerSeriesHandlersWithReadPool(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck, zone *time.Location) {
	mux.HandleFunc("GET /api/series", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		_, username, _, ok := session(w, r)
		if !ok {
			return
		}
		var canRead, canReadPrivate bool
		err := readDB.QueryRow(`SELECT is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('bookings.read','bookings.private.read','bookings.manage')), is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('bookings.private.read','bookings.manage')) FROM users WHERE username=? AND active=1`, username).Scan(&canRead, &canReadPrivate)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if !canRead {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		rows, err := readDB.Query("SELECT s.id,s.room_id,s.title,s.organizer,s.private,s.rule,COALESCE(s.checked_through,0),s.version,s.canceled,COALESCE(u.username,''),COALESCE(u.display_name,''),COALESCE(sa.action,''),COALESCE(sa.created_at,0),COALESCE(su.username,''),COALESCE(su.display_name,''),o.starts,o.ends,o.original_starts,o.version,o.canceled,o.skipped,COALESCE(o.room_id,s.room_id),COALESCE(o.title,s.title),COALESCE(o.organizer,s.organizer),COALESCE(o.private,s.private),o.title IS NULL,o.organizer IS NULL,COALESCE(oa.action,''),COALESCE(oa.created_at,0),COALESCE(ou.username,''),COALESCE(ou.display_name,'') FROM booking_series s LEFT JOIN users u ON u.id=s.actor_id LEFT JOIN series_audit sa ON sa.id=(SELECT id FROM series_audit WHERE series_id=s.id AND action!='create' ORDER BY created_at DESC, id DESC LIMIT 1) LEFT JOIN users su ON su.id=sa.actor_id JOIN series_occurrences o ON o.series_id=s.id LEFT JOIN occurrence_audit oa ON oa.id=(SELECT id FROM occurrence_audit WHERE series_id=s.id AND original_starts=o.original_starts ORDER BY created_at DESC, id DESC LIMIT 1) LEFT JOIN users ou ON ou.id=oa.actor_id ORDER BY s.id,o.starts")
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = rows.Close() }()
		type occurrence struct {
			Starts               int64  `json:"starts"`
			Ends                 int64  `json:"ends"`
			Original             int64  `json:"original_starts"`
			Version              int64  `json:"version"`
			Canceled             bool   `json:"canceled"`
			Skipped              bool   `json:"skipped"`
			RoomID               int64  `json:"room_id"`
			Title                string `json:"title"`
			Organizer            string `json:"organizer"`
			Private              bool   `json:"private"`
			CreatedByUsername    string `json:"created_by_username"`
			CreatedByDisplayName string `json:"created_by_display_name"`
			LastAction           string `json:"last_action,omitempty"`
			LastActionAt         int64  `json:"last_action_at,omitempty"`
			LastActorUsername    string `json:"last_actor_username,omitempty"`
			LastActorDisplayName string `json:"last_actor_display_name,omitempty"`
		}
		type item struct {
			Occurrences          []occurrence    `json:"occurrences"`
			CheckedThrough       int64           `json:"checked_through"`
			Version              int64           `json:"version"`
			Canceled             bool            `json:"canceled"`
			ID                   int64           `json:"id"`
			RoomID               int64           `json:"room_id"`
			Title                string          `json:"title"`
			Organizer            string          `json:"organizer"`
			Private              bool            `json:"private"`
			Rule                 json.RawMessage `json:"rule"`
			CreatedByUsername    string          `json:"created_by_username"`
			CreatedByDisplayName string          `json:"created_by_display_name"`
			LastAction           string          `json:"last_action,omitempty"`
			LastActionAt         int64           `json:"last_action_at,omitempty"`
			LastActorUsername    string          `json:"last_actor_username,omitempty"`
			LastActorDisplayName string          `json:"last_actor_display_name,omitempty"`
		}
		items := []item{}
		for rows.Next() {
			var x item
			var raw string
			var o occurrence
			var inheritedTitle, inheritedOrganizer bool
			if rows.Scan(&x.ID, &x.RoomID, &x.Title, &x.Organizer, &x.Private, &raw, &x.CheckedThrough, &x.Version, &x.Canceled, &x.CreatedByUsername, &x.CreatedByDisplayName, &x.LastAction, &x.LastActionAt, &x.LastActorUsername, &x.LastActorDisplayName, &o.Starts, &o.Ends, &o.Original, &o.Version, &o.Canceled, &o.Skipped, &o.RoomID, &o.Title, &o.Organizer, &o.Private, &inheritedTitle, &inheritedOrganizer, &o.LastAction, &o.LastActionAt, &o.LastActorUsername, &o.LastActorDisplayName) != nil || !json.Valid([]byte(raw)) {
				http.Error(w, "internal error", 500)
				return
			}
			o.CreatedByUsername, o.CreatedByDisplayName = x.CreatedByUsername, x.CreatedByDisplayName
			fromSeries := false
			if (x.LastAction == "update_all" || x.LastAction == "cancel_all" || x.LastAction == "split_new") && (o.LastAction == "" || x.LastActionAt > o.LastActionAt) {
				o.LastAction, o.LastActionAt, o.LastActorUsername, o.LastActorDisplayName = x.LastAction, x.LastActionAt, x.LastActorUsername, x.LastActorDisplayName
				fromSeries = true
			}
			if !canReadPrivate {
				if x.Private {
					x.Title, x.Organizer = "", ""
					x.CreatedByUsername, x.CreatedByDisplayName = "", ""
					x.LastAction, x.LastActionAt, x.LastActorUsername, x.LastActorDisplayName = "", 0, "", ""
				}
				if o.Private || (x.Private && inheritedTitle) {
					o.Title = ""
				}
				if o.Private || (x.Private && inheritedOrganizer) {
					o.Organizer = ""
				}
				if o.Private {
					o.CreatedByUsername, o.CreatedByDisplayName = "", ""
				}
				if o.Private || (x.Private && fromSeries) {
					o.LastAction, o.LastActionAt, o.LastActorUsername, o.LastActorDisplayName = "", 0, "", ""
				}
			}
			if len(items) == 0 || items[len(items)-1].ID != x.ID {
				x.Rule = json.RawMessage(raw)
				items = append(items, x)
			}
			last := &items[len(items)-1]
			last.Occurrences = append(last.Occurrences, o)
		}
		if rows.Err() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
	})
	mutate := func(cancel bool) http.HandlerFunc {
		return post(func(w http.ResponseWriter, r *http.Request) {
			token, _, csrf, ok := session(w, r)
			if !ok {
				return
			}
			if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				http.Error(w, "invalid request", 400)
				return
			}
			original, err := strconv.ParseInt(r.PathValue("original"), 10, 64)
			if err != nil || original < 0 {
				http.Error(w, "invalid request", 400)
				return
			}
			var b booking
			if cancel {
				b.Version, err = strconv.ParseInt(r.Header.Get("If-Match"), 10, 64)
			} else {
				if !decodeStrictJSON(w, r, 4096, &b) || b.ID != 0 || b.Canceled {
					http.Error(w, "invalid request", 400)
					return
				}
			}
			if err != nil {
				http.Error(w, "invalid request", 400)
				return
			}
			err = mutateOccurrence(db, token, csrf, id, original, b, cancel)
			switch {
			case err == nil:
				w.WriteHeader(204)
			case errors.Is(err, sql.ErrNoRows):
				http.Error(w, "not found", 404)
			case errors.Is(err, errBookingEnded), errors.Is(err, errBookingEndInPast):
				http.Error(w, err.Error(), http.StatusConflict)
			case errors.Is(err, errSeriesConflict):
				http.Error(w, "conflict", http.StatusConflict)
			case errors.Is(err, errSeriesUnauthorized):
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			case errors.Is(err, errSeriesForbidden):
				http.Error(w, "forbidden", http.StatusForbidden)
			case errors.Is(err, errSeriesInvalid):
				http.Error(w, "invalid request", 400)
			default:
				http.Error(w, "internal error", 500)
			}
		})
	}
	mux.HandleFunc("POST /api/series/{id}/occurrences/{original}", mutate(false))
	mux.HandleFunc("POST /api/series/{id}/occurrences/{original}/cancel", mutate(true))
	registerSeriesScopeHandlers(mux, db, post, session, zone)
	registerSeriesPreview(mux, db, readDB, post, session, zone)
	mux.HandleFunc("POST /api/series", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var x seriesInput
		if !decodeStrictJSON(w, r, 131072, &x) || x.Starts < 0 || x.Starts > 253402300799 || x.Duration <= 0 || x.Duration > int64(recurrence.MaxDuration/time.Second) {
			http.Error(w, "invalid request", 400)
			return
		}
		rule := recurrence.Rule{Start: time.Unix(x.Starts, 0), Location: zone, Frequency: x.Frequency, Interval: x.Interval, Weekdays: x.Weekdays, MonthDay: x.MonthDay, Nth: x.Nth, NthWeekday: x.NthWeekday, Count: x.Count, Duration: time.Duration(x.Duration) * time.Second}
		if x.Until != "" {
			var err error
			rule.Until, err = time.Parse("2006-01-02", x.Until)
			if err != nil {
				http.Error(w, "invalid request", 400)
				return
			}
		}
		preview, hasPreview, err := storeSeriesWithOptions(db, token, csrf, booking{RoomID: x.RoomID, Title: x.Title, Organizer: x.Organizer, Private: x.Private}, rule, seriesCreateOptions{
			Exceptions:     x.Exceptions,
			IdempotencyKey: x.IdempotencyKey,
		})
		switch {
		case err == nil:
			w.WriteHeader(201)
		case errors.Is(err, errSeriesUnauthorized):
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		case errors.Is(err, errSeriesForbidden):
			http.Error(w, "forbidden", http.StatusForbidden)
		case errors.Is(err, errSeriesConflict):
			if hasPreview {
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(struct {
					Error   string              `json:"error"`
					Preview seriesPreviewResult `json:"preview"`
				}{"conflict", preview})
				return
			}
			http.Error(w, "conflict", http.StatusConflict)
		case errors.Is(err, errSeriesInvalid), errors.Is(err, recurrence.ErrInvalid), errors.Is(err, recurrence.ErrLimit), errors.Is(err, recurrence.ErrUnbounded), errors.Is(err, recurrence.ErrLocalTime):
			http.Error(w, "invalid recurrence or ambiguous/nonexistent local time", 400)
		default:
			http.Error(w, "internal error", 500)
		}
	}))
}
