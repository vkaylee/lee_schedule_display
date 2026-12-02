package main

import (
	"database/sql"
	"errors"
	"time"
)

var errBookingEnded = errors.New("booking_ended")
var errBookingEndInPast = errors.New("booking_end_in_past")

func checkOccurrenceTimes(oldEnds, newEnds int64, cancel bool, now int64) error {
	if oldEnds <= now {
		return errBookingEnded
	}
	if !cancel && newEnds <= now {
		return errBookingEndInPast
	}
	return nil
}

func mutateOccurrence(db *WriteDB, token, csrf string, series, original int64, b booking, cancel bool) error {
	if series <= 0 || original < 0 || b.Version < 1 {
		return errSeriesInvalid
	}
	if !cancel && (!validBookingMeta(b.RoomID, b.Title, b.Organizer) || b.Starts < 0 || b.Ends <= b.Starts || b.Ends > 253402300799) {
		return errSeriesInvalid
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
		return err
	}
	actor, allowed, err := txActorPermission(tx, token, csrf, "bookings.manage")
	if errors.Is(err, sql.ErrNoRows) {
		return errSeriesUnauthorized
	}
	if err != nil {
		return err
	}
	if !allowed {
		return errSeriesForbidden
	}
	var oldOcc booking
	var seriesCanceled bool
	err = tx.QueryRow("SELECT o.version,o.canceled,s.canceled,COALESCE(o.room_id,s.room_id),COALESCE(o.title,s.title),COALESCE(o.organizer,s.organizer),COALESCE(o.private,s.private),o.starts,o.ends FROM series_occurrences o JOIN booking_series s ON s.id=o.series_id WHERE o.series_id=? AND o.original_starts=?", series, original).Scan(&oldOcc.Version, &oldOcc.Canceled, &seriesCanceled, &oldOcc.RoomID, &oldOcc.Title, &oldOcc.Organizer, &oldOcc.Private, &oldOcc.Starts, &oldOcc.Ends)
	if err != nil {
		return err
	}
	if oldOcc.Canceled || seriesCanceled || oldOcc.Version != b.Version {
		return errSeriesConflict
	}
	if err = checkOccurrenceTimes(oldOcc.Ends, b.Ends, cancel, time.Now().Unix()); err != nil {
		return err
	}
	var detail string
	if !cancel {
		var active bool
		err = tx.QueryRow("SELECT active FROM rooms WHERE id=?", b.RoomID).Scan(&active)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !active {
			return errSeriesInvalid
		}
		if err != nil {
			return err
		}
		if err = materializeUnboundedRoomTx(tx, time.Unix(b.Starts, 0), time.Unix(b.Ends, 0), b.RoomID); err != nil {
			return err
		}
		var conflict bool
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM bookings WHERE room_id=? AND canceled=0 AND starts<? AND ends>? UNION ALL SELECT 1 FROM series_occurrences o JOIN booking_series s ON s.id=o.series_id WHERE s.canceled=0 AND o.canceled=0 AND COALESCE(o.room_id,s.room_id)=? AND NOT(o.series_id=? AND o.original_starts=?) AND o.starts<? AND o.ends>?)`, b.RoomID, b.Ends, b.Starts, b.RoomID, series, original, b.Ends, b.Starts).Scan(&conflict)
		if err != nil {
			return err
		}
		if conflict {
			return errSeriesConflict
		}
		detail = encodeScheduleDiff(tx, oldOcc.RoomID, oldOcc.Title, oldOcc.Organizer, oldOcc.Private, oldOcc.Starts, oldOcc.Ends, b.RoomID, b.Title, b.Organizer, b.Private, b.Starts, b.Ends)
		if err = checkOccurrenceTimes(oldOcc.Ends, b.Ends, false, time.Now().Unix()); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE series_occurrences SET room_id=?,title=?,organizer=?,private=?,starts=?,ends=?,version=version+1 WHERE series_id=? AND original_starts=?", b.RoomID, b.Title, b.Organizer, b.Private, b.Starts, b.Ends, series, original)
	} else {
		if err = checkOccurrenceTimes(oldOcc.Ends, 0, true, time.Now().Unix()); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE series_occurrences SET canceled=1,version=version+1 WHERE series_id=? AND original_starts=?", series, original)
	}
	if err != nil {
		return err
	}
	action := "update"
	if cancel {
		action = "cancel"
	}
	if _, err = tx.Exec("INSERT INTO occurrence_audit(actor_id,series_id,original_starts,action,detail,created_at) VALUES(?,?,?,?,?,?)", actor, series, original, action, detail, time.Now().Unix()); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	publishScheduleChange(db)
	return nil
}
