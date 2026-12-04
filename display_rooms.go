package main

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type publicEntry struct {
	Starts    int64  `json:"starts"`
	Ends      int64  `json:"ends"`
	Title     string `json:"title,omitempty"`
	Organizer string `json:"organizer,omitempty"`
	Private   bool   `json:"private,omitempty"`
}
type publicRoom struct {
	Room        string        `json:"room"`
	Entries     []publicEntry `json:"entries"`
	ValidUntil  *int64        `json:"valid_until"`
	Unavailable bool          `json:"unavailable"`
}

func readDisplayConfig(raw string) (displayConfig, error) {
	c := defaultDisplayConfig()
	if raw != "" {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			return c, err
		}
		// Legacy stored branding lived at the root; writes still require the current schema.
		var legacy struct {
			Organization string `json:"organization"`
			Logo         string `json:"logo"`
		}
		if err := json.Unmarshal([]byte(raw), &legacy); err != nil {
			return c, err
		}
		delete(fields, "organization")
		delete(fields, "logo")
		canonical, err := json.Marshal(fields)
		if err != nil {
			return c, err
		}
		if err := json.Unmarshal(canonical, &c); err != nil {
			return c, err
		}
		for i := range c.Blocks {
			if c.Blocks[i].Type == "branding" {
				if c.Blocks[i].Organization == "" {
					c.Blocks[i].Organization = legacy.Organization
				}
				if c.Blocks[i].Logo == "" {
					c.Blocks[i].Logo = legacy.Logo
				}
			}
		}
	}
	if c.Width > 0 && c.Height > 0 {
		autoCols, autoRows := gridForResolution(c.Width, c.Height)
		if c.Cols != autoCols || c.Rows != autoRows {
			oldCols := c.Cols
			if oldCols <= 0 {
				oldCols = defaultDisplayCols
			}
			oldRows := c.Rows
			if oldRows <= 0 {
				oldRows = defaultDisplayRows
				for _, b := range c.Blocks {
					if b.Y+b.H > oldRows {
						oldRows = b.Y + b.H
					}
				}
			}
			c.Blocks = fitBlocksToGrid(c.Blocks, oldCols, oldRows, autoCols, autoRows)
			c.Cols = autoCols
			c.Rows = autoRows
		}
	}
	if !validDisplayConfig(c) {
		return c, errors.New("invalid display config")
	}
	return c, nil
}

func loadPublicRoom(tx *sql.Tx, roomID, now int64) publicRoom {
	unavailable := publicRoom{Entries: []publicEntry{}, Unavailable: true}
	var result publicRoom
	var active, showTitle, showOrganizer bool
	if err := tx.QueryRow("SELECT name,active,show_title,show_organizer FROM rooms WHERE id=?", roomID).Scan(&result.Room, &active, &showTitle, &showOrganizer); err != nil || !active {
		return unavailable
	}
	rows, err := tx.Query("SELECT starts,ends,title,organizer,private FROM (SELECT starts,ends,title,organizer,private FROM bookings WHERE room_id=? AND canceled=0 AND ends>? UNION ALL SELECT o.starts,o.ends,CASE WHEN s.private=1 AND o.title IS NULL THEN '' ELSE COALESCE(o.title,s.title) END AS title,CASE WHEN s.private=1 AND o.organizer IS NULL THEN '' ELSE COALESCE(o.organizer,s.organizer) END AS organizer,COALESCE(o.private,s.private) AS private FROM series_occurrences o JOIN booking_series s ON s.id=o.series_id WHERE s.canceled=0 AND COALESCE(o.room_id,s.room_id)=? AND o.canceled=0 AND o.ends>?) ORDER BY starts,ends LIMIT 101", roomID, now, roomID, now)
	if err != nil {
		return unavailable
	}
	result.Entries = []publicEntry{}
	for rows.Next() {
		var e publicEntry
		var title, organizer string
		var private bool
		if rows.Scan(&e.Starts, &e.Ends, &title, &organizer, &private) != nil {
			_ = rows.Close()
			return unavailable
		}
		if showTitle || showOrganizer {
			if private {
				e.Private = true
			} else {
				if showTitle {
					e.Title = title
				}
				if showOrganizer {
					e.Organizer = organizer
				}
			}
		}
		result.Entries = append(result.Entries, e)
	}
	if rows.Err() != nil {
		_ = rows.Close()
		return unavailable
	}
	if rows.Close() != nil {
		return unavailable
	}
	var maxEnd int64
	for i, e := range result.Entries {
		if i > 0 && e.Starts < maxEnd {
			conflictAt := e.Starts
			if conflictAt < now {
				conflictAt = now
			}
			if result.ValidUntil == nil || conflictAt < *result.ValidUntil {
				result.ValidUntil = &conflictAt
			}
			break
		}
		if e.Ends > maxEnd {
			maxEnd = e.Ends
		}
	}
	if len(result.Entries) > 100 {
		cutoff := result.Entries[100].Starts
		if result.ValidUntil == nil || cutoff < *result.ValidUntil {
			result.ValidUntil = &cutoff
		}
		result.Entries = result.Entries[:100]
	}
	coverage, err := trustedDisplayCoverage(tx, roomID, now)
	if err != nil {
		return unavailable
	}
	if coverage.Valid && (result.ValidUntil == nil || coverage.Int64 < *result.ValidUntil) {
		result.ValidUntil = &coverage.Int64
	}
	return result
}
