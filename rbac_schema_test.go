package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestRBACForeignKeyConstraints(t *testing.T) {
	db, err := sql.Open("sqlite", sqliteDSN(filepath.Join(t.TempDir(), "rbac.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0)`); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO user_roles(user_id,role_id) VALUES(999,1)`,
		`UPDATE user_roles SET role_id=999 WHERE user_id=1`,
		`INSERT INTO role_permissions(role_id,permission) VALUES(999,'rooms.read')`,
		`DELETE FROM roles WHERE id=1`,
	} {
		if _, err := db.Exec(query); err == nil {
			t.Fatalf("constraint accepted: %s", query)
		}
	}
	var role, count int
	if err := db.QueryRow("SELECT role_id FROM user_roles WHERE user_id=1").Scan(&role); err != nil || role != 1 {
		t.Fatalf("role=%d err=%v", role, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&count); err != nil || count != 0 {
		t.Fatalf("foreign key violations=%d err=%v", count, err)
	}
}

func TestRBACMigrationPreservesUsersAndDefaultsToViewer(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	old := fstest.MapFS{}
	for _, name := range []string{"00001_initial_schema.sql", "00002_token_lifetime.sql", "00003_token_lifetime_seven_days.sql"} {
		data, err := embeddedMigrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: data}
	}
	if err := migrateContextWithFS(context.Background(), &WriteDB{db}, old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('admin',X'01',X'02',1),('reader',X'01',X'02',0)`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN roles r ON r.id=ur.role_id WHERE r.name='Viewer' AND ((u.username='admin' AND u.is_admin=1) OR (u.username='reader' AND u.is_admin=0))`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("preserved users: count=%d err=%v", count, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM role_permissions rp JOIN roles r ON r.id=rp.role_id WHERE r.name='Viewer' AND rp.permission IN ('rooms.read','bookings.read','alerts.read','devices.read')`).Scan(&count); err != nil || count != 4 {
		t.Fatalf("viewer permissions: count=%d err=%v", count, err)
	}
	if _, err := db.Exec(`INSERT INTO role_permissions(role_id,permission) SELECT id,'unknown' FROM roles WHERE name='Viewer'`); err == nil {
		t.Fatal("unknown permission accepted")
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('new',X'01',X'02',0)`); err != nil {
		t.Fatal(err)
	}
	var role string
	if err := db.QueryRow(`SELECT r.name FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN roles r ON r.id=ur.role_id WHERE u.username='new'`).Scan(&role); err != nil || role != "Viewer" {
		t.Fatalf("default role=%q err=%v", role, err)
	}
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
}
