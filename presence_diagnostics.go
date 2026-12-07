package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"
)

// Tests use the same transport, limits and credentials as normal polling, without changing cache or layout.
func registerPresenceTestHandler(mux *http.ServeMux, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck, cache *presenceCache) {
	mux.HandleFunc("POST /api/devices/{id}/presence/test", post(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var admin bool
		err := readDB.QueryRow(`SELECT users.is_admin FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.csrf=? AND sessions.expires>? AND users.active=1`, tokenHash(token), tokenHash(token), tokenHash(token), csrf, time.Now().Unix()).Scan(&admin)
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
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		var draft presenceConfig
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		decoder.DisallowUnknownFields()
		if err != nil || id <= 0 || decoder.Decode(&draft) != nil || decoder.Decode(&struct{}{}) != io.EOF || draft.EncryptedBearerToken != "" || len(draft.Employees) == 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		date := time.Now().In(cache.zone).Format("2006-01-02")
		result := struct {
			OK         bool   `json:"ok"`
			Error      string `json:"error,omitempty"`
			Date       string `json:"date"`
			EmployeeID string `json:"employeeId"`
			Present    bool   `json:"present"`
		}{Date: date, EmployeeID: draft.Employees[0].ID}
		respond := func(code string) {
			result.Error = code
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(result)
		}
		if !validPresenceConfig(&draft) {
			if _, err := presenceURL(draft.URL, "employee", date); err != nil {
				var code presenceSourceError
				if errors.As(err, &code) {
					respond(string(code))
				} else {
					respond("source_url")
				}
				return
			}
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		var raw string
		err = readDB.QueryRow("SELECT display_config FROM devices WHERE id=? AND revoked=0", id).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		saved, err := readDisplayConfig(raw)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		sourceToken := ""
		if draft.BearerToken != nil {
			sourceToken = *draft.BearerToken
		} else if previous := findPresenceConfig(saved); previous != nil {
			if previous.HasBearerToken || previous.EncryptedBearerToken != "" {
				if previous.URL != draft.URL {
					respond("credential_url_changed")
					return
				}
				sourceToken, err = storedPresenceToken(id, previous)
				if err != nil {
					respond("credential_unavailable")
					return
				}
			}
		}
		// Share the four-request limit with polling; do not queue unbounded manual tests.
		select {
		case cache.requests <- struct{}{}:
			defer func() { <-cache.requests }()
		default:
			http.Error(w, "source busy", http.StatusTooManyRequests)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		present, err := fetchPresence(ctx, cache.client, draft.URL, draft.Employees[0].ID, date, cache.zone, sourceToken)
		if err != nil {
			var code presenceSourceError
			if errors.As(err, &code) {
				respond(string(code))
			} else {
				respond("source_connection")
			}
			return
		}
		result.OK = true
		result.Present = present
		respond("")
	}))
}
