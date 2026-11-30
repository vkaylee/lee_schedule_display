package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

const maxScheduleStreams = 256

var scheduleEvents = struct {
	sync.Mutex
	clients map[*sql.DB]map[chan struct{}]struct{}
}{clients: make(map[*sql.DB]map[chan struct{}]struct{})}

func publishScheduleChange(db *sql.DB) {
	scheduleEvents.Lock()
	defer scheduleEvents.Unlock()
	for client := range scheduleEvents.clients[db] {
		select {
		case client <- struct{}{}:
		default:
		}
	}
}

func scheduleStream(db *sql.DB, session sessionCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSuffix(r.URL.Path, "/events") == "/api/session" {
			token, _, _, ok := session(w, r)
			if !ok {
				return
			}
			var allowed bool
			var subject string
			err := db.QueryRow(`SELECT is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('bookings.read','bookings.private.read','bookings.manage')), users.ldap_subject FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.expires>? AND users.active=1`, tokenHash(token), tokenHash(token), tokenHash(token), time.Now().Unix()).Scan(&allowed, &subject)
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if subject != "" {
				valid, _ := checkLDAPSubject(subject)
				if !valid {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
			}
			if !allowed {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			serveScheduleEvents(w, r, db, token, "")
			return
		}
		publicID := r.PathValue("id")
		if len(publicID) != 32 || strings.Trim(publicID, "0123456789abcdef") != "" {
			http.NotFound(w, r)
			return
		}
		var exists bool
		if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM devices WHERE public_id=? AND revoked=0)", publicID).Scan(&exists); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !exists {
			http.NotFound(w, r)
			return
		}
		serveScheduleEvents(w, r, db, "", publicID)
	}
}

func serveScheduleEvents(w http.ResponseWriter, r *http.Request, db *sql.DB, token, publicID string) {
	scheduleEvents.Lock()
	clients := scheduleEvents.clients[db]
	if clients == nil {
		clients = make(map[chan struct{}]struct{})
		scheduleEvents.clients[db] = clients
	}
	if len(clients) >= maxScheduleStreams {
		scheduleEvents.Unlock()
		http.Error(w, "too many event streams", http.StatusServiceUnavailable)
		return
	}
	client := make(chan struct{}, 1)
	clients[client] = struct{}{}
	scheduleEvents.Unlock()
	defer func() {
		scheduleEvents.Lock()
		delete(scheduleEvents.clients[db], client)
		if len(scheduleEvents.clients[db]) == 0 {
			delete(scheduleEvents.clients, db)
		}
		scheduleEvents.Unlock()
	}()
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	write := func(message string) bool {
		if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
		if _, err := w.Write([]byte(message)); err != nil {
			return false
		}
		flusher.Flush()
		err := controller.SetWriteDeadline(time.Time{})
		return err == nil || errors.Is(err, http.ErrNotSupported)
	}
	w.WriteHeader(http.StatusOK)
	if !write(": connected\n\n") {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-client:
		case <-ticker.C:
			if !scheduleStreamAuthorized(r.Context(), db, token, publicID) {
				return
			}
			if !write(": heartbeat\n\n") {
				return
			}
			continue
		}
		if !scheduleStreamAuthorized(r.Context(), db, token, publicID) {
			return
		}
		if !write("event: schedule\ndata: {}\n\n") {
			return
		}
	}
}

func scheduleStreamAuthorized(ctx context.Context, db *sql.DB, token, publicID string) bool {
	if publicID != "" {
		var active bool
		return db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM devices WHERE public_id=? AND revoked=0)", publicID).Scan(&active) == nil && active
	}
	var allowed bool
	var subject string
	err := db.QueryRowContext(ctx, `SELECT users.is_admin OR EXISTS (SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id WHERE ur.user_id=users.id AND rp.permission IN ('bookings.read','bookings.private.read','bookings.manage')), users.ldap_subject FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.expires>? AND users.active=1`, tokenHash(token), tokenHash(token), tokenHash(token), time.Now().Unix()).Scan(&allowed, &subject)
	if err != nil || !allowed {
		return false
	}
	if subject != "" {
		valid, _ := checkLDAPSubject(subject)
		return valid
	}
	return true
}
