package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestScheduleEventsRejectsUnauthenticatedSession(t *testing.T) {
	_, handler, _, _ := setupSeriesScopeTest(t, time.UTC)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/session/events", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestScheduleEventsRevokeStopsSessionStreamAndPayloadIsAnonymous(t *testing.T) {
	db, handler, token, _ := setupSeriesScopeTest(t, time.UTC)
	server := httptest.NewServer(handler)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/session/events", nil)
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	reader := bufio.NewReader(resp.Body)
	if line, err := reader.ReadString('\n'); err != nil || line != ": connected\n" {
		t.Fatalf("initial: %q %v", line, err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	publishScheduleChange(&WriteDB{db})
	if line, err := reader.ReadString('\n'); err != nil || line != "event: schedule\n" {
		t.Fatalf("event: %q %v", line, err)
	}
	if line, err := reader.ReadString('\n'); err != nil || line != "data: {}\n" {
		t.Fatalf("data: %q %v", line, err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("DELETE FROM sessions WHERE token_hash=?", tokenHash(token)); err != nil {
		t.Fatal(err)
	}
	publishScheduleChange(&WriteDB{db})
	if _, err = reader.ReadString('\n'); err != io.EOF {
		t.Fatalf("stream remained open: %v", err)
	}
}

func TestScheduleEventsDeviceRevocationStopsStream(t *testing.T) {
	db, handler, _, _ := setupSeriesScopeTest(t, time.UTC)
	id := strings.Repeat("a", 32)
	insertTestDisplay(t, db, 1, id)
	server := httptest.NewServer(handler)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/display/"+id+"/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	reader := bufio.NewReader(resp.Body)
	if line, err := reader.ReadString('\n'); err != nil || line != ": connected\n" {
		t.Fatalf("initial: %q %v", line, err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE devices SET revoked=1 WHERE public_id=?", id); err != nil {
		t.Fatal(err)
	}
	publishScheduleChange(&WriteDB{db})
	if _, err = reader.ReadString('\n'); err != io.EOF {
		t.Fatalf("stream remained open: %v", err)
	}
}
