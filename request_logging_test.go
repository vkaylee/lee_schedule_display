package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestRequestLoggingAndRecovery(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })

	r := chi.NewRouter()
	r.Use(requestLogging(netip.MustParseAddr("192.0.2.1")), recoverRequest)
	r.Get("/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("panic") {
			panic("sensitive-panic-value")
		}
		w.WriteHeader(http.StatusCreated)
	})

	for _, tc := range []struct {
		url    string
		status int
	}{
		{"/items/private-id?token=secret", http.StatusCreated},
		{"/items/private-id?panic=secret", http.StatusInternalServerError},
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, tc.url, nil)
		request.RemoteAddr = "192.0.2.1:1234"
		request.Header.Set("X-Real-IP", "2001:db8::1234")
		request.Header.Set("X-Real-IP", "2001:db8::1234")
		r.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Fatalf("status = %d, want %d", response.Code, tc.status)
		}
		if response.Header().Get("X-Request-ID") == "" {
			t.Error("missing X-Request-ID")
		}
	}
	output := logs.String()
	for _, want := range []string{"/items/{id}", "/items/private-id", "2001:db8::1234", "201", "500", "panic", "goroutine"} {
		if !strings.Contains(output, want) {
			t.Errorf("log missing %q: %s", want, output)
		}
	}
	for _, secret := range []string{"secret", "sensitive-panic-value"} {
		if strings.Contains(output, secret) {
			t.Errorf("log contains sensitive value %q", secret)
		}
	}
}
