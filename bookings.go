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
}

func registerBookingHandlers(mux *http.ServeMux, db *sql.DB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck) {
	mux.HandleFunc("GET /api/bookings", func(w http.ResponseWriter, r *http.Request) {
		_, username, _, ok := session(w, r)
		if !ok {
			return
		}
		var canRead, canReadPrivate bool
		err := db.QueryRow(`SELECT is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('bookings.read','bookings.private.read','bookings.manage')), is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('bookings.private.read','bookings.manage')) FROM users WHERE username=? AND active=1`, username).Scan(&canRead, &canReadPrivate)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if !canRead {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		rows, err := db.Query(`SELECT b.id,b.room_id,b.title,b.organizer,b.private,b.starts,b.ends,b.canceled,b.version,COALESCE(u.username,''),COALESCE(u.display_name,'') FROM bookings b LEFT JOIN booking_audit a ON a.id=(SELECT id FROM booking_audit WHERE booking_id=b.id AND action='create' ORDER BY id LIMIT 1) LEFT JOIN users u ON u.id=a.actor_id ORDER BY b.starts,b.id`)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer rows.Close()
		items := []bookingItem{}
		for rows.Next() {
			var b bookingItem
			if rows.Scan(&b.ID, &b.RoomID, &b.Title, &b.Organizer, &b.Private, &b.Starts, &b.Ends, &b.Canceled, &b.Version, &b.CreatedByUsername, &b.CreatedByDisplayName) != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if b.Private && !canReadPrivate {
				b.Title, b.Organizer = "", ""
				b.CreatedByUsername, b.CreatedByDisplayName = "", ""
			}
			items = append(items, b)
		}
		if rows.Err() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(items)
	})
	mutate := func(action string) http.HandlerFunc {
		return post(func(w http.ResponseWriter, r *http.Request) {
			token, _, csrf, ok := session(w, r)
			if !ok {
				return
			}
			if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				http.Error(w, "forbidden", 403)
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
			defer tx.Rollback()
			if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			actor, allowed, err := txActorPermission(tx, token, csrf, "bookings.manage")
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "unauthorized", 401)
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
			if action != "create" {
				var canceled bool
				var version int64
				err = tx.QueryRow("SELECT canceled,version FROM bookings WHERE id=?", id).Scan(&canceled, &version)
				if errors.Is(err, sql.ErrNoRows) {
					http.Error(w, "not found", 404)
					return
				}
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if canceled || version != b.Version {
					http.Error(w, "conflict", 409)
					return
				}
			}
			if action != "cancel" {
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
					http.Error(w, "conflict", 409)
					return
				}
			}
			if action == "create" {
				var res sql.Result
				res, err = tx.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(?,?,?,?,?,?)", b.RoomID, b.Title, b.Organizer, b.Private, b.Starts, b.Ends)
				if err == nil {
					id, err = res.LastInsertId()
				}
			} else if action == "update" {
				_, err = tx.Exec("UPDATE bookings SET room_id=?,title=?,organizer=?,private=?,starts=?,ends=?,version=version+1 WHERE id=?", b.RoomID, b.Title, b.Organizer, b.Private, b.Starts, b.Ends, id)
			} else {
				_, err = tx.Exec("UPDATE bookings SET canceled=1,version=version+1 WHERE id=?", id)
			}
			if err == nil {
				_, err = tx.Exec("INSERT INTO booking_audit(actor_id,booking_id,action,created_at) VALUES(?,?,?,?)", actor, id, action, time.Now().Unix())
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
