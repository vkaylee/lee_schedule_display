package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

type room struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Active        bool   `json:"active"`
	ShowTitle     bool   `json:"show_title"`
	ShowOrganizer bool   `json:"show_organizer"`
}

func registerRoomHandlersWithReadPool(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck) {
	mux.HandleFunc("GET /api/rooms", func(w http.ResponseWriter, r *http.Request) {
		_, username, _, ok := session(w, r)
		if !ok {
			return
		}
		var allowed bool
		err := readDB.QueryRow(`SELECT is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('rooms.read','rooms.manage')) FROM users WHERE username=? AND active=1`, username).Scan(&allowed)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		rows, err := readDB.Query("SELECT id, name, active, show_title, show_organizer FROM rooms ORDER BY id")
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = rows.Close() }()
		rooms := []room{}
		for rows.Next() {
			var item room
			if rows.Scan(&item.ID, &item.Name, &item.Active, &item.ShowTitle, &item.ShowOrganizer) != nil {
				http.Error(w, "internal error", 500)
				return
			}
			rooms = append(rooms, item)
		}
		if rows.Err() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rooms)
	})
	mutate := func(create bool) http.HandlerFunc {
		return post(func(w http.ResponseWriter, r *http.Request) {
			token, _, csrf, ok := session(w, r)
			if !ok {
				return
			}
			if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			var input struct {
				Name          string `json:"name"`
				Active        *bool  `json:"active"`
				ShowTitle     bool   `json:"show_title"`
				ShowOrganizer bool   `json:"show_organizer"`
			}
			if !decodeStrictJSON(w, r, 4096, &input) || input.Name == "" || strings.TrimSpace(input.Name) != input.Name || len(input.Name) > 128 || (!create && input.Active == nil) {
				http.Error(w, "invalid request", 400)
				return
			}
			var id int64
			var err error
			if !create {
				id, err = strconv.ParseInt(r.PathValue("id"), 10, 64)
				if err != nil || id <= 0 {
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
			if _, err = tx.Exec("UPDATE users SET active = active WHERE 0"); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			_, allowed, err := txActorPermission(tx, token, csrf, "rooms.manage")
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
			var duplicate bool
			if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM rooms WHERE name = ? AND id != ?)", input.Name, id).Scan(&duplicate); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if duplicate {
				http.Error(w, "conflict", http.StatusConflict)
				return
			}
			if create {
				active := input.Active == nil || *input.Active
				_, err = tx.Exec("INSERT INTO rooms(name, active, show_title, show_organizer) VALUES (?, ?, ?, ?)", input.Name, active, input.ShowTitle, input.ShowOrganizer)
			} else {
				var result sql.Result
				result, err = tx.Exec("UPDATE rooms SET name = ?, active = ?, show_title = ?, show_organizer = ? WHERE id = ?", input.Name, *input.Active, input.ShowTitle, input.ShowOrganizer, id)
				if err == nil {
					var n int64
					n, err = result.RowsAffected()
					if err == nil && n == 0 {
						http.Error(w, "not found", 404)
						return
					}
				}
			}
			if err == nil {
				err = tx.Commit()
			}
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			publishScheduleChange(db)
			if create {
				w.WriteHeader(201)
			} else {
				w.WriteHeader(204)
			}
		})
	}
	mux.HandleFunc("POST /api/rooms", mutate(true))
	mux.HandleFunc("POST /api/rooms/{id}", mutate(false))
}
