package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"lee_schedule_display/recurrence"
)

const seriesPreviewLimit = 100
const seriesPreviewOccurrenceLimit = 100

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
	Starts    int64                   `json:"starts"`
	Ends      int64                   `json:"ends"`
	Conflicts []seriesPreviewConflict `json:"conflicts"`
}

type seriesPreviewResult struct {
	CheckedFrom    int64                     `json:"checked_from"`
	CheckedThrough int64                     `json:"checked_through"`
	Occurrences    []seriesPreviewOccurrence `json:"occurrences"`
	Truncated      bool                      `json:"truncated"`
}

func previewSeries(db *sql.DB, token, csrf string, b booking, rule recurrence.Rule) (seriesPreviewResult, error) {
	if b.RoomID <= 0 || b.Title == "" || strings.TrimSpace(b.Title) != b.Title || len(b.Title) > 256 || b.Organizer == "" || strings.TrimSpace(b.Organizer) != b.Organizer || len(b.Organizer) > 128 || rule.Start.Nanosecond() != 0 || rule.Duration%time.Second != 0 || rule.Location == nil {
		return seriesPreviewResult{}, errSeriesInvalid
	}
	anchor := time.Now().In(rule.Location).Truncate(time.Second)
	if rule.Start.After(anchor) {
		anchor = rule.Start.In(rule.Location)
	}
	horizon := anchor.AddDate(1, 0, 0)
	unbounded := rule.Count == 0 && rule.Until.IsZero()
	checkedFrom, checkedThrough := anchor, horizon
	from, to := anchor, horizon
	if unbounded {
		if horizon.After(time.Date(2401, 1, 1, 0, 0, 0, 0, time.UTC)) {
			return seriesPreviewResult{}, recurrence.ErrLimit
		}
	} else {
		if err := recurrence.ValidateForStorage(rule); err != nil {
			return seriesPreviewResult{}, err
		}
		from = rule.Start
		to = time.Date(2401, 1, 2, 0, 0, 0, 0, time.UTC).Add(recurrence.MaxDuration)
		checkedFrom = rule.Start
	}
	occurrences, err := recurrence.Expand(rule, from, to)
	if err != nil {
		return seriesPreviewResult{}, err
	}
	if len(occurrences) == 0 {
		return seriesPreviewResult{}, errSeriesInvalid
	}
	for i := 1; i < len(occurrences); i++ {
		if occurrences[i].Start.Before(occurrences[i-1].End) {
			return seriesPreviewResult{}, errSeriesConflict
		}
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
	var active bool
	if err = tx.QueryRow("SELECT active FROM rooms WHERE id=?", b.RoomID).Scan(&active); errors.Is(err, sql.ErrNoRows) || err == nil && !active {
		return seriesPreviewResult{}, errSeriesInvalid
	} else if err != nil {
		return seriesPreviewResult{}, err
	}
	materializeFrom, materializeThrough := anchor.Add(-recurrence.MaxDuration), horizon
	if len(occurrences) > 0 {
		if !unbounded {
			materializeFrom = occurrences[0].Start.Add(-recurrence.MaxDuration)
		}
		if !unbounded || occurrences[len(occurrences)-1].End.After(materializeThrough) {
			materializeThrough = occurrences[len(occurrences)-1].End
		}
	}
	if err = materializeUnboundedRoomTx(tx, materializeFrom, materializeThrough, b.RoomID); err != nil {
		return seriesPreviewResult{}, err
	}
	result := seriesPreviewResult{CheckedFrom: checkedFrom.Unix(), CheckedThrough: checkedThrough.Unix(), Occurrences: make([]seriesPreviewOccurrence, 0, min(len(occurrences), seriesPreviewOccurrenceLimit))}
	if !unbounded && len(occurrences) > 0 {
		result.CheckedThrough = occurrences[len(occurrences)-1].End.Unix()
	}
	for _, occurrence := range occurrences {
		item := seriesPreviewOccurrence{Starts: occurrence.Start.Unix(), Ends: occurrence.End.Unix(), Conflicts: []seriesPreviewConflict{}}
		rows, queryErr := tx.Query(`SELECT 'booking',b.id,b.room_id,b.starts,b.ends,b.title,b.organizer,b.private FROM bookings b WHERE b.room_id=? AND b.canceled=0 AND b.starts<? AND b.ends>? UNION ALL SELECT 'series',s.id,COALESCE(o.room_id,s.room_id),o.starts,o.ends,COALESCE(o.title,s.title),COALESCE(o.organizer,s.organizer),COALESCE(o.private,s.private) FROM booking_series s JOIN series_occurrences o ON o.series_id=s.id WHERE s.canceled=0 AND o.canceled=0 AND COALESCE(o.room_id,s.room_id)=? AND o.starts<? AND o.ends>? ORDER BY 4 LIMIT ?`, b.RoomID, item.Ends, item.Starts, b.RoomID, item.Ends, item.Starts, seriesPreviewLimit+1)
		if queryErr != nil {
			return seriesPreviewResult{}, queryErr
		}
		for rows.Next() {
			var c seriesPreviewConflict
			if err = rows.Scan(&c.Kind, &c.ID, &c.RoomID, &c.Starts, &c.Ends, &c.Title, &c.Organizer, &c.Private); err != nil {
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
		if err = rows.Err(); err != nil {
			rows.Close()
			return seriesPreviewResult{}, err
		}
		if err = rows.Close(); err != nil {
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

func registerSeriesPreview(mux *http.ServeMux, db *sql.DB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck, zone *time.Location) {
	mux.HandleFunc("POST /api/series/preview", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var x seriesInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&x) != nil || decoder.Decode(&struct{}{}) != io.EOF || x.Starts < 0 || x.Starts > 253402300799 || x.Duration <= 0 || x.Duration > int64(recurrence.MaxDuration/time.Second) {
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
		result, err := previewSeries(db, token, csrf, booking{RoomID: x.RoomID, Title: x.Title, Organizer: x.Organizer, Private: x.Private}, rule)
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
