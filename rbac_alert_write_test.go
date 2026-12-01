package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestAlertAcknowledgePermission(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES('viewer',X'01',X'02',0); INSERT INTO conflict_alerts(series_a,original_a,series_b,original_b) VALUES(1,100,2,100)`); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("v", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	request := func(csrf string) int {
		r := httptest.NewRequest("POST", "https://example.test/api/alerts/1/acknowledge", nil)
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := request("csrf"); got != 403 {
		t.Fatalf("viewer=%d", got)
	}
	if _, err := db.Exec("INSERT INTO role_permissions VALUES(1,'alerts.acknowledge')"); err != nil {
		t.Fatal(err)
	}
	if got := request("wrong"); got != 403 {
		t.Fatalf("csrf=%d", got)
	}
	if got := request("csrf"); got != 204 {
		t.Fatalf("authorized=%d", got)
	}
	if _, err := db.Exec("UPDATE conflict_alerts SET acknowledged=0; DELETE FROM role_permissions WHERE permission='alerts.acknowledge'"); err != nil {
		t.Fatal(err)
	}
	if got := request("csrf"); got != 403 {
		t.Fatalf("revoked=%d", got)
	}
	var ack int
	if err := db.QueryRow("SELECT acknowledged FROM conflict_alerts WHERE id=1").Scan(&ack); err != nil || ack != 0 {
		t.Fatalf("ack=%d err=%v", ack, err)
	}
}
