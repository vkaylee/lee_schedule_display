package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const maxDatabaseStreams = 256
const databaseStatsInterval = 5 * time.Second

// databaseStatsStream serves GET /api/admin/database/events. Mount it once:
//
//	mux.HandleFunc("GET /api/admin/database/events", databaseStatsStream(readDB, writeDB, session))
//
// readDB is also used for the admin/session authorization lookups.
func databaseStatsStream(readDB *ReadDB, writeDB *WriteDB, session sessionCheck) http.HandlerFunc {
	return newDatabaseStatsStream(readDB, writeDB, session, databaseStatsInterval, maxDatabaseStreams)
}

func newDatabaseStatsStream(readDB *ReadDB, writeDB *WriteDB, session sessionCheck, every time.Duration, limit int) http.HandlerFunc {
	if limit < 1 {
		limit = 1
	}
	streams := make(chan struct{}, limit)
	return func(w http.ResponseWriter, r *http.Request) {
		token, _, _, ok := session(w, r)
		if !ok {
			return
		}
		admin, err := databaseStatsAuthorized(r.Context(), readDB, token)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !admin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		select {
		case streams <- struct{}{}:
			defer func() { <-streams }()
		default:
			http.Error(w, "too many event streams", http.StatusServiceUnavailable)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("X-Accel-Buffering", "no")
		controller := http.NewResponseController(w)
		write := func() bool {
			data, err := json.Marshal(struct {
				Read  databasePoolStats `json:"read"`
				Write databasePoolStats `json:"write"`
			}{databaseStatsSnapshot(readDB.Stats()), databaseStatsSnapshot(writeDB.Stats())})
			if err != nil {
				return false
			}
			if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
				return false
			}
			if _, err := fmt.Fprintf(w, "event: stats\ndata: %s\n\n", data); err != nil {
				return false
			}
			flusher.Flush()
			err = controller.SetWriteDeadline(time.Time{})
			return err == nil || errors.Is(err, http.ErrNotSupported)
		}
		// Each 5s stats event doubles as the heartbeat, so no separate comment ticker.
		if !write() {
			return
		}
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				admin, err := databaseStatsAuthorized(r.Context(), readDB, token)
				if err != nil || !admin || !write() {
					return
				}
			}
		}
	}
}

type databasePoolStats struct {
	MaxOpen        int   `json:"max_open"`
	Open           int   `json:"open"`
	InUse          int   `json:"in_use"`
	Idle           int   `json:"idle"`
	WaitCount      int64 `json:"wait_count"`
	WaitDurationNS int64 `json:"wait_duration_ns"`
}

func databaseStatsSnapshot(s sql.DBStats) databasePoolStats {
	return databasePoolStats{MaxOpen: s.MaxOpenConnections, Open: s.OpenConnections, InUse: s.InUse, Idle: s.Idle, WaitCount: s.WaitCount, WaitDurationNS: int64(s.WaitDuration)}
}

func databaseStatsAuthorized(ctx context.Context, db *ReadDB, token string) (bool, error) {
	var admin bool
	var subject string
	hash := tokenHash(token)
	err := db.QueryRowContext(ctx, `SELECT users.is_admin, users.ldap_subject FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.expires>? AND users.active=1`, hash, hash, hash, time.Now().Unix()).Scan(&admin, &subject)
	if err != nil || !admin {
		return false, err
	}
	if subject != "" {
		valid, _ := checkLDAPSubject(subject)
		return valid, nil
	}
	return true, nil
}
