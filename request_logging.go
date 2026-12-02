package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"net/netip"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type requestIDKey struct{}

func requestLogging(trustedProxy netip.Addr) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var id [16]byte
			requestID := "unavailable"
			if _, err := rand.Read(id[:]); err == nil {
				requestID = hex.EncodeToString(id[:])
			}
			r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, requestID))
			w.Header().Set("X-Request-ID", requestID)
			wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			started := time.Now()
			path := r.URL.EscapedPath()
			defer func() {
				route := chi.RouteContext(r.Context()).RoutePattern()
				if route == "" {
					route = "unmatched"
				}
				status := wrapped.Status()
				if status == 0 {
					status = http.StatusOK
				}
				ip, ok := clientIP(r, trustedProxy)
				client := "unknown"
				if ok {
					client = ip.String()
				}
				log.Printf("http_request request_id=%s client_ip=%q method=%q path=%q route=%q status=%d bytes=%d duration=%s", requestID, client, r.Method, path, route, status, wrapped.BytesWritten(), time.Since(started))
			}()
			next.ServeHTTP(wrapped, r)
		})
	}
}

func recoverRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				log.Printf("http_panic request_id=%s stack=%s", r.Context().Value(requestIDKey{}), debug.Stack())
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
