package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDeviceIDsAreNotReused(t *testing.T) {
	for _, upgrade := range []bool{false, true} {
		t.Run(strconv.FormatBool(upgrade), func(t *testing.T) {
			db, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			if upgrade {
				fsys := fstest.MapFS{}
				entries, err := embeddedMigrations.ReadDir("migrations")
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range entries {
					if entry.Name() >= "00008" {
						continue
					}
					raw, err := embeddedMigrations.ReadFile("migrations/" + entry.Name())
					if err != nil {
						t.Fatal(err)
					}
					fsys[entry.Name()] = &fstest.MapFile{Data: raw}
				}
				if err := migrateContextWithFS(context.Background(), &WriteDB{db}, fsys); err != nil {
					t.Fatal(err)
				}
			} else if err := migrate(&WriteDB{db}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO devices(id,name,revoked,language,display_config,public_id) VALUES(42,'keep',1,'en','{"blocks":[]}','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := migrate(&WriteDB{db}); err != nil {
					t.Fatal(err)
				}
			}
			var name, language, config, publicID string
			var revoked bool
			if err := db.QueryRow("SELECT name,revoked,language,display_config,public_id FROM devices WHERE id=42").Scan(&name, &revoked, &language, &config, &publicID); err != nil || name != "keep" || !revoked || language != "en" || config != `{"blocks":[]}` || publicID != strings.Repeat("a", 32) {
				t.Fatalf("migration changed device: %q %v %q %q %q: %v", name, revoked, language, config, publicID, err)
			}
			for _, query := range []string{
				`INSERT INTO devices(name,public_id) VALUES('duplicate','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`,
				`UPDATE devices SET revoked=2 WHERE id=42`,
				`UPDATE devices SET language='invalid' WHERE id=42`,
			} {
				if _, err := db.Exec(query); err == nil {
					t.Fatalf("constraint lost: %s", query)
				}
			}
			for range 2 {
				if _, err := db.Exec("DELETE FROM devices"); err != nil {
					t.Fatal(err)
				}
				var id int64
				if err := db.QueryRow("INSERT INTO devices(name) VALUES('new') RETURNING id").Scan(&id); err != nil || id <= 42 {
					t.Fatalf("reused device ID: %d: %v", id, err)
				}
			}
		})
	}
}

func TestDeviceIDMigrationRollsBack(t *testing.T) {
	for _, stage := range []string{"DROP TABLE devices;", "ALTER TABLE devices_next RENAME TO devices;"} {
		t.Run(stage, func(t *testing.T) {
			db, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			fsys := fstest.MapFS{}
			entries, err := embeddedMigrations.ReadDir("migrations")
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if entry.Name() >= "00008" {
					continue
				}
				raw, err := embeddedMigrations.ReadFile("migrations/" + entry.Name())
				if err != nil {
					t.Fatal(err)
				}
				fsys[entry.Name()] = &fstest.MapFile{Data: raw}
			}
			if err := migrateContextWithFS(context.Background(), &WriteDB{db}, fsys); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO devices(id,name,revoked,language,display_config,public_id) VALUES(42,'keep',1,'en','{"blocks":[]}','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
				t.Fatal(err)
			}
			raw, err := embeddedMigrations.ReadFile("migrations/00008_device_id_autoincrement.sql")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(raw), stage) != 1 {
				t.Fatal("migration failure injection point changed")
			}
			fsys["00008_device_id_autoincrement.sql"] = &fstest.MapFile{Data: []byte(strings.Replace(string(raw), stage, stage+"\nINVALID SQL STATEMENT;", 1))}
			if err := migrateContextWithFS(context.Background(), &WriteDB{db}, fsys); err == nil {
				t.Fatal("expected migration failure")
			}
			var count, version int
			if err := db.QueryRow(`SELECT count(*) FROM devices WHERE id=42 AND name='keep' AND revoked=1 AND language='en' AND display_config='{"blocks":[]}' AND public_id='aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'`).Scan(&count); err != nil || count != 1 {
				t.Fatalf("device lost after rollback: %d: %v", count, err)
			}
			if err := db.QueryRow("SELECT MAX(version_id) FROM goose_db_version WHERE is_applied=1").Scan(&version); err != nil || version != 7 {
				t.Fatalf("failed version persisted: %d: %v", version, err)
			}
			if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='devices_next'").Scan(&count); err != nil || count != 0 {
				t.Fatalf("temporary table leaked: %d: %v", count, err)
			}
			if _, err := db.Exec(`INSERT INTO devices(name,public_id) VALUES('duplicate','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err == nil {
				t.Fatal("unique index lost after rollback")
			}
			if err := migrate(&WriteDB{db}); err != nil {
				t.Fatalf("cannot recover with original migration: %v", err)
			}
		})
	}
}

func TestTokenLifetimeMigrationPreservesConfig(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	sql1, err := embeddedMigrations.ReadFile("migrations/00001_initial_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql2, err := embeddedMigrations.ReadFile("migrations/00002_token_lifetime.sql")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"00001_initial_schema.sql": {Data: sql1}, "00002_token_lifetime.sql": {Data: sql2}}
	if err := migrateContextWithFS(context.Background(), &WriteDB{db}, fsys); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE token_lifetime_config SET access_minutes=42, refresh_hours=24 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	var access, refresh int
	if err := db.QueryRow("SELECT access_minutes,refresh_hours FROM token_lifetime_config WHERE id=1").Scan(&access, &refresh); err != nil || access != 42 || refresh != 24 {
		t.Fatalf("config = %d, %d: %v", access, refresh, err)
	}
	if _, err := db.Exec("UPDATE token_lifetime_config SET access_minutes=10080,refresh_hours=169 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"UPDATE token_lifetime_config SET access_minutes=10081 WHERE id=1", "UPDATE token_lifetime_config SET refresh_hours=168 WHERE id=1"} {
		if _, err := db.Exec(query); err == nil {
			t.Fatalf("accepted invalid update: %s", query)
		}
	}
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
}

func TestFreshSchemaAndRejectExistingDatabases(t *testing.T) {
	for _, version := range []int{0, 1, 17, 18, 19, 20, 21, 22, 23} {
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
			if err = migrate(&WriteDB{db}); err == nil {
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
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO devices(name,public_id) VALUES('screen','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatal(err)
	}
	if err = migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	var count, version, legacy, gooseVersion int
	if err = db.QueryRow(`SELECT count(*) FROM devices`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("device count %d: %v", count, err)
	}
	if err = db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 0 {
		t.Fatalf("user_version %d: %v", version, err)
	}
	if err = db.QueryRow(`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1`).Scan(&gooseVersion); err != nil || gooseVersion != 9 {
		t.Fatalf("gooseVersion %d: %v", gooseVersion, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM pragma_table_info('devices') WHERE name IN ('room_id','token_hash','last_seen')`).Scan(&legacy); err != nil || legacy != 0 {
		t.Fatalf("legacy columns %d: %v", legacy, err)
	}
}

func TestCurrentSchemaRejectsForeignKeyViolations(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "invalid.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sessions(token_hash,user_id,csrf,expires) VALUES(X'03',999,'csrf',1234)`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(&WriteDB{db}); err == nil {
		t.Fatal("migration accepted a foreign key violation")
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM sessions WHERE user_id=999`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("session count=%d err=%v", count, err)
	}
}

func TestMigrationEdgeCasesAndFailureModes(t *testing.T) {
	t.Run("conflicting goose_db_version and nonzero user_version rejected", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "conflict.db")
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')));
INSERT INTO goose_db_version(version_id,is_applied) VALUES(0,1),(1,1); PRAGMA user_version=23;`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(&WriteDB{db}); err == nil {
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
		if err := migrate(&WriteDB{db}); err != nil {
			t.Fatalf("expected recovery from fresh v0 goose table, got: %v", err)
		}
		var gooseVer int
		if err := db.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVer); err != nil || gooseVer != 9 {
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
		if err := migrate(&WriteDB{db}); err == nil {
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
			if err := migrate(&WriteDB{db}); err == nil {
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
		if err := migrate(&WriteDB{db}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO goose_db_version(version_id,is_applied) VALUES(99,1)`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(&WriteDB{db}); err == nil {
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
		if err := migrate(&WriteDB{db}); err != nil {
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
		sql3, err := embeddedMigrations.ReadFile("migrations/00003_token_lifetime_seven_days.sql")
		if err != nil {
			t.Fatal(err)
		}
		sql4, err := embeddedMigrations.ReadFile("migrations/00004_rbac.sql")
		if err != nil {
			t.Fatal(err)
		}
		sql5, err := embeddedMigrations.ReadFile("migrations/00005_rbac_audit.sql")
		if err != nil {
			t.Fatal(err)
		}
		sql6, err := embeddedMigrations.ReadFile("migrations/00006_display_name.sql")
		if err != nil {
			t.Fatal(err)
		}
		sql7, err := embeddedMigrations.ReadFile("migrations/00007_audit_detail.sql")
		if err != nil {
			t.Fatal(err)
		}
		sql8, err := embeddedMigrations.ReadFile("migrations/00008_device_id_autoincrement.sql")
		if err != nil {
			t.Fatal(err)
		}
		sql9, err := embeddedMigrations.ReadFile("migrations/00009_display_config_backup.sql")
		if err != nil {
			t.Fatal(err)
		}
		fsys := fstest.MapFS{
			"00001_initial_schema.sql":            {Data: sql1},
			"00002_token_lifetime.sql":            {Data: sql2},
			"00003_token_lifetime_seven_days.sql": {Data: sql3},
			"00004_rbac.sql":                      {Data: sql4},
			"00005_rbac_audit.sql":                {Data: sql5},
			"00006_display_name.sql":              {Data: sql6},
			"00007_audit_detail.sql":              {Data: sql7},
			"00008_device_id_autoincrement.sql":   {Data: sql8},
			"00009_display_config_backup.sql":     {Data: sql9},
			"00010_bad.sql": {Data: []byte(`-- +goose Up
CREATE TABLE temp_added (id INTEGER PRIMARY KEY);
INVALID SQL STATEMENT HERE;
`)},
		}
		if err := migrateContextWithFS(context.Background(), &WriteDB{db}, fsys); err == nil {
			t.Fatal("expected failing goose migration error")
		}
		var gooseVer, addedTables int
		if err := db.QueryRow("SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied=1").Scan(&gooseVer); err != nil || gooseVer != 9 {
			t.Fatalf("gooseVer=%d err=%v", gooseVer, err)
		}
		if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='temp_added'").Scan(&addedTables); err != nil || addedTables != 0 {
			t.Fatalf("temp_added leaked=%d err=%v", addedTables, err)
		}
	})
}
