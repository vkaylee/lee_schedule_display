package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestPrivateBookingReadsFollowCurrentPermission(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin,display_name) VALUES ('viewer',X'01',X'02',0,''),('admin',X'01',X'02',1,''),('secret_booker',X'01',X'02',0,'Secret Booker');
INSERT INTO rooms(name) VALUES('room');
INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'secret booking','secret host',1,100,200),(1,'public booking','public host',0,200,300);
INSERT INTO booking_audit(actor_id,booking_id,action,detail,created_at) VALUES(3,1,'create','',100),(3,1,'update','[{"field":"title","old":"secret old title","new":"secret booking"}]',101),(2,2,'create','',100),(2,2,'update','[{"field":"title","old":"secret prior title","new":"public booking"},{"field":"private","old":true,"new":false}]',101);
INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id) VALUES(1,'secret series','secret series host',1,'{}',1),(1,'public series','public series host',0,'{}',1),(1,'secret creator series','secret creator host',1,'{}',3);
INSERT INTO series_audit(actor_id,series_id,action,created_at) VALUES(3,3,'create',100),(2,2,'create',100);
INSERT INTO occurrence_audit(actor_id,series_id,original_starts,action,created_at) VALUES(3,2,300,'update',100);
INSERT INTO series_occurrences(series_id,original_starts,starts,ends,private,title,organizer) VALUES(1,100,100,200,NULL,NULL,NULL),(1,200,200,300,0,'public occurrence','public occurrence host'),(2,300,300,400,1,'secret occurrence','secret occurrence host'),(1,400,400,500,0,NULL,'visible override'),(3,500,500,600,NULL,NULL,NULL);`); err != nil {
		t.Fatal(err)
	}
	viewer, admin := strings.Repeat("v", 43), strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(viewer), time.Now().Add(time.Hour).Unix(), tokenHash(admin), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	get := func(path, token string) string {
		r := httptest.NewRequest("GET", "https://example.test"+path, nil)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK || !json.Valid(w.Body.Bytes()) {
			t.Fatalf("%s status=%d body=%s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	check := func(token string, canRead bool) {
		t.Helper()
		booking, series, audit := get("/api/bookings", token), get("/api/series", token), get("/api/bookings/audit", token)
		for _, secret := range []struct{ body, value string }{
			{booking, "secret booking"},
			{booking, "secret host"},
			{booking, "secret_booker"},
			{booking, "Secret Booker"},
			{series, "secret series"},
			{series, "secret series host"},
			{series, "secret occurrence"},
			{series, "secret occurrence host"},
			{series, "secret_booker"},
			{series, "Secret Booker"},
			{audit, "secret booking"},
			{audit, "secret old title"},
			{audit, "secret prior title"},
			{audit, "secret creator series"},
			{audit, "secret occurrence"},
			{audit, "secret_booker"},
			{audit, "Secret Booker"},
		} {
			if strings.Contains(secret.body, secret.value) != canRead {
				t.Fatalf("read=%v, value=%q, body=%s", canRead, secret.value, secret.body)
			}
		}
		if !strings.Contains(booking, "public booking") || !strings.Contains(series, "public occurrence") || !strings.Contains(audit, "public booking") {
			t.Fatal("public content missing")
		}
		var bookingItems []struct {
			ID         int64  `json:"id"`
			LastAction string `json:"last_action"`
		}
		if err := json.Unmarshal([]byte(booking), &bookingItems); err != nil || len(bookingItems) != 2 {
			t.Fatalf("decode bookings=%v %s", err, booking)
		}
		if (bookingItems[0].LastAction != "") != canRead {
			t.Fatalf("read=%v private booking last_action=%q", canRead, bookingItems[0].LastAction)
		}
		if bookingItems[1].LastAction != "update" {
			t.Fatalf("public booking last_action=%q", bookingItems[1].LastAction)
		}
		var seriesItems []struct {
			ID          int64 `json:"id"`
			Occurrences []struct {
				OriginalStarts int64  `json:"original_starts"`
				LastAction     string `json:"last_action"`
			} `json:"occurrences"`
		}
		if err := json.Unmarshal([]byte(series), &seriesItems); err != nil || len(seriesItems) != 3 {
			t.Fatalf("decode series=%v %s", err, series)
		}
		if (seriesItems[1].Occurrences[0].LastAction != "") != canRead {
			t.Fatalf("read=%v private occurrence last_action=%q", canRead, seriesItems[1].Occurrences[0].LastAction)
		}
		for _, path := range []string{"/api/bookings/audit?booking_id=1", "/api/bookings/audit?series_id=1", "/api/bookings/audit?series_id=3"} {
			r := httptest.NewRequest("GET", "https://example.test"+path, nil)
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			want := http.StatusForbidden
			if canRead {
				want = http.StatusOK
			}
			if w.Code != want {
				t.Fatalf("read=%v %s=%d want=%d", canRead, path, w.Code, want)
			}
		}
	}
	check(viewer, false)
	check(admin, true)
	if _, err := db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(1,'bookings.private.read')"); err != nil {
		t.Fatal(err)
	}
	check(viewer, true)
	if _, err := db.Exec("DELETE FROM role_permissions WHERE role_id=1 AND permission='bookings.private.read'"); err != nil {
		t.Fatal(err)
	}
	check(viewer, false)
	if _, err := db.Exec("INSERT INTO role_permissions(role_id,permission) VALUES(1,'bookings.manage')"); err != nil {
		t.Fatal(err)
	}
	check(viewer, true)
}
