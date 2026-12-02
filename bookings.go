package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type booking struct {
	ID        int64  `json:"id"`
	RoomID    int64  `json:"room_id"`
	Title     string `json:"title"`
	Organizer string `json:"organizer"`
	Private   bool   `json:"private"`
	Starts    int64  `json:"starts"`
	Ends      int64  `json:"ends"`
	Canceled  bool   `json:"canceled"`
	Version   int64  `json:"version"`
}

func validBookingMeta(roomID int64, title, organizer string) bool {
	return roomID > 0 && title != "" && strings.TrimSpace(title) == title && len(title) <= 256 && organizer != "" && strings.TrimSpace(organizer) == organizer && len(organizer) <= 128
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, limit int64, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	return d.Decode(dst) == nil && d.Decode(&struct{}{}) == io.EOF
}

func txActorPermission(tx *sql.Tx, token, csrf, permission string) (int64, bool, error) {
	var actor int64
	var allowed bool
	h := tokenHash(token)
	err := tx.QueryRow(`SELECT users.id, users.is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission=?) FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.csrf=? AND sessions.expires>? AND users.active=1`, permission, h, h, h, csrf, time.Now().Unix()).Scan(&actor, &allowed)
	return actor, allowed, err
}

type bookingItem struct {
	booking
	CreatedByUsername    string `json:"created_by_username"`
	CreatedByDisplayName string `json:"created_by_display_name"`
	LastAction           string `json:"last_action,omitempty"`
	LastActionAt         int64  `json:"last_action_at,omitempty"`
	LastActorUsername    string `json:"last_actor_username,omitempty"`
	LastActorDisplayName string `json:"last_actor_display_name,omitempty"`
}

type auditFieldChange struct {
	Field string `json:"field"`
	Old   any    `json:"old"`
	New   any    `json:"new"`
}

func lookupRoomNamesTx(tx *sql.Tx, ids ...int64) map[int64]string {
	names := make(map[int64]string, len(ids))
	for _, id := range ids {
		if id <= 0 || names[id] != "" {
			continue
		}
		var name string
		if tx.QueryRow("SELECT name FROM rooms WHERE id=?", id).Scan(&name) == nil && name != "" {
			names[id] = name
		} else {
			names[id] = "#" + strconv.FormatInt(id, 10)
		}
	}
	return names
}

func encodeScheduleDiff(tx *sql.Tx, oldRoomID int64, oldTitle, oldOrganizer string, oldPrivate bool, oldStarts, oldEnds int64, newRoomID int64, newTitle, newOrganizer string, newPrivate bool, newStarts, newEnds int64, extra ...auditFieldChange) string {
	var changes []auditFieldChange
	if oldRoomID != newRoomID {
		rooms := lookupRoomNamesTx(tx, oldRoomID, newRoomID)
		changes = append(changes, auditFieldChange{Field: "room", Old: rooms[oldRoomID], New: rooms[newRoomID]})
	}
	if oldTitle != newTitle {
		changes = append(changes, auditFieldChange{Field: "title", Old: oldTitle, New: newTitle})
	}
	if oldOrganizer != newOrganizer {
		changes = append(changes, auditFieldChange{Field: "organizer", Old: oldOrganizer, New: newOrganizer})
	}
	if oldPrivate != newPrivate {
		changes = append(changes, auditFieldChange{Field: "private", Old: oldPrivate, New: newPrivate})
	}
	if oldStarts != newStarts {
		changes = append(changes, auditFieldChange{Field: "starts", Old: oldStarts, New: newStarts})
	}
	if oldEnds != newEnds {
		changes = append(changes, auditFieldChange{Field: "ends", Old: oldEnds, New: newEnds})
	}
	changes = append(changes, extra...)
	if len(changes) == 0 {
		return ""
	}
	raw, err := json.Marshal(changes)
	if err != nil {
		return ""
	}
	return string(raw)
}

func hadPrivateState(changes []auditFieldChange) bool {
	for _, c := range changes {
		if c.Field == "private" && c.Old == true {
			return true
		}
	}
	return false
}

const occurrenceSnapshotField = "_occurrence_snapshot"

type occurrenceAuditSnapshot struct {
	RoomName  string `json:"room_name"`
	Title     string `json:"title"`
	Organizer string `json:"organizer"`
	Private   bool   `json:"private"`
	Starts    int64  `json:"starts"`
	Ends      int64  `json:"ends"`
	Canceled  bool   `json:"canceled"`
	Skipped   bool   `json:"skipped"`
}

type bookingAuditEntry struct {
	Kind             string                   `json:"kind"`
	ID               int64                    `json:"id"`
	BookingID        int64                    `json:"booking_id"`
	SeriesID         int64                    `json:"series_id"`
	OriginalStarts   int64                    `json:"original_starts"`
	RoomName         string                   `json:"room_name"`
	Title            string                   `json:"title"`
	Private          bool                     `json:"private"`
	Action           string                   `json:"action"`
	Changes          []auditFieldChange       `json:"changes,omitempty"`
	Snapshot         *occurrenceAuditSnapshot `json:"snapshot,omitempty"`
	ActorUsername    string                   `json:"actor_username"`
	ActorDisplayName string                   `json:"actor_display_name"`
	CreatedAt        int64                    `json:"created_at"`
}

func registerBookingHandlersWithReadPool(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck) {
	mux.HandleFunc("GET /api/bookings/audit", func(w http.ResponseWriter, r *http.Request) {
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
		rawBookingID := r.URL.Query().Get("booking_id")
		rawSeriesID := r.URL.Query().Get("series_id")
		if rawBookingID != "" && rawSeriesID != "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		var bookingID, seriesID int64
		if rawBookingID != "" {
			bookingID, err = strconv.ParseInt(rawBookingID, 10, 64)
			if err != nil || bookingID <= 0 {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			var priv bool
			err = readDB.QueryRow("SELECT private FROM bookings WHERE id=?", bookingID).Scan(&priv)
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if priv && !canReadPrivate {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		if rawSeriesID != "" {
			seriesID, err = strconv.ParseInt(rawSeriesID, 10, 64)
			if err != nil || seriesID <= 0 {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
			var priv bool
			err = readDB.QueryRow("SELECT private FROM booking_series WHERE id=?", seriesID).Scan(&priv)
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if priv && !canReadPrivate {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}

		const bookingAuditSQL = `SELECT 'booking' AS kind, a.id AS id, a.booking_id AS booking_id, 0 AS series_id, 0 AS original_starts, COALESCE(r.name,'') AS room_name, b.title AS title, b.private AS private, a.action AS action, a.detail AS detail, COALESCE(u.username,'') AS actor_username, COALESCE(u.display_name,'') AS actor_display_name, a.created_at AS created_at FROM booking_audit a JOIN bookings b ON b.id=a.booking_id LEFT JOIN rooms r ON r.id=b.room_id LEFT JOIN users u ON u.id=a.actor_id`
		const seriesAuditSQL = `SELECT 'series' AS kind, a.id AS id, 0 AS booking_id, a.series_id AS series_id, 0 AS original_starts, COALESCE(r.name,'') AS room_name, s.title AS title, s.private AS private, a.action AS action, a.detail AS detail, COALESCE(u.username,'') AS actor_username, COALESCE(u.display_name,'') AS actor_display_name, a.created_at AS created_at FROM series_audit a JOIN booking_series s ON s.id=a.series_id LEFT JOIN rooms r ON r.id=s.room_id LEFT JOIN users u ON u.id=a.actor_id`
		const occurrenceAuditSQL = `SELECT 'occurrence' AS kind, a.id AS id, 0 AS booking_id, a.series_id AS series_id, a.original_starts AS original_starts, COALESCE(r.name,'') AS room_name, COALESCE(o.title,s.title) AS title, COALESCE(o.private,s.private) AS private, a.action AS action, a.detail AS detail, COALESCE(u.username,'') AS actor_username, COALESCE(u.display_name,'') AS actor_display_name, a.created_at AS created_at FROM occurrence_audit a JOIN booking_series s ON s.id=a.series_id LEFT JOIN series_occurrences o ON o.series_id=a.series_id AND o.original_starts=a.original_starts LEFT JOIN rooms r ON r.id=COALESCE(o.room_id,s.room_id) LEFT JOIN users u ON u.id=a.actor_id`

		var rows *sql.Rows
		switch {
		case bookingID > 0:
			rows, err = readDB.Query(bookingAuditSQL+` WHERE a.booking_id=? ORDER BY a.created_at DESC, a.id DESC`, bookingID)
		case seriesID > 0:
			rows, err = readDB.Query(`SELECT * FROM (`+seriesAuditSQL+` WHERE a.series_id=? UNION ALL `+occurrenceAuditSQL+` WHERE a.series_id=?) ORDER BY created_at DESC, id DESC`, seriesID, seriesID)
		default:
			rows, err = readDB.Query(`SELECT * FROM (` + bookingAuditSQL + ` UNION ALL ` + seriesAuditSQL + ` UNION ALL ` + occurrenceAuditSQL + `) ORDER BY created_at DESC, id DESC LIMIT 100`)
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = rows.Close() }()
		items := []bookingAuditEntry{}
		for rows.Next() {
			var e bookingAuditEntry
			var detail string
			if rows.Scan(&e.Kind, &e.ID, &e.BookingID, &e.SeriesID, &e.OriginalStarts, &e.RoomName, &e.Title, &e.Private, &e.Action, &detail, &e.ActorUsername, &e.ActorDisplayName, &e.CreatedAt) != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if detail != "" {
				_ = json.Unmarshal([]byte(detail), &e.Changes)
			}
			if e.Kind == "occurrence" {
				changes := e.Changes[:0]
				for _, change := range e.Changes {
					if change.Field != occurrenceSnapshotField {
						changes = append(changes, change)
						continue
					}
					raw, err := json.Marshal(change.New)
					var snapshot occurrenceAuditSnapshot
					if err != nil || json.Unmarshal(raw, &snapshot) != nil {
						http.Error(w, "internal error", http.StatusInternalServerError)
						return
					}
					e.Snapshot = &snapshot
				}
				e.Changes = changes
				if e.Snapshot != nil {
					e.RoomName, e.Title, e.Private = e.Snapshot.RoomName, e.Snapshot.Title, e.Snapshot.Private
				}
			}
			if !canReadPrivate && (e.Private || hadPrivateState(e.Changes)) {
				e.Changes = nil
				e.Snapshot = nil
			}
			if e.Private && !canReadPrivate {
				e.Title, e.ActorUsername, e.ActorDisplayName = "", "", ""
			}
			items = append(items, e)
		}
		if rows.Err() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
	})

	mux.HandleFunc("GET /api/bookings", func(w http.ResponseWriter, r *http.Request) {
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
		rows, err := readDB.Query(`SELECT b.id,b.room_id,b.title,b.organizer,b.private,b.starts,b.ends,b.canceled,b.version,COALESCE(u.username,''),COALESCE(u.display_name,''),COALESCE(la.action,''),COALESCE(la.created_at,0),COALESCE(lu.username,''),COALESCE(lu.display_name,'') FROM bookings b LEFT JOIN booking_audit a ON a.id=(SELECT id FROM booking_audit WHERE booking_id=b.id AND action='create' ORDER BY id LIMIT 1) LEFT JOIN users u ON u.id=a.actor_id LEFT JOIN booking_audit la ON la.id=(SELECT id FROM booking_audit WHERE booking_id=b.id AND action!='create' ORDER BY created_at DESC, id DESC LIMIT 1) LEFT JOIN users lu ON lu.id=la.actor_id ORDER BY b.starts,b.id`)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = rows.Close() }()
		items := []bookingItem{}
		for rows.Next() {
			var b bookingItem
			if rows.Scan(&b.ID, &b.RoomID, &b.Title, &b.Organizer, &b.Private, &b.Starts, &b.Ends, &b.Canceled, &b.Version, &b.CreatedByUsername, &b.CreatedByDisplayName, &b.LastAction, &b.LastActionAt, &b.LastActorUsername, &b.LastActorDisplayName) != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if b.Private && !canReadPrivate {
				b.Title, b.Organizer = "", ""
				b.CreatedByUsername, b.CreatedByDisplayName = "", ""
				b.LastAction, b.LastActionAt, b.LastActorUsername, b.LastActorDisplayName = "", 0, "", ""
			}
			items = append(items, b)
		}
		if rows.Err() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
	})
	mutate := func(action string) http.HandlerFunc {
		return post(func(w http.ResponseWriter, r *http.Request) {
			token, _, csrf, ok := session(w, r)
			if !ok {
				return
			}
			if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			var id int64
			var err error
			if action != "create" {
				id, err = strconv.ParseInt(r.PathValue("id"), 10, 64)
				if err != nil || id <= 0 {
					http.Error(w, "invalid request", 400)
					return
				}
			}
			var b booking
			if action == "cancel" {
				b.Version, err = strconv.ParseInt(r.Header.Get("If-Match"), 10, 64)
				if err != nil || b.Version < 1 {
					http.Error(w, "invalid request", 400)
					return
				}
			}
			if action != "cancel" {
				if !decodeStrictJSON(w, r, 4096, &b) || b.ID != 0 || b.Canceled || (action == "create" && b.Version != 0) || (action == "update" && b.Version < 1) || !validBookingMeta(b.RoomID, b.Title, b.Organizer) || b.Starts < 0 || b.Ends <= b.Starts || b.Ends > 253402300799 {
					http.Error(w, "invalid request", 400)
					return
				}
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
			actor, allowed, err := txActorPermission(tx, token, csrf, "bookings.manage")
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
			var oldBooking booking
			if action != "create" {
				err = tx.QueryRow("SELECT room_id,title,organizer,private,starts,ends,canceled,version FROM bookings WHERE id=?", id).Scan(&oldBooking.RoomID, &oldBooking.Title, &oldBooking.Organizer, &oldBooking.Private, &oldBooking.Starts, &oldBooking.Ends, &oldBooking.Canceled, &oldBooking.Version)
				if errors.Is(err, sql.ErrNoRows) {
					http.Error(w, "not found", 404)
					return
				}
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if oldBooking.Canceled || oldBooking.Version != b.Version {
					http.Error(w, "conflict", http.StatusConflict)
					return
				}
				if oldBooking.Ends <= time.Now().Unix() {
					http.Error(w, "booking_ended", http.StatusConflict)
					return
				}
			}
			if action != "cancel" {
				if action == "update" && b.Ends <= time.Now().Unix() {
					http.Error(w, "booking_end_in_past", http.StatusConflict)
					return
				}
				var active bool
				err = tx.QueryRow("SELECT active FROM rooms WHERE id=?", b.RoomID).Scan(&active)
				if errors.Is(err, sql.ErrNoRows) || err == nil && !active {
					http.Error(w, "invalid room", 400)
					return
				}
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if err = materializeUnboundedRoomTx(tx, time.Unix(b.Starts, 0), time.Unix(b.Ends, 0), b.RoomID); err != nil {
					http.Error(w, "cannot validate recurrence at requested time", 400)
					return
				}
				var conflict bool
				err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM bookings WHERE room_id=? AND canceled=0 AND id!=? AND starts<? AND ends>? UNION ALL SELECT 1 FROM series_occurrences o JOIN booking_series s ON s.id=o.series_id WHERE s.canceled=0 AND COALESCE(o.room_id,s.room_id)=? AND o.canceled=0 AND o.starts<? AND o.ends>?)`, b.RoomID, id, b.Ends, b.Starts, b.RoomID, b.Ends, b.Starts).Scan(&conflict)
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if conflict {
					http.Error(w, "conflict", http.StatusConflict)
					return
				}
			}
			if action != "create" {
				now := time.Now().Unix()
				if oldBooking.Ends <= now {
					http.Error(w, "booking_ended", http.StatusConflict)
					return
				}
				if action == "update" && b.Ends <= now {
					http.Error(w, "booking_end_in_past", http.StatusConflict)
					return
				}
			}
			var detail string
			if action == "update" {
				detail = encodeScheduleDiff(tx, oldBooking.RoomID, oldBooking.Title, oldBooking.Organizer, oldBooking.Private, oldBooking.Starts, oldBooking.Ends, b.RoomID, b.Title, b.Organizer, b.Private, b.Starts, b.Ends)
			}
			switch action {
			case "create":
				var res sql.Result
				res, err = tx.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(?,?,?,?,?,?)", b.RoomID, b.Title, b.Organizer, b.Private, b.Starts, b.Ends)
				if err == nil {
					id, err = res.LastInsertId()
				}
			case "update":
				_, err = tx.Exec("UPDATE bookings SET room_id=?,title=?,organizer=?,private=?,starts=?,ends=?,version=version+1 WHERE id=?", b.RoomID, b.Title, b.Organizer, b.Private, b.Starts, b.Ends, id)
			default:
				_, err = tx.Exec("UPDATE bookings SET canceled=1,version=version+1 WHERE id=?", id)
			}
			if err == nil {
				_, err = tx.Exec("INSERT INTO booking_audit(actor_id,booking_id,action,detail,created_at) VALUES(?,?,?,?,?)", actor, id, action, detail, time.Now().Unix())
			}
			if err == nil {
				err = tx.Commit()
			}
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			publishScheduleChange(db)
			if action == "create" {
				w.WriteHeader(201)
			} else {
				w.WriteHeader(204)
			}
		})
	}
	mux.HandleFunc("POST /api/bookings", mutate("create"))
	mux.HandleFunc("POST /api/bookings/{id}", mutate("update"))
	mux.HandleFunc("POST /api/bookings/{id}/cancel", mutate("cancel"))
}
