package main

import (
	"bufio"
	"context"
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func handlerWithAuth(db *sql.DB, origin string, trustedProxy netip.Addr) http.Handler {
	return handlerWithTimezone(db, origin, trustedProxy, time.UTC)
}

func handlerWithTimezone(db *sql.DB, origin string, trustedProxy netip.Addr, timezone *time.Location) http.Handler {
	if db == nil {
		return handlerWithDatabasePools(nil, nil, origin, trustedProxy, timezone)
	}
	return handlerWithDatabasePools(&WriteDB{db}, &ReadDB{db}, origin, trustedProxy, timezone)
}

func authHandler(db *sql.DB, origin string, trustedProxy netip.Addr, timezone *time.Location) http.Handler {
	if db == nil {
		return authHandlerWithReadPool(nil, nil, origin, trustedProxy, timezone)
	}
	return authHandlerWithReadPool(&WriteDB{db}, &ReadDB{db}, origin, trustedProxy, timezone)
}

func TestDatabasePoolTypes(t *testing.T) {
	readType := reflect.TypeOf((*ReadDB)(nil))
	writeType := reflect.TypeOf((*WriteDB)(nil))
	if readType == writeType || readType.AssignableTo(writeType) || writeType.AssignableTo(readType) {
		t.Fatal("read and write pools must be distinct non-assignable types")
	}
	if _, ok := readType.MethodByName("Exec"); ok {
		t.Fatal("read pool must not expose Exec")
	}
	if _, ok := readType.MethodByName("ExecContext"); ok {
		t.Fatal("read pool must not expose ExecContext")
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "database_pool.go" {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "sql" && sel.Sel.Name == "DB" {
				t.Errorf("%s:%d references sql.DB outside database_pool.go", name, fset.Position(sel.Pos()).Line)
			}
			if sel.Sel.Name == "db" {
				t.Errorf("%s:%d accesses raw .db outside database_pool.go", name, fset.Position(sel.Pos()).Line)
			}
			return true
		})
	}
}

func TestDatabaseReadLimit(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int
		bad   bool
	}{
		{"", 3, false}, {"1", 1, false}, {"3", 3, false},
		{"0", 0, true}, {"-1", 0, true}, {"abc", 0, true},
	} {
		got, err := databaseReadLimit(tc.value)
		if (err != nil) != tc.bad || (!tc.bad && got != tc.want) {
			t.Errorf("databaseReadLimit(%q) = %d, %v", tc.value, got, err)
		}
	}
}

func TestReadEndpointsUseReadPool(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "routes.db"), 3)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	if err := migrate(write); err != nil {
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1)"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("z", 43)
	if _, err := write.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithDatabasePools(write, read, "https://example.test", netip.Addr{}, time.UTC)
	for _, path := range []string{"/api/rooms", "/api/bookings", "/api/series", "/api/devices", "/api/users", "/api/alerts", "/api/alerts/status"} {
		t.Run(path, func(t *testing.T) {
			read.setMaxIdleConns(0)
			r := httptest.NewRequest(http.MethodGet, "https://example.test"+path, nil)
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			w := httptest.NewRecorder()
			before := read.Stats().MaxIdleClosed
			h.ServeHTTP(w, r)
			if w.Code != http.StatusOK || read.Stats().MaxIdleClosed <= before {
				t.Fatalf("status %d, read pool not used: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestAuthenticatedReadsWithoutWritePool(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "reads.db"), 3)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	if err := migrate(write); err != nil {
		write.Close()
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1)"); err != nil {
		write.Close()
		t.Fatal(err)
	}
	token := strings.Repeat("z", 43)
	if _, err := write.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		write.Close()
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO rooms(name) VALUES (?)", "room"); err != nil {
		write.Close()
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO bookings(room_id,title,organizer,private,starts,ends) VALUES(1,'b','o',0,100,200)"); err != nil {
		write.Close()
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO booking_series(room_id,title,organizer,private,rule,actor_id) VALUES(1,'s','o',0,'{}',1)"); err != nil {
		write.Close()
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO devices(name, public_id) VALUES (?, ?)", "panel", strings.Repeat("a", 32)); err != nil {
		write.Close()
		t.Fatal(err)
	}
	h := handlerWithDatabasePools(write, read, "https://example.test", netip.Addr{}, time.UTC)
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/session", "/api/rooms", "/api/bookings", "/api/bookings/audit", "/api/bookings/audit?booking_id=1", "/api/bookings/audit?series_id=1", "/api/series", "/api/devices", "/api/devices/1/display", "/api/users", "/api/alerts", "/api/alerts/status", "/api/admin/token-lifetime", "/api/admin/ldap", "/api/roles", "/api/admin/rbac-audit"} {
		t.Run(path, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "https://example.test"+path, nil)
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("read with write pool closed: status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

func TestPublicDisplayReadsWithoutWritePool(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "display.db"), 3)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	if err := migrate(write); err != nil {
		write.Close()
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	if _, err := write.Exec("INSERT INTO devices(name, public_id) VALUES (?, ?)", "panel", id); err != nil {
		write.Close()
		t.Fatal(err)
	}
	h := handlerWithDatabasePools(write, read, "https://example.test", netip.Addr{}, time.UTC)
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://example.test/api/display/"+id, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("display read with write pool closed: status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestWriteEndpointsUseWritablePool(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "writes.db"), 3)
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	if err := migrate(write); err != nil {
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1)"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("z", 43)
	if _, err := write.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	h := handlerWithDatabasePools(write, read, "https://example.test", netip.Addr{}, time.UTC)
	for _, tc := range []struct{ path, body string }{
		{"/api/rooms", `{"name":"room"}`},
		{"/api/devices", `{"name":"panel"}`},
		{"/api/bookings", `{"room_id":1,"title":"meeting","organizer":"admin","private":false,"starts":10000000000,"ends":10000000100}`},
		{"/api/series", `{"room_id":1,"title":"series","organizer":"admin","private":false,"starts":11000000000,"duration_seconds":3600,"frequency":1,"interval":1,"count":2}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "https://example.test"+tc.path, strings.NewReader(tc.body))
			r.Header.Set("Origin", "https://example.test")
			r.Header.Set("X-CSRF-Token", "csrf")
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusCreated {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
		})
	}
	for _, table := range []string{"rooms", "devices", "bookings"} {
		var count int
		if err := write.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != 1 {
			t.Fatalf("%s: count=%d err=%v", table, count, err)
		}
	}
}

func TestWALBackupAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.db")
	read, write, err := openDatabasePools(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	if _, err := write.Exec("CREATE TABLE test(value INTEGER); INSERT INTO test VALUES (42)"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := backupSQLite(path, backup); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, backup} {
		db, err := sql.Open("sqlite", file)
		if err != nil {
			t.Fatal(err)
		}
		var value int
		err = db.QueryRow("SELECT value FROM test").Scan(&value)
		db.Close()
		if err != nil || value != 42 {
			t.Fatalf("reopen %s: value=%d err=%v", file, value, err)
		}
	}
}

func TestDatabasePoolsRejectInvalidPath(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "missing", "test.db"), 3)
	if err == nil || read != nil || write != nil {
		t.Fatalf("invalid path: read=%v write=%v err=%v", read, write, err)
	}
}

func TestDatabasePoolsRejectMemory(t *testing.T) {
	for _, path := range []string{":memory:", "file::memory:?cache=shared", "file:test?mode=memory&cache=shared"} {
		if read, write, err := openDatabasePools(path, 3); err == nil {
			read.Close()
			write.Close()
			t.Errorf("accepted memory database %q", path)
		}
	}
}

func TestDatabasePoolsShareCommittedData(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "test.db"), 3)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	if write.Stats().MaxOpenConnections != 1 || read.Stats().MaxOpenConnections != 3 {
		t.Fatal("unexpected pool limits")
	}
	if _, err := write.Exec("CREATE TABLE test (value INTEGER); INSERT INTO test VALUES (42)"); err != nil {
		t.Fatal(err)
	}
	var value int
	if err := read.QueryRow("SELECT value FROM test").Scan(&value); err != nil || value != 42 {
		t.Fatalf("read = %d, %v", value, err)
	}
	if err := read.QueryRow("INSERT INTO test VALUES (1) RETURNING value").Scan(&value); err == nil {
		t.Fatal("read pool accepted write")
	}
	readTx, err := read.BeginTx(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readTx.Exec("INSERT INTO test VALUES (2)"); err == nil {
		readTx.Rollback()
		t.Fatal("read pool transaction accepted write")
	}
	readTx.Rollback()
	tx, err := read.BeginTx(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := tx.QueryRow("SELECT value FROM test").Scan(&value); err != nil {
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO test VALUES (43)"); err != nil {
		t.Fatalf("write while reading: %v", err)
	}
}

func TestWriteTxReadsOwnUncommittedDataAndRollsBack(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "tx.db"), 3)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	if _, err := write.Exec("CREATE TABLE test (value INTEGER)"); err != nil {
		t.Fatal(err)
	}
	tx, err := write.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO test VALUES (99)"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM test WHERE value=99").Scan(&count); err != nil || count != 1 {
		tx.Rollback()
		t.Fatalf("write tx uncommitted read: count=%d err=%v", count, err)
	}
	if err := read.QueryRow("SELECT COUNT(*) FROM test WHERE value=99").Scan(&count); err != nil || count != 0 {
		tx.Rollback()
		t.Fatalf("read pool saw uncommitted write: count=%d err=%v", count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := read.QueryRow("SELECT COUNT(*) FROM test").Scan(&count); err != nil || count != 0 {
		t.Fatalf("post-rollback count=%d err=%v", count, err)
	}
}

func TestScheduleSSEWorksAcrossTypedPools(t *testing.T) {
	read, write, err := openDatabasePools(filepath.Join(t.TempDir(), "sse.db"), 3)
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	if err := migrate(write); err != nil {
		t.Fatal(err)
	}
	if _, err := write.Exec("INSERT INTO users(username,salt,password_hash,is_admin) VALUES('admin',X'01',X'02',1)"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("s", 43)
	if _, err := write.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?)", tokenHash(token), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	pubID := strings.Repeat("b", 32)
	if _, err := write.Exec("INSERT INTO devices(name,public_id) VALUES('panel',?)", pubID); err != nil {
		t.Fatal(err)
	}
	h := handlerWithDatabasePools(write, read, "https://example.test", netip.Addr{}, time.UTC)
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/session/events", nil)
	req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session events status=%d", resp.StatusCode)
	}
	r := bufio.NewReader(resp.Body)
	if line, err := r.ReadString('\n'); err != nil || line != ": connected\n" {
		t.Fatalf("initial=%q err=%v", line, err)
	}
	if _, err := r.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	create, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/rooms", strings.NewReader(`{"name":"Boardroom"}`))
	create.Header.Set("Origin", "https://example.test")
	create.Header.Set("X-CSRF-Token", "csrf")
	create.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	if res, err := http.DefaultClient.Do(create); err != nil || res.StatusCode != http.StatusCreated {
		t.Fatalf("create room: res=%v err=%v", res, err)
	} else {
		res.Body.Close()
	}
	if line, err := r.ReadString('\n'); err != nil || line != "event: schedule\n" {
		t.Fatalf("schedule event=%q err=%v", line, err)
	}
}
