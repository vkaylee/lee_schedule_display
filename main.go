package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	_ "modernc.org/sqlite"
)

//go:embed all:web/dist
var assets embed.FS

func handler() http.Handler { return handlerWithDatabasePools(nil, nil, "", netip.Addr{}, time.UTC) }

func handlerWithDatabasePools(writeDB *WriteDB, readDB *ReadDB, origin string, trustedProxy netip.Addr, timezone *time.Location) http.Handler {
	return handlerWithDatabasePoolsSetup(writeDB, readDB, origin, trustedProxy, timezone, nil)
}

func handlerWithDatabasePoolsSetup(writeDB *WriteDB, readDB *ReadDB, origin string, trustedProxy netip.Addr, timezone *time.Location, setup *setupState) http.Handler {
	return handlerWithRateLimits(writeDB, readDB, origin, trustedProxy, timezone, setup, newFailedLoginLimit(maxFailedLoginBuckets))
}

func handlerWithRateLimits(writeDB *WriteDB, readDB *ReadDB, origin string, trustedProxy netip.Addr, timezone *time.Location, setup *setupState, failedLoginLimit *failedLoginLimit) http.Handler {
	dist, err := fs.Sub(assets, "web/dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(dist))
	mux := chi.NewRouter()
	mux.Use(requestLogging(trustedProxy), recoverRequest)
	mux.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.MethodFunc(http.MethodHead, "/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
	})
	mux.Get("/api/timezone", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"timezone": timezone.String()})
	})
	if writeDB.valid() && readDB.valid() {
		auth := authHandlerWithLimits(writeDB, readDB, origin, trustedProxy, timezone, setup, failedLoginLimit)
		mux.Handle("/api/setup/status", auth)
		mux.Handle("/api/setup", auth)
		mux.Handle("/api/login", auth)
		mux.Handle("/api/logout", auth)
		mux.Handle("/api/session", auth)
		mux.Handle("/api/session/*", auth)
		mux.Handle("/api/session/refresh", auth)
		mux.Handle("/api/session/language", auth)
		mux.Handle("/api/users", auth)
		mux.Handle("/api/users/*", auth)
		mux.Handle("/api/admin/ldap", auth)
		mux.Handle("/api/admin/ldap/test", auth)
		mux.Handle("/api/admin/token-lifetime", auth)
		mux.Handle("/api/admin/rbac-audit", auth)
		mux.Handle("/api/admin/database/*", auth)
		mux.Handle("/api/roles", auth)
		mux.Handle("/api/roles/*", auth)
		mux.Handle("/api/rooms", auth)
		mux.Handle("/api/rooms/*", auth)
		mux.Handle("/api/bookings", auth)
		mux.Handle("/api/bookings/*", auth)
		mux.Handle("/api/series", auth)
		mux.Handle("/api/series/*", auth)
		mux.Handle("/api/alerts", auth)
		mux.Handle("/api/alerts/*", auth)
		mux.Handle("/api/devices", auth)
		mux.Handle("/api/devices/*", auth)
		mux.Handle("/api/display/*", auth)
	}
	mux.HandleFunc("/api/*", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/*", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" {
			if f, err := dist.Open(name); err == nil {
				_ = f.Close()
			} else if strings.Contains(name, ".") {
				http.NotFound(w, r)
				return
			} else {
				r.URL.Path = "/"
			}
		}
		files.ServeHTTP(w, r)
	})
	return mux
}

func newServer(h http.Handler) *http.Server {
	return &http.Server{Addr: "127.0.0.1:8080", Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second}
}

func validOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http"
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "backup" {
		if len(os.Args) != 4 {
			log.Fatal("usage: server backup SOURCE DESTINATION")
		}
		if err := backupSQLite(os.Args[2], os.Args[3]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && (len(os.Args) != 3 || os.Args[1] != "bootstrap") {
		log.Fatal("usage: server bootstrap USERNAME (password on stdin) or server backup SOURCE DESTINATION")
	}
	path := os.Getenv("DATABASE_PATH")
	if path == "" {
		path = "schedule.db"
	}
	readLimit, err := databaseReadLimit(os.Getenv("DB_MAX_READ_CONNS"))
	if err != nil {
		log.Fatal(err)
	}
	readDB, writeDB, err := openDatabasePools(path, readLimit)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = writeDB.Close() }()
	defer func() { _ = readDB.Close() }()
	if err := writeDB.Ping(); err != nil {
		log.Fatal(err)
	}
	if err := migrate(writeDB); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		password, err := readPassword(os.Stdin)
		if err != nil {
			log.Fatal(err)
		}
		if err := bootstrap(writeDB, os.Args[2], password); err != nil {
			log.Fatal(err)
		}
		return
	}
	if _, _, err := presenceSourcePin(os.Getenv("PRESENCE_SOURCE_PIN")); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("PRESENCE_TOKEN_KEY") != "" {
		if _, err := presenceTokenCipher(); err != nil {
			log.Fatal(err)
		}
	}
	dev := os.Getenv("ENV_DEV") == "true"
	origin := os.Getenv("APP_ORIGIN")
	if origin == "" {
		origin = "http://localhost:8080"
	}
	if !validOrigin(origin) {
		log.Fatal("APP_ORIGIN must be a valid http:// or https:// origin without path, query, or fragment")
	}
	if u, err := url.Parse(origin); err == nil && u.Scheme == "http" {
		log.Printf("WARNING: APP_ORIGIN %s uses plain HTTP without TLS; session cookies omit Secure on non-localhost hosts and traffic is unencrypted", origin)
	}
	if err := resetDevAccount(writeDB, dev, os.Getenv("DEV_USERNAME"), os.Getenv("DEV_PASSWORD")); err != nil {
		log.Fatal(err)
	}
	if err := loadLDAPSettings(readDB); err != nil {
		log.Fatal(err)
	}
	var trustedProxy netip.Addr
	if value := os.Getenv("TRUSTED_PROXY_IP"); value != "" {
		trustedProxy, err = netip.ParseAddr(value)
		if err != nil || trustedProxy.Zone() != "" {
			log.Fatal("TRUSTED_PROXY_IP must be a single IP address without a zone")
		}
	}
	zone := os.Getenv("APP_TIMEZONE")
	if zone == "" {
		zone = "UTC"
	}
	timezone, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" {
		log.Fatal("APP_TIMEZONE must be a valid IANA timezone")
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	go conflictWorker(context.Background(), writeDB, func() time.Time { return time.Now().In(timezone) }, ticker.C)
	go func() {
		cleanupTicker := time.NewTicker(time.Hour)
		defer cleanupTicker.Stop()
		for range cleanupTicker.C {
			if err := cleanupExpiredSessions(context.Background(), writeDB, time.Now()); err != nil {
				log.Printf("session cleanup failed: %v", err)
			}
		}
	}()
	if err := cleanupExpiredSessions(context.Background(), writeDB, time.Now()); err != nil {
		log.Printf("session cleanup failed: %v", err)
	}
	setup, setupToken, err := initSetupState(readDB)
	if err != nil {
		log.Fatal(err)
	}
	if setupToken != "" {
		log.Printf("SETUP REQUIRED: open %s/setup and use one-time setup token: %s", origin, setupToken)
	}
	failedLoginLimit := newFailedLoginLimit(maxFailedLoginBuckets)
	loginLimitTicker := time.NewTicker(time.Minute)
	defer loginLimitTicker.Stop()
	go failedLoginLimit.runJanitor(context.Background(), loginLimitTicker.C)
	server := newServer(handlerWithRateLimits(writeDB, readDB, origin, trustedProxy, timezone, setup, failedLoginLimit))
	if addr := os.Getenv("LISTEN_ADDR"); addr != "" {
		server.Addr = addr
	}
	log.Printf("listening on HTTP %s; secure remote access requires a reverse proxy", server.Addr)
	log.Fatal(server.ListenAndServe())
}
