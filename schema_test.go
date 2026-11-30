package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

func TestVersion19DatabaseMigratesWithoutDataLoss(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema19Fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,username,salt,password_hash) VALUES(7,'admin',X'01',X'02');
INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(X'03',7,'csrf',1234);
INSERT INTO rooms(id,name) VALUES(8,'Room');
INSERT INTO booking_series(id,room_id,title,organizer,private,rule,actor_id) VALUES(9,8,'Title','Organizer',0,'rule',7);
INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(9,100,100,200);
INSERT INTO devices(id,name,language,display_config,public_id) VALUES(10,'Display','en','{}','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
PRAGMA user_version=19`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	var userCount, sessionCount, seriesCount, occurrenceCount, version int
	var username, language string
	if err := db.QueryRow(`SELECT username FROM users WHERE id=7`).Scan(&username); err != nil || username != "admin" {
		t.Fatalf("user data lost: username=%q err=%v", username, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sessions WHERE user_id=7`).Scan(&sessionCount); err != nil || sessionCount != 1 {
		t.Fatalf("session data lost: count=%d err=%v", sessionCount, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM booking_series WHERE id=9 AND actor_id=7`).Scan(&seriesCount); err != nil || seriesCount != 1 {
		t.Fatalf("series data lost: count=%d err=%v", seriesCount, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM series_occurrences WHERE series_id=9 AND original_starts=100`).Scan(&occurrenceCount); err != nil || occurrenceCount != 1 {
		t.Fatalf("occurrence data lost: count=%d err=%v", occurrenceCount, err)
	}
	if err := db.QueryRow(`SELECT language FROM devices WHERE id=10`).Scan(&language); err != nil || language != "en" {
		t.Fatalf("device data lost: language=%q err=%v", language, err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,username,salt,password_hash,language) VALUES(11,'zh',X'01',X'02','zh-CN')`); err != nil {
		t.Fatalf("zh-CN rejected for user: %v", err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM users WHERE id=7`).Scan(&userCount); err != nil || userCount != 1 {
		t.Fatalf("user count=%d err=%v", userCount, err)
	}
	if _, err := db.Exec(`UPDATE devices SET language='zh-CN' WHERE id=10`); err != nil {
		t.Fatalf("zh-CN rejected for device: %v", err)
	}
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 0 {
		t.Fatalf("user_version=%d err=%v", version, err)
	}
	var gooseVersion int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1`).Scan(&gooseVersion); err != nil || gooseVersion != 2 {
		t.Fatalf("gooseVersion=%d err=%v", gooseVersion, err)
	}
	var violations int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil || violations != 0 {
		t.Fatalf("foreign key violations=%d err=%v", violations, err)
	}
}

func TestVersion20DatabaseMigratesTo21WithoutDataLoss(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema19Fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA legacy_alter_table=ON;
ALTER TABLE users RENAME TO users_old;
CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE, salt BLOB NOT NULL, password_hash BLOB NOT NULL, active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')));
INSERT INTO users SELECT id,username,salt,password_hash,active,language FROM users_old;
DROP TABLE users_old;
ALTER TABLE devices RENAME TO devices_old;
CREATE TABLE devices (id INTEGER PRIMARY KEY, name TEXT NOT NULL, revoked INTEGER NOT NULL DEFAULT 0 CHECK(revoked IN (0,1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')), display_config TEXT NOT NULL DEFAULT '', public_id TEXT NOT NULL DEFAULT '');
INSERT INTO devices SELECT id,name,revoked,language,display_config,public_id FROM devices_old;
DROP TABLE devices_old;
PRAGMA legacy_alter_table=OFF;
CREATE UNIQUE INDEX devices_public_id ON devices(public_id) WHERE public_id<>'';
INSERT INTO users(id,username,salt,password_hash) VALUES(7,'admin',X'01',X'02');
INSERT INTO rooms(id,name) VALUES(8,'Room');
INSERT INTO booking_series(id,room_id,title,organizer,private,rule,actor_id) VALUES(9,8,'Title','Organizer',0,'rule',7);
INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(9,100,100,200);
PRAGMA user_version=20`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 0 {
		t.Fatalf("user_version=%d err=%v", version, err)
	}
	var gooseVersion int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1`).Scan(&gooseVersion); err != nil || gooseVersion != 2 {
		t.Fatalf("gooseVersion=%d err=%v", gooseVersion, err)
	}
	var skipped int
	if err := db.QueryRow(`SELECT skipped FROM series_occurrences WHERE series_id=9 AND original_starts=100`).Scan(&skipped); err != nil || skipped != 0 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	if _, err := db.Exec(`INSERT INTO series_creation_keys(actor_id,idempotency_key,payload_hash,series_id,created_at) VALUES(7,'k1',X'aa',9,1000)`); err != nil {
		t.Fatalf("series_creation_keys insert failed: %v", err)
	}
	var violations int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil || violations != 0 {
		t.Fatalf("foreign key violations=%d err=%v", violations, err)
	}
}

func TestVersion20MigrationFailureRollsBack(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema19Fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,username,salt,password_hash) VALUES(7,'admin',X'01',X'02');
DROP TABLE series_occurrences;
PRAGMA user_version=20`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err == nil {
		t.Fatal("migration accepted missing series_occurrences table")
	}
	var version, users int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 20 {
		t.Fatalf("version=%d err=%v", version, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM users WHERE id=7`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("user count=%d err=%v", users, err)
	}
}

func TestMigrationRejectsForeignKeyViolations(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema19Fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(X'03',999,'csrf',1234); PRAGMA user_version=19`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err == nil {
		t.Fatal("migration accepted a foreign key violation")
	}
	var version, count int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 19 {
		t.Fatalf("version=%d err=%v", version, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sessions WHERE user_id=999`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("session count=%d err=%v", count, err)
	}
}

func TestVersion19MigrationFailureRollsBack(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema19Fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,username,salt,password_hash) VALUES(7,'admin',X'01',X'02');
DROP TABLE devices;
PRAGMA user_version=19`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err == nil {
		t.Fatal("migration accepted missing devices table")
	}
	var version, migrationTables, users int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 19 {
		t.Fatalf("version=%d err=%v", version, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name LIKE '%_migration'`).Scan(&migrationTables); err != nil || migrationTables != 0 {
		t.Fatalf("migration tables=%d err=%v", migrationTables, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM users WHERE id=7`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("user count=%d err=%v", users, err)
	}
}

func TestFreshSchemaAndRejectExistingDatabases(t *testing.T) {
	for _, version := range []int{0, 1, 17, 18, 20, 21} {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			db, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if _, err = db.Exec(`CREATE TABLE existing (value TEXT); INSERT INTO existing VALUES('keep'); PRAGMA user_version=` + strconv.Itoa(version)); err != nil {
				t.Fatal(err)
			}
			if err = migrate(db); err == nil {
				t.Fatal("existing database accepted")
			}
			var value string
			var gotVersion int
			if err = db.QueryRow(`SELECT value FROM existing`).Scan(&value); err != nil || value != "keep" {
				t.Fatalf("existing data changed: %q %v", value, err)
			}
			if err = db.QueryRow(`PRAGMA user_version`).Scan(&gotVersion); err != nil || gotVersion != version {
				t.Fatalf("version changed: %d %v", gotVersion, err)
			}
		})
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO devices(name,public_id) VALUES('screen','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatal(err)
	}
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	var count, version, legacy, gooseVersion int
	if err = db.QueryRow(`SELECT count(*) FROM devices`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("device count %d: %v", count, err)
	}
	if err = db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 0 {
		t.Fatalf("user_version %d: %v", version, err)
	}
	if err = db.QueryRow(`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1`).Scan(&gooseVersion); err != nil || gooseVersion != 2 {
		t.Fatalf("gooseVersion %d: %v", gooseVersion, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM pragma_table_info('devices') WHERE name IN ('room_id','token_hash','last_seen')`).Scan(&legacy); err != nil || legacy != 0 {
		t.Fatalf("legacy columns %d: %v", legacy, err)
	}
}

type schemaSnapshot struct {
	tables  map[string][]columnSnapshot
	fks     map[string][]fkSnapshot
	indexes map[string]indexSnapshot
}

type columnSnapshot struct {
	name     string
	colType  string
	notNull  int
	dflt     string
	hasDflt  bool
	pk       int
}

type fkSnapshot struct {
	table    string
	from     string
	to       string
	onUpdate string
	onDelete string
}

type indexSnapshot struct {
	table   string
	unique  int
	partial int
	columns []string
}

func captureSchemaSnapshot(t *testing.T, db *sql.DB) schemaSnapshot {
	t.Helper()
	snap := schemaSnapshot{
		tables:  make(map[string][]columnSnapshot),
		fks:     make(map[string][]fkSnapshot),
		indexes: make(map[string]indexSnapshot),
	}
	rows, err := db.Query(`SELECT name FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name<>'goose_db_version' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()

	for _, table := range tables {
		colRows, err := db.Query(`SELECT name, type, "notnull", dflt_value, pk FROM pragma_table_info(?) ORDER BY cid`, table)
		if err != nil {
			t.Fatal(err)
		}
		for colRows.Next() {
			var c columnSnapshot
			var dflt sql.NullString
			if err := colRows.Scan(&c.name, &c.colType, &c.notNull, &dflt, &c.pk); err != nil {
				t.Fatal(err)
			}
			c.hasDflt = dflt.Valid
			c.dflt = dflt.String
			snap.tables[table] = append(snap.tables[table], c)
		}
		if err := colRows.Err(); err != nil {
			t.Fatal(err)
		}
		colRows.Close()
		sort.Slice(snap.tables[table], func(i, j int) bool {
			return snap.tables[table][i].name < snap.tables[table][j].name
		})

		fkRows, err := db.Query(`SELECT "table", "from", "to", on_update, on_delete FROM pragma_foreign_key_list(?)`, table)
		if err != nil {
			t.Fatal(err)
		}
		var fks []fkSnapshot
		for fkRows.Next() {
			var fk fkSnapshot
			if err := fkRows.Scan(&fk.table, &fk.from, &fk.to, &fk.onUpdate, &fk.onDelete); err != nil {
				t.Fatal(err)
			}
			fks = append(fks, fk)
		}
		if err := fkRows.Err(); err != nil {
			t.Fatal(err)
		}
		fkRows.Close()
		sort.Slice(fks, func(i, j int) bool {
			return fmt.Sprintf("%+v", fks[i]) < fmt.Sprintf("%+v", fks[j])
		})
		if len(fks) > 0 {
			snap.fks[table] = fks
		}

		idxRows, err := db.Query(`SELECT name, "unique", partial FROM pragma_index_list(?) WHERE origin='c' ORDER BY name`, table)
		if err != nil {
			t.Fatal(err)
		}
		var idxNames []indexSnapshot
		var names []string
		for idxRows.Next() {
			var idx indexSnapshot
			var name string
			if err := idxRows.Scan(&name, &idx.unique, &idx.partial); err != nil {
				t.Fatal(err)
			}
			idx.table = table
			names = append(names, name)
			idxNames = append(idxNames, idx)
		}
		if err := idxRows.Err(); err != nil {
			t.Fatal(err)
		}
		idxRows.Close()
		for i, name := range names {
			infoRows, err := db.Query(`SELECT name FROM pragma_index_info(?) ORDER BY seqno`, name)
			if err != nil {
				t.Fatal(err)
			}
			for infoRows.Next() {
				var col string
				if err := infoRows.Scan(&col); err != nil {
					t.Fatal(err)
				}
				idxNames[i].columns = append(idxNames[i].columns, col)
			}
			if err := infoRows.Err(); err != nil {
				t.Fatal(err)
			}
			infoRows.Close()
			snap.indexes[name] = idxNames[i]
		}
	}
	return snap
}

func seedLegacyVersionFile(t *testing.T, path string, targetVersion int) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema19Fixture); err != nil {
		t.Fatal(err)
	}
	if targetVersion >= 20 {
		if _, err := db.Exec(`PRAGMA legacy_alter_table=ON;
ALTER TABLE users RENAME TO users_old;
CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE, salt BLOB NOT NULL, password_hash BLOB NOT NULL, active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')));
INSERT INTO users SELECT id,username,salt,password_hash,active,language FROM users_old;
DROP TABLE users_old;
ALTER TABLE devices RENAME TO devices_old;
CREATE TABLE devices (id INTEGER PRIMARY KEY, name TEXT NOT NULL, revoked INTEGER NOT NULL DEFAULT 0 CHECK(revoked IN (0,1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')), display_config TEXT NOT NULL DEFAULT '', public_id TEXT NOT NULL DEFAULT '');
INSERT INTO devices SELECT id,name,revoked,language,display_config,public_id FROM devices_old;
DROP TABLE devices_old;
PRAGMA legacy_alter_table=OFF;
CREATE UNIQUE INDEX devices_public_id ON devices(public_id) WHERE public_id<>'';`); err != nil {
			t.Fatal(err)
		}
	}
	if targetVersion >= 21 {
		if _, err := db.Exec(`ALTER TABLE series_occurrences ADD COLUMN skipped INTEGER NOT NULL DEFAULT 0 CHECK(skipped IN (0,1));
CREATE TABLE series_creation_keys (actor_id INTEGER NOT NULL REFERENCES users(id), idempotency_key TEXT NOT NULL, payload_hash BLOB NOT NULL, series_id INTEGER NOT NULL REFERENCES booking_series(id), created_at INTEGER NOT NULL, PRIMARY KEY(actor_id, idempotency_key));`); err != nil {
			t.Fatal(err)
		}
	}
	if targetVersion >= 22 {
		if _, err := db.Exec(`ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 1 CHECK(is_admin IN (0,1));
ALTER TABLE users ADD COLUMN ldap_subject TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX users_ldap_subject ON users(ldap_subject) WHERE ldap_subject<>'';`); err != nil {
			t.Fatal(err)
		}
	}
	if targetVersion >= 23 {
		if _, err := db.Exec(`CREATE TABLE ldap_config (id INTEGER PRIMARY KEY CHECK(id=1), url TEXT NOT NULL, bind_dn TEXT NOT NULL, bind_password TEXT NOT NULL, base_dn TEXT NOT NULL);`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO users(id,username,salt,password_hash) VALUES(7,'admin',X'01',X'02');
INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(X'03',7,'csrf',1234);
INSERT INTO rooms(id,name) VALUES(8,'Room');
INSERT INTO bookings(id,room_id,title,organizer,private,starts,ends) VALUES(5,8,'Meeting','admin',0,1000,2000);
INSERT INTO booking_series(id,room_id,title,organizer,private,rule,actor_id) VALUES(9,8,'Series','Organizer',0,'rule',7);
INSERT INTO series_occurrences(series_id,original_starts,starts,ends) VALUES(9,100,100,200);
INSERT INTO devices(id,name,language,display_config,public_id) VALUES(10,'Display','en','{}','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');`); err != nil {
		t.Fatal(err)
	}
	if targetVersion >= 21 {
		if _, err := db.Exec(`INSERT INTO series_creation_keys(actor_id,idempotency_key,payload_hash,series_id,created_at) VALUES(7,'idem-1',X'bb',9,500)`); err != nil {
			t.Fatal(err)
		}
	}
	if targetVersion >= 23 {
		if _, err := db.Exec(`INSERT INTO ldap_config(id,url,bind_dn,bind_password,base_dn) VALUES(1,'ldaps://ldap.example.internal','cn=bind','secret','dc=example,dc=internal')`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`PRAGMA user_version=` + strconv.Itoa(targetVersion)); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyVersions19To23MigrateToEquivalentSchemaOnFiles(t *testing.T) {
	dir := t.TempDir()
	freshPath := filepath.Join(dir, "fresh.db")
	freshDB, err := sql.Open("sqlite", freshPath)
	if err != nil {
		t.Fatal(err)
	}
	defer freshDB.Close()
	freshDB.SetMaxOpenConns(1)
	if err := migrate(freshDB); err != nil {
		t.Fatal(err)
	}
	freshSnap := captureSchemaSnapshot(t, freshDB)

	for _, legacyVersion := range []int{19, 20, 21, 22, 23} {
		t.Run("v"+strconv.Itoa(legacyVersion), func(t *testing.T) {
			dbPath := filepath.Join(dir, fmt.Sprintf("legacy-%d.db", legacyVersion))
			seedLegacyVersionFile(t, dbPath, legacyVersion)

			db, err := sql.Open("sqlite", dbPath)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
				t.Fatal(err)
			}
			if err := migrate(db); err != nil {
				t.Fatalf("first migrate failed: %v", err)
			}
			if err := migrate(db); err != nil {
				t.Fatalf("idempotent migrate failed: %v", err)
			}
			var fkEnabled, userVer, gooseVer int
			if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fkEnabled); err != nil || fkEnabled != 1 {
				t.Fatalf("foreign_keys=%d err=%v", fkEnabled, err)
			}
			if err := db.QueryRow("PRAGMA user_version").Scan(&userVer); err != nil || userVer != 0 {
				t.Fatalf("user_version=%d err=%v", userVer, err)
			}
			if err := db.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVer); err != nil || gooseVer != 2 {
				t.Fatalf("gooseVer=%d err=%v", gooseVer, err)
			}
			var integrity string
			if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
				t.Fatalf("integrity_check=%q err=%v", integrity, err)
			}
			var username, bookingTitle string
			if err := db.QueryRow("SELECT username FROM users WHERE id=7").Scan(&username); err != nil || username != "admin" {
				t.Fatalf("username=%q err=%v", username, err)
			}
			if err := db.QueryRow("SELECT title FROM bookings WHERE id=5").Scan(&bookingTitle); err != nil || bookingTitle != "Meeting" {
				t.Fatalf("bookingTitle=%q err=%v", bookingTitle, err)
			}
			if legacyVersion >= 23 {
				var ldapURL string
				if err := db.QueryRow("SELECT url FROM ldap_config WHERE id=1").Scan(&ldapURL); err != nil || ldapURL != "ldaps://ldap.example.internal" {
					t.Fatalf("ldapURL=%q err=%v", ldapURL, err)
				}
			}
			snap := captureSchemaSnapshot(t, db)
			if !reflect.DeepEqual(freshSnap.tables, snap.tables) {
				t.Fatalf("tables mismatch:\nfresh=%+v\nlegacy=%+v", freshSnap.tables, snap.tables)
			}
			if !reflect.DeepEqual(freshSnap.fks, snap.fks) {
				t.Fatalf("fks mismatch:\nfresh=%+v\nlegacy=%+v", freshSnap.fks, snap.fks)
			}
			if !reflect.DeepEqual(freshSnap.indexes, snap.indexes) {
				t.Fatalf("indexes mismatch:\nfresh=%+v\nlegacy=%+v", freshSnap.indexes, snap.indexes)
			}
		})
	}
}

type failingFKRestoreDriver struct {
	base       driver.Driver
	failOnce   atomic.Bool
}

type failingFKRestoreConn struct {
	driver.Conn
	driver.ConnBeginTx
	driver.ExecerContext
	driver.QueryerContext
	failOnce *atomic.Bool
}

func (d *failingFKRestoreDriver) Open(name string) (driver.Conn, error) {
	c, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}
	return &failingFKRestoreConn{
		Conn:           c,
		ConnBeginTx:    c.(driver.ConnBeginTx),
		ExecerContext:  c.(driver.ExecerContext),
		QueryerContext: c.(driver.QueryerContext),
		failOnce:       &d.failOnce,
	}, nil
}

func (c *failingFKRestoreConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if query == "PRAGMA foreign_keys=ON" && c.failOnce.CompareAndSwap(true, false) {
		return nil, errors.New("simulated foreign_keys restore failure")
	}
	return c.ExecerContext.ExecContext(ctx, query, args)
}

var fkRestoreDriverInstance = func() *failingFKRestoreDriver {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		panic(err)
	}
	d := &failingFKRestoreDriver{base: db.Driver()}
	_ = db.Close()
	sql.Register("sqlite_fk_restore_fail_test", d)
	return d
}()

func TestMigrationEdgeCasesAndFailureModes(t *testing.T) {
	t.Run("mid-chain v19 failure rolls back completely", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "midchain.db")
		seedLegacyVersionFile(t, path, 19)
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`DROP TABLE series_occurrences`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(db); err == nil {
			t.Fatal("expected mid-chain failure")
		}
		var userVer, gooseTables, userCount int
		if err := db.QueryRow("PRAGMA user_version").Scan(&userVer); err != nil || userVer != 19 {
			t.Fatalf("user_version=%d err=%v", userVer, err)
		}
		if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='goose_db_version'").Scan(&gooseTables); err != nil || gooseTables != 0 {
			t.Fatalf("gooseTables=%d err=%v", gooseTables, err)
		}
		if err := db.QueryRow("SELECT count(*) FROM users WHERE id=7").Scan(&userCount); err != nil || userCount != 1 {
			t.Fatalf("userCount=%d err=%v", userCount, err)
		}
	})

	t.Run("conflicting goose_db_version and nonzero user_version rejected", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "conflict.db")
		seedLegacyVersionFile(t, path, 23)
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')));
INSERT INTO goose_db_version(version_id,is_applied) VALUES(0,1),(1,1);`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(db); err == nil {
			t.Fatal("expected conflicting version state to be rejected")
		}
	})

	t.Run("interrupted fresh goose table at version 0 recovers cleanly", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "interrupted-fresh.db")
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')));
INSERT INTO goose_db_version(version_id,is_applied) VALUES(0,1);`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(db); err != nil {
			t.Fatalf("expected recovery from fresh v0 goose table, got: %v", err)
		}
		var gooseVer int
		if err := db.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVer); err != nil || gooseVer != 2 {
			t.Fatalf("gooseVer=%d err=%v", gooseVer, err)
		}
	})

	t.Run("corrupt partial goose table with existing user tables rejected", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "corrupt-partial.db")
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')));
INSERT INTO goose_db_version(version_id,is_applied) VALUES(0,1);
CREATE TABLE users (id INTEGER PRIMARY KEY);`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(db); err == nil {
			t.Fatal("expected partial goose state with user tables to be rejected")
		}
	})

	t.Run("empty or unapplied goose_db_version rejected", func(t *testing.T) {
		for _, setup := range []string{
			`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')));`,
			`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now'))); INSERT INTO goose_db_version(version_id,is_applied) VALUES(0,1),(1,0);`,
		} {
			db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "bad-goose.db"))
			if err != nil {
				t.Fatal(err)
			}
			db.SetMaxOpenConns(1)
			if _, err := db.Exec(setup); err != nil {
				db.Close()
				t.Fatal(err)
			}
			if err := migrate(db); err == nil {
				db.Close()
				t.Fatal("expected invalid goose_db_version state to be rejected")
			}
			db.Close()
		}
	})

	t.Run("future goose version rejected", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "future.db")
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if err := migrate(db); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO goose_db_version(version_id,is_applied) VALUES(3,1)`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(db); err == nil {
			t.Fatal("expected future goose version to be rejected")
		}
	})

	t.Run("failing future goose migration rolls back cleanly", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "goose-fail.db")
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if err := migrate(db); err != nil {
			t.Fatal(err)
		}
		sql1, err := embeddedMigrations.ReadFile("migrations/00001_initial_schema.sql")
		if err != nil {
			t.Fatal(err)
		}
		sql2, err := embeddedMigrations.ReadFile("migrations/00002_token_lifetime.sql")
		if err != nil {
			t.Fatal(err)
		}
		fsys := fstest.MapFS{
			"00001_initial_schema.sql": {Data: sql1},
			"00002_token_lifetime.sql": {Data: sql2},
			"00003_bad.sql": {Data: []byte(`-- +goose Up
CREATE TABLE temp_added (id INTEGER PRIMARY KEY);
INVALID SQL STATEMENT HERE;
`)},
		}
		if err := migrateContextWithFS(context.Background(), db, fsys); err == nil {
			t.Fatal("expected failing goose migration error")
		}
		var gooseVer, addedTables int
		if err := db.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVer); err != nil || gooseVer != 2 {
			t.Fatalf("gooseVer=%d err=%v", gooseVer, err)
		}
		if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='temp_added'").Scan(&addedTables); err != nil || addedTables != 0 {
			t.Fatalf("temp_added leaked=%d err=%v", addedTables, err)
		}
	})

	t.Run("foreign_keys restore error surfaces and discards bad conn safely", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "fk-restore.db")
		seedLegacyVersionFile(t, path, 19)
		fkRestoreDriverInstance.failOnce.Store(false)
		db, err := sql.Open("sqlite_fk_restore_fail_test", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
			t.Fatal(err)
		}
		fkRestoreDriverInstance.failOnce.Store(true)
		err = migrate(db)
		if err == nil || !strings.Contains(err.Error(), "restore foreign keys") {
			t.Fatalf("expected restore foreign keys error, got: %v", err)
		}
		if err := migrate(db); err != nil {
			t.Fatalf("expected subsequent migrate to recover on fresh conn, got: %v", err)
		}
		var fkEnabled int
		if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fkEnabled); err != nil {
			t.Fatal(err)
		}
		var gooseVer int
		if err := db.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVer); err != nil || gooseVer != 2 {
			t.Fatalf("gooseVer=%d err=%v", gooseVer, err)
		}
	})
}

func TestLegacyMigrationBackupAndRestoreDrill(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "legacy-v19.db")
	snapshot := filepath.Join(dir, "snapshot.db")
	restored := filepath.Join(dir, "restored.db")
	seedLegacyVersionFile(t, source, 19)

	if err := backupSQLite(source, snapshot); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	postSnap := filepath.Join(dir, "post-migration.db")
	if err := backupSQLite(source, postSnap); err != nil {
		t.Fatal(err)
	}
	if err := backupSQLite(postSnap, restored); err != nil {
		t.Fatal(err)
	}
	rDB, err := sql.Open("sqlite", restored)
	if err != nil {
		t.Fatal(err)
	}
	defer rDB.Close()
	rDB.SetMaxOpenConns(1)
	var integrity string
	if err := rDB.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("integrity_check=%q err=%v", integrity, err)
	}
	var gooseVer, userVer int
	if err := rDB.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVer); err != nil || gooseVer != 2 {
		t.Fatalf("gooseVer=%d err=%v", gooseVer, err)
	}
	if err := rDB.QueryRow("PRAGMA user_version").Scan(&userVer); err != nil || userVer != 0 {
		t.Fatalf("user_version=%d err=%v", userVer, err)
	}
	var username string
	if err := rDB.QueryRow("SELECT username FROM users WHERE id=7").Scan(&username); err != nil || username != "admin" {
		t.Fatalf("username=%q err=%v", username, err)
	}

	preDB, err := sql.Open("sqlite", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	defer preDB.Close()
	preDB.SetMaxOpenConns(1)
	var preVer int
	if err := preDB.QueryRow("PRAGMA user_version").Scan(&preVer); err != nil || preVer != 19 {
		t.Fatalf("pre-migration backup user_version=%d err=%v", preVer, err)
	}
}
