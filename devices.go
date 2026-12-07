package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func cloneDevice(db *WriteDB, session sessionCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		var input struct {
			Name string `json:"name"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err != nil || id <= 0 || decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF || input.Name == "" || strings.TrimSpace(input.Name) != input.Name || len(input.Name) > 128 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		var actor int64
		var allowed bool
		err = tx.QueryRow(`SELECT users.id, users.is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission='devices.manage') FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.csrf=? AND sessions.expires>? AND users.active=1`, tokenHash(token), tokenHash(token), tokenHash(token), csrf, time.Now().Unix()).Scan(&actor, &allowed)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var raw, language string
		if err = tx.QueryRow("SELECT display_config,language FROM devices WHERE id=? AND revoked=0", id).Scan(&raw, &language); errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		} else if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		config, err := readDisplayConfig(raw)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		presenceConfig := findPresenceConfig(config)
		var sourceToken string
		if presenceConfig != nil {
			var admin bool
			if err := tx.QueryRow("SELECT is_admin FROM users WHERE id=? AND active=1", actor).Scan(&admin); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if !admin {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			sourceToken, err = storedPresenceToken(id, presenceConfig)
			if err != nil {
				http.Error(w, "source credential storage unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		err = walkDisplayBlocks(config.Blocks, func(block *displayBlock) error {
			if block.RoomID == 0 {
				return nil
			}
			var active bool
			err := tx.QueryRow("SELECT active=1 FROM rooms WHERE id=?", block.RoomID).Scan(&active)
			if errors.Is(err, sql.ErrNoRows) || err == nil && !active {
				block.RoomID = 0
				return nil
			}
			return err
		})
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		clonedConfig, err := json.Marshal(config)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		var clone struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			Revoked  bool   `json:"revoked"`
			Language string `json:"language"`
			PublicID string `json:"public_id"`
		}
		err = tx.QueryRow("INSERT INTO devices(name,language,display_config,public_id) VALUES(?,?,?,lower(hex(randomblob(16)))) RETURNING id,name,revoked,language,public_id", input.Name, language, string(clonedConfig)).Scan(&clone.ID, &clone.Name, &clone.Revoked, &clone.Language, &clone.PublicID)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if sourceToken != "" {
			sealed, err := sealPresenceToken(clone.ID, presenceConfig.URL, sourceToken)
			if err != nil {
				http.Error(w, "source credential storage unavailable", http.StatusServiceUnavailable)
				return
			}
			presenceConfig.EncryptedBearerToken = hex.EncodeToString(sealed)
			clonedConfig, err = json.Marshal(config)
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if _, err := tx.Exec("UPDATE devices SET display_config=? WHERE id=?", string(clonedConfig), clone.ID); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
		}
		if err = tx.Commit(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		publishScheduleChange(db)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(clone)
	}
}

func registerDeviceHandlersWithReadPool(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck) {
	mux.HandleFunc("GET /api/devices", func(w http.ResponseWriter, r *http.Request) {
		_, username, _, ok := session(w, r)
		if !ok {
			return
		}
		var canRead, canReadLink bool
		err := readDB.QueryRow(`SELECT is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('devices.read','devices.link.read','devices.manage','displays.manage')), is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('devices.link.read','devices.manage')) FROM users WHERE username=? AND active=1`, username).Scan(&canRead, &canReadLink)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if !canRead {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		rows, err := readDB.Query("SELECT id,name,revoked,language,public_id FROM devices ORDER BY id")
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = rows.Close() }()
		type device struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			Revoked  bool   `json:"revoked"`
			Language string `json:"language"`
			PublicID string `json:"public_id,omitempty"`
		}
		devices := []device{}
		for rows.Next() {
			var d device
			if rows.Scan(&d.ID, &d.Name, &d.Revoked, &d.Language, &d.PublicID) != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if !canReadLink {
				d.PublicID = ""
			}
			devices = append(devices, d)
		}
		if rows.Err() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(devices)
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
			var name string
			var id int64
			var err error
			if action != "create" {
				id, err = strconv.ParseInt(r.PathValue("id"), 10, 64)
				if err != nil || id <= 0 {
					http.Error(w, "invalid request", 400)
					return
				}
			}
			if action == "create" || action == "rename" {
				var input struct {
					Name string `json:"name"`
				}
				d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
				d.DisallowUnknownFields()
				if d.Decode(&input) != nil || d.Decode(&struct{}{}) != io.EOF || input.Name == "" || strings.TrimSpace(input.Name) != input.Name || len(input.Name) > 128 {
					http.Error(w, "invalid request", 400)
					return
				}
				name = input.Name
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
			var allowed, isAdmin bool
			err = tx.QueryRow(`SELECT users.id, users.is_admin, users.is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission='devices.manage') FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.csrf=? AND sessions.expires>? AND users.active=1`, tokenHash(token), tokenHash(token), tokenHash(token), csrf, time.Now().Unix()).Scan(&actor, &isAdmin, &allowed)
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if !allowed || (action == "delete" && !isAdmin) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if action == "create" {
				_, err = tx.Exec("INSERT INTO devices(name,public_id) VALUES(?,lower(hex(randomblob(16))))", name)
			} else {
				var result sql.Result
				switch action {
				case "delete":
					var revoked bool
					err = tx.QueryRow("SELECT revoked FROM devices WHERE id=?", id).Scan(&revoked)
					if errors.Is(err, sql.ErrNoRows) {
						http.Error(w, "not found", http.StatusNotFound)
						return
					}
					if err != nil {
						http.Error(w, "internal error", http.StatusInternalServerError)
						return
					}
					if !revoked {
						http.Error(w, "device is active", http.StatusConflict)
						return
					}
					result, err = tx.Exec("DELETE FROM devices WHERE id=? AND revoked=1", id)
				case "rename":
					result, err = tx.Exec("UPDATE devices SET name=? WHERE id=?", name, id)
				case "reactivate":
					result, err = tx.Exec("UPDATE devices SET revoked=0 WHERE id=? AND revoked=1", id)
				default:
					result, err = tx.Exec("UPDATE devices SET revoked=1 WHERE id=? AND revoked=0", id)
				}
				if err == nil {
					n, e := result.RowsAffected()
					err = e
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
			if action == "create" {
				w.WriteHeader(201)
			} else {
				w.WriteHeader(204)
			}
		})
	}
	mux.HandleFunc("DELETE /api/devices/{id}", mutate("delete"))
	mux.HandleFunc("POST /api/devices", mutate("create"))
	mux.HandleFunc("POST /api/devices/{id}/clone", post(cloneDevice(db, session)))
	mux.HandleFunc("PUT /api/devices/{id}/name", mutate("rename"))
	mux.HandleFunc("POST /api/devices/{id}/revoke", mutate("revoke"))
	mux.HandleFunc("POST /api/devices/{id}/reactivate", mutate("reactivate"))
	mux.HandleFunc("PUT /api/devices/{id}/language", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		var input struct {
			Language string `json:"language"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if err != nil || id <= 0 || d.Decode(&input) != nil || d.Decode(&struct{}{}) != io.EOF || (input.Language != "vi" && input.Language != "en" && input.Language != "zh-CN") {
			http.Error(w, "invalid request", 400)
			return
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
		err = tx.QueryRow(`SELECT users.id, users.is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission='devices.manage') FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.csrf=? AND sessions.expires>? AND users.active=1`, tokenHash(token), tokenHash(token), tokenHash(token), csrf, time.Now().Unix()).Scan(&actor, &allowed)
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
		result, err := tx.Exec("UPDATE devices SET language=? WHERE id=? AND revoked=0", input.Language, id)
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
			http.Error(w, "not found", 404)
			return
		}
		if tx.Commit() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		publishScheduleChange(db)
		w.WriteHeader(204)
	}))
}
