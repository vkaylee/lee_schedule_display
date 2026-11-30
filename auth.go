package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"database/sql"
	"database/sql/driver"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-ldap/ldap/v3"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const passwordIterations = 600000
const sessionDuration = 12 * time.Hour

type ldapSettings struct {
	url, bindDN, bindPassword, baseDN string
	tlsConfig                         *tls.Config
}

var ldapConfig = struct {
	sync.RWMutex
	ldapSettings
}{}
var ldapWriteMu sync.Mutex
var refreshMu sync.Mutex

func currentLDAPSettings() ldapSettings {
	ldapConfig.RLock()
	defer ldapConfig.RUnlock()
	return ldapConfig.ldapSettings
}

func setLDAPSettings(settings ldapSettings) {
	ldapConfig.Lock()
	ldapConfig.ldapSettings = settings
	ldapConfig.Unlock()
}

func validateLDAPSettings(rawURL, bindDN, bindPassword, baseDN string) (ldapSettings, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		if bindDN != "" || bindPassword != "" || baseDN != "" {
			return ldapSettings{}, errors.New("LDAP settings incomplete")
		}
		return ldapSettings{}, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "ldaps" && u.Scheme != "ldap") || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return ldapSettings{}, errors.New("LDAP URL must use ldap or ldaps")
	}
	if bindDN == "" || bindPassword == "" || baseDN == "" || strings.TrimSpace(bindDN) != bindDN || strings.TrimSpace(baseDN) != baseDN {
		return ldapSettings{}, errors.New("LDAP settings incomplete")
	}
	return ldapSettings{url: rawURL, bindDN: bindDN, bindPassword: bindPassword, baseDN: baseDN, tlsConfig: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}}, nil
}

func loadLDAPSettings(db *sql.DB) error {
	var settings ldapSettings
	err := db.QueryRow("SELECT url, bind_dn, bind_password, base_dn FROM ldap_config WHERE id=1").Scan(&settings.url, &settings.bindDN, &settings.bindPassword, &settings.baseDN)
	if err == sql.ErrNoRows {
		setLDAPSettings(ldapSettings{})
		return nil
	}
	if err != nil {
		return err
	}
	validated, err := validateLDAPSettings(settings.url, settings.bindDN, settings.bindPassword, settings.baseDN)
	if err != nil {
		return err
	}
	setLDAPSettings(validated)
	return nil
}

type ldapStatus struct {
	mu          sync.Mutex
	lastSuccess map[string]time.Time
}

var adStatus = ldapStatus{lastSuccess: make(map[string]time.Time)}

func checkLDAPSubject(subject string) (bool, error) {
	settings := currentLDAPSettings()
	if settings.url == "" {
		return true, nil
	}
	u, _ := url.Parse(settings.url)
	conn, err := ldap.DialURL(settings.url, ldap.DialWithTLSConfig(settings.tlsConfig))
	if err != nil {
		return adStatus.onConnectionError(subject), err
	}
	defer conn.Close()
	conn.SetTimeout(5 * time.Second)
	if err := conn.Bind(settings.bindDN, settings.bindPassword); err != nil {
		return adStatus.onConnectionError(subject), err
	}
	guid, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(subject, u.Hostname()+"/"))
	if err != nil {
		return false, err
	}
	filter := ldap.EscapeFilter(string(guid))
	result, err := conn.Search(ldap.NewSearchRequest(settings.baseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 1, 5, false, "(&(objectClass=person)(objectGUID="+filter+"))", []string{"objectGUID", "userAccountControl"}, nil))
	if err != nil {
		return adStatus.onConnectionError(subject), err
	}
	valid := len(result.Entries) == 1
	if valid {
		control, parseErr := strconv.Atoi(result.Entries[0].GetAttributeValue("userAccountControl"))
		valid = parseErr == nil && control&2 == 0
	}
	adStatus.mu.Lock()
	defer adStatus.mu.Unlock()
	if valid {
		adStatus.lastSuccess[subject] = time.Now()
	} else {
		delete(adStatus.lastSuccess, subject)
	}
	return valid, nil
}

func (s *ldapStatus) onConnectionError(subject string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	last, ok := s.lastSuccess[subject]
	return ok && time.Since(last) < sessionDuration
}

func ldapAuthenticate(username, password string) (string, bool, error) {
	settings := currentLDAPSettings()
	if settings.url == "" {
		return "", false, nil
	}
	u, _ := url.Parse(settings.url)
	conn, err := ldap.DialURL(settings.url, ldap.DialWithTLSConfig(settings.tlsConfig))
	if err != nil {
		return "", false, err
	}
	defer conn.Close()
	conn.SetTimeout(5 * time.Second)
	if err := conn.Bind(settings.bindDN, settings.bindPassword); err != nil {
		return "", false, err
	}
	filter := ldap.EscapeFilter(username)
	search := ldap.NewSearchRequest(settings.baseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 5, false, "(&(objectClass=person)(sAMAccountName="+filter+"))", []string{"objectGUID", "sAMAccountName"}, nil)
	result, err := conn.Search(search)
	if err != nil {
		return "", false, err
	}
	if len(result.Entries) != 1 {
		return "", false, nil
	}
	entry := result.Entries[0]
	guid := entry.GetAttributeValue("objectGUID")
	if guid == "" {
		return "", false, errors.New("LDAP entry missing objectGUID")
	}
	if err := conn.Bind(entry.DN, password); err != nil {
		if ldapErr, ok := err.(*ldap.Error); ok && ldapErr.ResultCode == ldap.LDAPResultInvalidCredentials {
			return "", false, nil
		}
		return "", false, err
	}
	subject := u.Hostname() + "/" + base64.RawURLEncoding.EncodeToString([]byte(guid))
	adStatus.mu.Lock()
	adStatus.lastSuccess[subject] = time.Now()
	adStatus.mu.Unlock()
	return subject, true, nil
}

func sqliteDSN(path string) string {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "_pragma=foreign_keys(1)"
}

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

const gooseVersionTable = "goose_db_version"
const gooseBaselineVersion int64 = 1

func migrate(db *sql.DB) error {
	return migrateContext(context.Background(), db)
}

func migrateContext(ctx context.Context, db *sql.DB) error {
	return migrateContextWithFS(ctx, db, nil)
}

func migrateContextWithFS(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	if fsys == nil {
		sub, err := fs.Sub(embeddedMigrations, "migrations")
		if err != nil {
			return err
		}
		fsys = sub
	}
	state, err := inspectDatabaseState(ctx, db)
	if err != nil {
		return err
	}
	if state.hasGooseTable {
		if state.userVersion != 0 {
			return fmt.Errorf("conflicting database version state: goose table exists with user_version=%d", state.userVersion)
		}
		if state.gooseRowCount == 0 || state.gooseUnapplied > 0 {
			return errors.New("incomplete goose migration table state")
		}
		if state.gooseMaxApplied == 0 && state.objects > 1 {
			return errors.New("incomplete or conflicting database migration state")
		}
	} else {
		switch {
		case state.userVersion == 0:
			if state.objects != 0 {
				return errors.New("database is not empty: create a new empty database")
			}
			log.Printf("database migration: initializing fresh database with goose")
		case state.userVersion >= 19 && state.userVersion <= 23:
			if err := migrateLegacyToGoose(ctx, db); err != nil {
				return err
			}
		default:
			return errors.New("unsupported database version")
		}
	}

	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		db,
		fsys,
		goose.WithTableName(gooseVersionTable),
		goose.WithDisableGlobalRegistry(true),
		goose.WithLogger(goose.NopLogger()),
	)
	if err != nil {
		return err
	}
	current, target, err := provider.GetVersions(ctx)
	if err != nil {
		return err
	}
	if current > target {
		return fmt.Errorf("unsupported future database version %d (max supported %d)", current, target)
	}
	hasPending, err := provider.HasPending(ctx)
	if err != nil {
		return err
	}
	if hasPending {
		log.Printf("database migration: applying goose migrations version=%d -> %d", current, target)
		if _, err := provider.Up(ctx); err != nil {
			return err
		}
	}
	return verifyPostMigration(ctx, db, target)
}

type dbMigrationState struct {
	userVersion     int
	objects         int
	hasGooseTable   bool
	gooseRowCount   int
	gooseUnapplied  int
	gooseMaxApplied int64
}

func inspectDatabaseState(ctx context.Context, db *sql.DB) (dbMigrationState, error) {
	var state dbMigrationState
	conn, err := db.Conn(ctx)
	if err != nil {
		return state, err
	}
	defer conn.Close()

	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return state, err
	}
	defer tx.Rollback()

	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&state.userVersion); err != nil {
		return state, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'").Scan(&state.objects); err != nil {
		return state, err
	}
	var gooseTables int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?", gooseVersionTable).Scan(&gooseTables); err != nil {
		return state, err
	}
	state.hasGooseTable = gooseTables > 0
	if state.hasGooseTable {
		query := fmt.Sprintf("SELECT count(*), COALESCE(SUM(CASE WHEN is_applied=0 THEN 1 ELSE 0 END), 0), COALESCE(MAX(CASE WHEN is_applied=1 THEN version_id END), -1) FROM %s", gooseVersionTable)
		if err := tx.QueryRowContext(ctx, query).Scan(&state.gooseRowCount, &state.gooseUnapplied, &state.gooseMaxApplied); err != nil {
			return state, err
		}
	}
	return state, nil
}

func migrateLegacyToGoose(ctx context.Context, db *sql.DB) (resultErr error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var foreignKeys int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	if foreignKeys != 0 {
		defer func() {
			if _, err := conn.ExecContext(context.Background(), "PRAGMA foreign_keys=ON"); err != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("restore foreign keys: %w", err))
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version, gooseTables int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?", gooseVersionTable).Scan(&gooseTables); err != nil {
		return err
	}
	if gooseTables > 0 {
		return errors.New("conflicting database version state")
	}
	if version < 19 || version > 23 {
		return errors.New("unsupported database version")
	}
	startVersion := version
	if version == 19 {
		if _, err := tx.ExecContext(ctx, `CREATE TABLE users_migration (id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE, salt BLOB NOT NULL, password_hash BLOB NOT NULL, active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')));
INSERT INTO users_migration SELECT id,username,salt,password_hash,active,language FROM users;
DROP TABLE users;
ALTER TABLE users_migration RENAME TO users;`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE devices_migration (id INTEGER PRIMARY KEY, name TEXT NOT NULL, revoked INTEGER NOT NULL DEFAULT 0 CHECK(revoked IN (0,1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')), display_config TEXT NOT NULL DEFAULT '', public_id TEXT NOT NULL DEFAULT '');
INSERT INTO devices_migration SELECT id,name,revoked,language,display_config,public_id FROM devices;
DROP TABLE devices;
ALTER TABLE devices_migration RENAME TO devices;
CREATE UNIQUE INDEX devices_public_id ON devices(public_id) WHERE public_id<>'';`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version=20"); err != nil {
			return err
		}
		version = 20
	}
	if version == 20 {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE series_occurrences ADD COLUMN skipped INTEGER NOT NULL DEFAULT 0 CHECK(skipped IN (0,1));
CREATE TABLE series_creation_keys (actor_id INTEGER NOT NULL REFERENCES users(id), idempotency_key TEXT NOT NULL, payload_hash BLOB NOT NULL, series_id INTEGER NOT NULL REFERENCES booking_series(id), created_at INTEGER NOT NULL, PRIMARY KEY(actor_id, idempotency_key));
PRAGMA user_version=21`); err != nil {
			return err
		}
		version = 21
	}
	if version == 21 {
		var hasLDAPSchema int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='is_admin'").Scan(&hasLDAPSchema); err != nil {
			return err
		}
		if hasLDAPSchema == 0 {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 1 CHECK(is_admin IN (0,1));
ALTER TABLE users ADD COLUMN ldap_subject TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX users_ldap_subject ON users(ldap_subject) WHERE ldap_subject<>''`); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version=22"); err != nil {
			return err
		}
		version = 22
	}
	if version == 22 {
		if _, err := tx.ExecContext(ctx, `CREATE TABLE ldap_config (id INTEGER PRIMARY KEY CHECK(id=1), url TEXT NOT NULL, bind_dn TEXT NOT NULL, bind_password TEXT NOT NULL, base_dn TEXT NOT NULL);
PRAGMA user_version=23`); err != nil {
			return err
		}
		version = 23
	}
	if err := verifyCompatibleSchema(ctx, tx); err != nil {
		return err
	}
	if err := verifyForeignKeys(ctx, tx); err != nil {
		return err
	}
	store, err := database.NewStore(database.DialectSQLite3, gooseVersionTable)
	if err != nil {
		return err
	}
	if err := store.CreateVersionTable(ctx, tx); err != nil {
		return err
	}
	if err := store.Insert(ctx, tx, database.InsertRequest{Version: 0}); err != nil {
		return err
	}
	if err := store.Insert(ctx, tx, database.InsertRequest{Version: gooseBaselineVersion}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version=0"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	log.Printf("database migration: transitioned legacy user_version=%d -> goose version=%d", startVersion, gooseBaselineVersion)
	return nil
}

func verifyPostMigration(ctx context.Context, db *sql.DB, version int64) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := verifyCompatibleSchema(ctx, tx); err != nil {
		return err
	}
	if version >= 2 {
		var hasTokenTables bool
		if err := tx.QueryRowContext(ctx, `SELECT
(SELECT COUNT(*) FROM pragma_table_info('refresh_sessions') WHERE name IN ('session_hash','refresh_hash','access_hash','csrf','refresh_expires'))=5 AND
(SELECT COUNT(*) FROM pragma_table_info('token_lifetime_config') WHERE name IN ('id','access_minutes','refresh_hours'))=3 AND
(SELECT COUNT(*) FROM token_lifetime_config WHERE id=1)=1`).Scan(&hasTokenTables); err != nil {
			return err
		}
		if !hasTokenTables {
			return errors.New("unsupported or incomplete token lifetime schema")
		}
	}
	return verifyForeignKeys(ctx, tx)
}

func verifyCompatibleSchema(ctx context.Context, tx *sql.Tx) error {
	var compatible bool
	if err := tx.QueryRowContext(ctx, `SELECT
(SELECT COUNT(*) FROM pragma_table_info('users') WHERE name IN ('id','username','salt','password_hash','active','language','is_admin','ldap_subject'))=8 AND
(SELECT COUNT(*) FROM pragma_table_info('users'))=8 AND
(SELECT COUNT(*) FROM pragma_index_list('users') WHERE name='users_ldap_subject' AND "unique"=1 AND partial=1)=1 AND
(SELECT COUNT(*) FROM pragma_table_info('ldap_config') WHERE name IN ('id','url','bind_dn','bind_password','base_dn'))=5 AND
(SELECT COUNT(*) FROM pragma_table_info('devices') WHERE name IN ('id','name','revoked','language','display_config','public_id'))=6 AND
(SELECT COUNT(*) FROM pragma_table_info('devices'))=6 AND
(SELECT COUNT(*) FROM pragma_table_info('booking_series') WHERE name IN ('id','room_id','title','organizer','private','rule','actor_id','checked_through','version','canceled'))=10 AND
(SELECT COUNT(*) FROM pragma_table_info('booking_series') WHERE name='id' AND pk=1)=1 AND
(SELECT COUNT(*) FROM pragma_table_info('booking_series') WHERE (name='version' AND dflt_value='1' AND "notnull"=1) OR (name='canceled' AND dflt_value='0' AND "notnull"=1))=2 AND
(SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name='booking_series' AND lower(replace(replace(sql,' ',''),char(10),'')) LIKE '%check(canceledin(0,1))%')=1 AND
(SELECT COUNT(*) FROM pragma_table_info('series_audit') WHERE name IN ('id','actor_id','series_id','action','created_at'))=5 AND
(SELECT COUNT(*) FROM pragma_table_info('series_creation_keys') WHERE name IN ('actor_id','idempotency_key','payload_hash','series_id','created_at'))=5 AND
(SELECT COUNT(*) FROM pragma_index_list('devices') WHERE name='devices_public_id' AND "unique"=1 AND partial=1)=1 AND
(SELECT COUNT(*) FROM pragma_index_info('devices_public_id') WHERE seqno=0 AND name='public_id')=1 AND
(SELECT COUNT(*) FROM pragma_index_info('devices_public_id'))=1 AND
(SELECT COUNT(*) FROM sqlite_schema WHERE type='index' AND name='devices_public_id' AND lower(replace(replace(sql,' ',''),char(10),'')) LIKE '%wherepublic_id<>''''')=1 AND
(SELECT COUNT(*) FROM pragma_table_info('series_occurrences') WHERE name IN ('series_id','original_starts','starts','ends','version','canceled','skipped','room_id','title','organizer','private'))=11 AND
(SELECT COUNT(*) FROM pragma_table_info('series_occurrences') WHERE (name='series_id' AND pk=1) OR (name='original_starts' AND pk=2))=2 AND
(SELECT COUNT(*) FROM pragma_table_info('series_occurrences') WHERE name IN ('series_id','original_starts','starts','ends','version','canceled','skipped') AND "notnull"=1)=7 AND
(SELECT COUNT(*) FROM pragma_table_info('series_occurrences') WHERE (name='version' AND dflt_value='1') OR (name='canceled' AND dflt_value='0') OR (name='skipped' AND dflt_value='0'))=3 AND
(SELECT COUNT(*) FROM pragma_foreign_key_list('series_occurrences') WHERE "from"='series_id' AND "table"='booking_series' AND "to"='id')=1 AND
(SELECT COUNT(*) FROM pragma_foreign_key_list('series_occurrences') WHERE "from"='room_id' AND "table"='rooms' AND "to"='id')=1 AND
(SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name='series_occurrences' AND lower(replace(replace(sql,' ',''),char(10),'')) LIKE '%check(ends>starts)%' AND lower(replace(replace(sql,' ',''),char(10),'')) LIKE '%check(canceledin(0,1))%' AND lower(replace(replace(sql,' ',''),char(10),'')) LIKE '%check(skippedin(0,1))%' AND lower(replace(replace(sql,' ',''),char(10),'')) LIKE '%check(privatein(0,1))%')=1 AND
(SELECT COUNT(*) FROM pragma_table_info('occurrence_audit') WHERE name IN ('id','actor_id','series_id','original_starts','action','created_at'))=6`).Scan(&compatible); err != nil {
		return err
	}
	if !compatible {
		return errors.New("unsupported or incomplete database schema")
	}
	return nil
}

func verifyForeignKeys(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	if rows.Next() {
		rows.Close()
		return errors.New("database migration left foreign key violations")
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	return rows.Close()
}

func bootstrap(db *sql.DB, username, password string) error {
	if username == "" || len(username) > 128 || strings.TrimSpace(username) != username || len(password) < 12 || len(password) > 1024 {
		return errors.New("invalid username or password; password must have 12–1024 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	hash, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return err
	}
	result, err := db.Exec("INSERT INTO users (username, salt, password_hash) SELECT ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM users)", username, salt, hash)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("bootstrap already completed")
	}
	return nil
}

// resetDevAccount is only called with explicitly configured development credentials.
func resetDevAccount(db *sql.DB, dev bool, username, password string) error {
	if !dev {
		return nil
	}
	if username == "" || len(username) > 128 || strings.TrimSpace(username) != username || len(password) < 12 || len(password) > 1024 {
		return errors.New("invalid DEV_USERNAME or DEV_PASSWORD; password must have 12–1024 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	hash, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO users (username, salt, password_hash) VALUES (?, ?, ?) ON CONFLICT(username) DO UPDATE SET salt=excluded.salt, password_hash=excluded.password_hash`, username, salt, hash); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE username = ?)`, username); err != nil {
		return err
	}
	return tx.Commit()
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func tokenHash(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }

type tokenLifetime struct {
	AccessMinutes int `json:"access_minutes"`
	RefreshHours  int `json:"refresh_hours"`
}

func loadTokenLifetime(db *sql.DB) (tokenLifetime, error) {
	var lifetime tokenLifetime
	err := db.QueryRow("SELECT access_minutes, refresh_hours FROM token_lifetime_config WHERE id=1").Scan(&lifetime.AccessMinutes, &lifetime.RefreshHours)
	return lifetime, err
}

func isSQLiteBusy(err error) bool {
	var coded interface{ Code() int }
	if errors.As(err, &coded) {
		code := coded.Code() & 0xff
		if code == 5 || code == 6 {
			return true
		}
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") || strings.Contains(message, "database is busy")
}

func validTokenLifetime(lifetime tokenLifetime) bool {
	return lifetime.AccessMinutes >= 1 && lifetime.AccessMinutes <= 60 && lifetime.RefreshHours >= 1 && lifetime.RefreshHours <= 720 && time.Duration(lifetime.RefreshHours)*time.Hour > time.Duration(lifetime.AccessMinutes)*time.Minute
}

func setTokenCookie(w http.ResponseWriter, name, value string, secure, httpOnly bool, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: httpOnly, Secure: secure, SameSite: http.SameSiteStrictMode, Expires: expires, MaxAge: maxAge})
}

func cleanupExpiredSessions(ctx context.Context, db *sql.DB, now time.Time) error {
	if _, err := db.ExecContext(ctx, "DELETE FROM refresh_sessions WHERE refresh_expires<=?", now.Unix()); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "DELETE FROM sessions WHERE expires<=? AND NOT EXISTS (SELECT 1 FROM refresh_sessions WHERE session_hash=sessions.token_hash AND refresh_expires>?)", now.Unix(), now.Unix())
	return err
}

func clearTokenCookies(w http.ResponseWriter, secure bool) {
	for _, name := range []string{"__Host-session", "__Host-refresh", "__Host-refresh-csrf", "dev-session", "dev-refresh", "dev-refresh-csrf"} {
		http.SetCookie(w, &http.Cookie{Name: name, Path: "/", Secure: secure, HttpOnly: !strings.HasSuffix(name, "-csrf"), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	}
}

type loginLimit struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func (l *loginLimit) allow(host string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for key, times := range l.attempts {
		if len(times) == 0 || now.Sub(times[len(times)-1]) >= 15*time.Minute {
			delete(l.attempts, key)
		}
	}
	times := l.attempts[host]
	keep := times[:0]
	for _, t := range times {
		if now.Sub(t) < 15*time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= 5 || (len(l.attempts) >= 10000 && len(keep) == 0) {
		return false
	}
	l.attempts[host] = append(keep, now)
	return true
}

func authHandler(db *sql.DB, origin string, trustedProxy netip.Addr, timezone *time.Location) http.Handler {
	limit := &loginLimit{attempts: make(map[string][]time.Time)}
	cookieName := "__Host-session"
	refreshCookieName := "__Host-refresh"
	secureCookie := true
	if u, err := url.Parse(origin); err == nil && u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		cookieName = "dev-session"
		refreshCookieName = "dev-refresh"
		secureCookie = false
	}
	mux := http.NewServeMux()
	post := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if r.Header.Get("Origin") != origin {
				http.Error(w, "forbidden", 403)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("POST /api/login", post(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			http.Error(w, "invalid client address", http.StatusBadRequest)
			return
		}
		peer, err := netip.ParseAddr(host)
		if err != nil || peer.Zone() != "" {
			http.Error(w, "invalid client address", http.StatusBadRequest)
			return
		}
		client := peer.Unmap()
		if trustedProxy.IsValid() && client == trustedProxy.Unmap() {
			values := r.Header.Values("X-Real-IP")
			if len(values) != 1 {
				http.Error(w, "invalid client address", http.StatusBadRequest)
				return
			}
			client, err = netip.ParseAddr(values[0])
			if err != nil || client.Zone() != "" {
				http.Error(w, "invalid client address", http.StatusBadRequest)
				return
			}
			client = client.Unmap()
		}
		// ponytail: /64 groups common IPv6 subnets; add a deployment-specific policy if prefixes vary.
		if client.Is6() {
			client = netip.PrefixFrom(client, 64).Masked().Addr()
		}
		if !limit.allow(client.String()) {
			http.Error(w, "too many requests", 429)
			return
		}
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF || input.Username == "" || len(input.Username) > 128 || len(input.Password) > 1024 {
			http.Error(w, "invalid request", 400)
			return
		}
		var id int64
		var salt, hash []byte
		var isAdmin bool
		var subject string
		err = db.QueryRow("SELECT id, salt, password_hash, is_admin, ldap_subject FROM users WHERE username = ? AND active = 1", input.Username).Scan(&id, &salt, &hash, &isAdmin, &subject)
		if err != nil && err != sql.ErrNoRows {
			http.Error(w, "internal error", 500)
			return
		}
		if err == sql.ErrNoRows {
			var localExists int
			if db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE username=? AND ldap_subject='')", input.Username).Scan(&localExists) != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if localExists != 0 {
				http.Error(w, "invalid credentials", 401)
				return
			}
			subject, valid, ldapErr := ldapAuthenticate(input.Username, input.Password)
			if ldapErr != nil {
				http.Error(w, "authentication unavailable", 503)
				return
			}
			if !valid {
				http.Error(w, "invalid credentials", 401)
				return
			}
			result, insertErr := db.Exec("INSERT INTO users(username,salt,password_hash,is_admin,ldap_subject) VALUES(?,?,?,0,?) ON CONFLICT(username) DO NOTHING", input.Username, make([]byte, 16), make([]byte, 32), subject)
			if insertErr != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if n, _ := result.RowsAffected(); n == 0 {
				http.Error(w, "invalid credentials", 401)
				return
			}
			if err := db.QueryRow("SELECT id,is_admin FROM users WHERE username=? AND ldap_subject=? AND active=1", input.Username, subject).Scan(&id, &isAdmin); err != nil {
				http.Error(w, "invalid credentials", 401)
				return
			}
			salt, hash = make([]byte, 16), make([]byte, 32)
		} else if subject == "" {
			candidate, hashErr := pbkdf2.Key(sha256.New, input.Password, salt, passwordIterations, 32)
			if hashErr != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if subtle.ConstantTimeCompare(hash, candidate) != 1 {
				http.Error(w, "invalid credentials", 401)
				return
			}
		} else {
			valid, statusErr := checkLDAPSubject(subject)
			if statusErr != nil && !valid {
				http.Error(w, "authentication unavailable", 503)
				return
			}
			if !valid {
				_, _ = db.Exec("DELETE FROM sessions WHERE user_id=?", id)
				http.Error(w, "invalid credentials", 401)
				return
			}
			subject2, authenticated, authErr := ldapAuthenticate(input.Username, input.Password)
			if authErr != nil {
				http.Error(w, "authentication unavailable", 503)
				return
			}
			if !authenticated || subject2 != subject {
				http.Error(w, "invalid credentials", 401)
				return
			}
		}
		token, err := randomToken()
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		csrf, err := randomToken()
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		lifetime, err := loadTokenLifetime(db)
		if err != nil || !validTokenLifetime(lifetime) {
			http.Error(w, "internal error", 500)
			return
		}
		refresh, err := randomToken()
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		now := time.Now()
		accessExpires := now.Add(time.Duration(lifetime.AccessMinutes) * time.Minute)
		refreshExpires := now.Add(time.Duration(lifetime.RefreshHours) * time.Hour)
		result, err := db.Exec("INSERT INTO sessions (token_hash, user_id, csrf, expires) SELECT ?, id, ?, ? FROM users WHERE id = ? AND active = 1 AND password_hash = ? AND salt = ?", tokenHash(token), csrf, accessExpires.Unix(), id, hash, salt)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			http.Error(w, "invalid credentials", 401)
			return
		}
		if _, err := db.Exec("INSERT INTO refresh_sessions(session_hash,refresh_hash,access_hash,csrf,refresh_expires) VALUES(?,?,?,?,?)", tokenHash(token), tokenHash(refresh), tokenHash(token), csrf, refreshExpires.Unix()); err != nil {
			_, _ = db.Exec("DELETE FROM sessions WHERE token_hash=?", tokenHash(token))
			if isSQLiteBusy(err) {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "internal error", 500)
			return
		}
		setTokenCookie(w, cookieName, token, secureCookie, true, accessExpires, int(time.Until(accessExpires).Seconds()))
		setTokenCookie(w, refreshCookieName, refresh, secureCookie, true, refreshExpires, int(time.Until(refreshExpires).Seconds()))
		setTokenCookie(w, refreshCookieName+"-csrf", csrf, secureCookie, false, refreshExpires, int(time.Until(refreshExpires).Seconds()))
		var language string
		if err := db.QueryRow("SELECT language FROM users WHERE id = ?", id).Scan(&language); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"username": input.Username, "csrf_token": csrf, "language": language, "is_admin": isAdmin})
	}))
	session := func(w http.ResponseWriter, r *http.Request) (string, string, string, bool) {
		w.Header().Set("Cache-Control", "no-store")
		cookies := r.CookiesNamed(cookieName)
		if len(cookies) != 1 || len(cookies[0].Value) != 43 {
			http.Error(w, "unauthorized", 401)
			return "", "", "", false
		}
		c := cookies[0]
		var username, csrf, subject string
		var isAdmin bool
		err := db.QueryRow("SELECT users.username, sessions.csrf, users.ldap_subject, users.is_admin FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.expires>? AND users.active=1", tokenHash(c.Value), tokenHash(c.Value), tokenHash(c.Value), time.Now().Unix()).Scan(&username, &csrf, &subject, &isAdmin)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "unauthorized", 401)
			return "", "", "", false
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return "", "", "", false
		}
		if subject != "" {
			valid, statusErr := checkLDAPSubject(subject)
			if !valid {
				if statusErr == nil {
					_, _ = db.Exec("DELETE FROM sessions WHERE user_id=(SELECT id FROM users WHERE ldap_subject=?)", subject)
				}
				http.Error(w, "unauthorized", 401)
				return "", "", "", false
			}
		}
		if !isAdmin && (r.Method != http.MethodGet || r.URL.Path == "/api/users") && r.URL.Path != "/api/logout" && r.URL.Path != "/api/session/language" && r.URL.Path != "/api/series/preview" {
			http.Error(w, "forbidden", 403)
			return "", "", "", false
		}
		return c.Value, username, csrf, true
	}
	mux.HandleFunc("POST /api/session/refresh", post(func(w http.ResponseWriter, r *http.Request) {
		refreshMu.Lock()
		defer refreshMu.Unlock()
		cookies := r.CookiesNamed(refreshCookieName)
		csrfCookies := r.CookiesNamed(refreshCookieName + "-csrf")
		if len(csrfCookies) != 1 || len(csrfCookies[0].Value) != 43 || subtle.ConstantTimeCompare([]byte(csrfCookies[0].Value), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if len(cookies) != 1 || len(cookies[0].Value) != 43 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		refreshToken, err := randomToken()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		accessToken, err := randomToken()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		csrf, err := randomToken()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		lifetime, err := loadTokenLifetime(db)
		if err != nil || !validTokenLifetime(lifetime) {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		now := time.Now()
		accessExpires := now.Add(time.Duration(lifetime.AccessMinutes) * time.Minute)
		refreshExpires := now.Add(time.Duration(lifetime.RefreshHours) * time.Hour)
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			if isSQLiteBusy(err) {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback()
		var userID int64
		var subject, currentCSRF string
		err = tx.QueryRow("SELECT users.id, users.ldap_subject, refresh_sessions.csrf FROM sessions JOIN users ON users.id=sessions.user_id JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE refresh_sessions.refresh_hash=? AND refresh_sessions.refresh_expires>? AND users.active=1", tokenHash(cookies[0].Value), now.Unix()).Scan(&userID, &subject, &currentCSRF)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			if isSQLiteBusy(err) {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if subtle.ConstantTimeCompare([]byte(currentCSRF), []byte(csrfCookies[0].Value)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if subject != "" {
			valid, statusErr := checkLDAPSubject(subject)
			if !valid {
				if statusErr == nil {
					_, _ = tx.Exec("DELETE FROM sessions WHERE user_id=?", userID)
					_ = tx.Commit()
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		result, err := tx.Exec("UPDATE sessions SET token_hash=?, csrf=?, expires=? WHERE token_hash=(SELECT session_hash FROM refresh_sessions WHERE refresh_hash=? AND refresh_expires>?)", tokenHash(accessToken), csrf, accessExpires.Unix(), tokenHash(cookies[0].Value), now.Unix())
		if err != nil {
			if isSQLiteBusy(err) {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if rows, err := result.RowsAffected(); err != nil || rows != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if _, err := tx.Exec("UPDATE refresh_sessions SET session_hash=?, refresh_hash=?, access_hash=?, csrf=?, refresh_expires=? WHERE refresh_hash=? AND refresh_expires>?", tokenHash(accessToken), tokenHash(refreshToken), tokenHash(accessToken), csrf, refreshExpires.Unix(), tokenHash(cookies[0].Value), now.Unix()); err != nil {
			if isSQLiteBusy(err) {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(); err != nil {
			if isSQLiteBusy(err) {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		setTokenCookie(w, cookieName, accessToken, secureCookie, true, accessExpires, int(time.Until(accessExpires).Seconds()))
		setTokenCookie(w, refreshCookieName, refreshToken, secureCookie, true, refreshExpires, int(time.Until(refreshExpires).Seconds()))
		setTokenCookie(w, refreshCookieName+"-csrf", csrf, secureCookie, false, refreshExpires, int(time.Until(refreshExpires).Seconds()))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"csrf_token": csrf})
	}))
	mux.HandleFunc("GET /api/admin/token-lifetime", func(w http.ResponseWriter, r *http.Request) {
		token, _, _, ok := session(w, r)
		if !ok {
			return
		}
		var admin bool
		if err := db.QueryRow("SELECT users.is_admin FROM users JOIN sessions ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?) AND sessions.expires>? AND users.active=1", tokenHash(token), tokenHash(token), time.Now().Unix()).Scan(&admin); err != nil || !admin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		lifetime, err := loadTokenLifetime(db)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{"access_minutes": lifetime.AccessMinutes, "refresh_hours": lifetime.RefreshHours})
	})
	mux.HandleFunc("PUT /api/admin/token-lifetime", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var input tokenLifetime
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF || !validTokenLifetime(input) {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		result, err := db.Exec("UPDATE token_lifetime_config SET access_minutes=?, refresh_hours=? WHERE id=1 AND EXISTS (SELECT 1 FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE (sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) AND sessions.csrf=? AND sessions.expires>? AND users.active=1 AND users.is_admin=1)", input.AccessMinutes, input.RefreshHours, tokenHash(token), tokenHash(token), csrf, time.Now().Unix())
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if rows, err := result.RowsAffected(); err != nil || rows != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		_, username, csrf, ok := session(w, r)
		if !ok {
			return
		}
		var language string
		var isAdmin bool
		if err := db.QueryRow("SELECT language, is_admin FROM users WHERE username = ? AND active = 1", username).Scan(&language, &isAdmin); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"username": username, "csrf_token": csrf, "language": language, "is_admin": isAdmin})
	})
	mux.HandleFunc("PUT /api/session/language", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		var input struct {
			Language string `json:"language"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF || (input.Language != "vi" && input.Language != "en" && input.Language != "zh-CN") {
			http.Error(w, "invalid request", 400)
			return
		}
		result, err := db.Exec("UPDATE users SET language = ? WHERE active = 1 AND id = (SELECT user_id FROM sessions LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?) AND sessions.expires>?)", input.Language, tokenHash(token), tokenHash(token), time.Now().Unix())
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/logout", post(func(w http.ResponseWriter, r *http.Request) {
		accessCookies := r.CookiesNamed(cookieName)
		accessValid := false
		if len(accessCookies) == 1 && len(accessCookies[0].Value) == 43 {
			var csrf string
			accessHash := tokenHash(accessCookies[0].Value)
			if err := db.QueryRow("SELECT sessions.csrf FROM sessions LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?) AND sessions.expires>?", accessHash, accessHash, time.Now().Unix()).Scan(&csrf); err == nil {
				if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
					http.Error(w, "forbidden", 403)
					return
				}
				tx, err := db.BeginTx(r.Context(), nil)
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				defer tx.Rollback()
				if _, err := tx.Exec("DELETE FROM refresh_sessions WHERE session_hash=? AND access_hash=?", accessHash, accessHash); err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if _, err := tx.Exec("DELETE FROM sessions WHERE token_hash=? AND NOT EXISTS (SELECT 1 FROM refresh_sessions WHERE session_hash=?)", accessHash, accessHash); err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if err := tx.Commit(); err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				accessValid = true
			}
		}
		if !accessValid {
			refresh := r.CookiesNamed(refreshCookieName)
			csrfCookies := r.CookiesNamed(refreshCookieName + "-csrf")
			if len(refresh) != 1 || len(refresh[0].Value) != 43 || len(csrfCookies) != 1 || len(csrfCookies[0].Value) != 43 || subtle.ConstantTimeCompare([]byte(csrfCookies[0].Value), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			tx, err := db.BeginTx(r.Context(), nil)
			if err != nil {
				if isSQLiteBusy(err) {
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			defer tx.Rollback()
			var sessionHash []byte
			err = tx.QueryRow("SELECT session_hash FROM refresh_sessions WHERE refresh_hash=? AND csrf=? AND refresh_expires>?", tokenHash(refresh[0].Value), csrfCookies[0].Value, time.Now().Unix()).Scan(&sessionHash)
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if err != nil {
				if isSQLiteBusy(err) {
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if _, err := tx.Exec("DELETE FROM refresh_sessions WHERE session_hash=?", sessionHash); err != nil {
				if isSQLiteBusy(err) {
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if _, err := tx.Exec("DELETE FROM sessions WHERE token_hash=?", sessionHash); err != nil {
				if isSQLiteBusy(err) {
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if err := tx.Commit(); err != nil {
				if isSQLiteBusy(err) {
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}
		clearTokenCookies(w, secureCookie)
		w.WriteHeader(204)
	}))
	registerUserHandlers(mux, db, post, session)
	registerRoomHandlers(mux, db, post, session)
	registerBookingHandlers(mux, db, post, session)
	registerSeriesHandlers(mux, db, post, session, timezone)
	registerAlertHandlers(mux, db, post, session)
	registerDeviceHandlers(mux, db, post, session)
	registerDisplayHandlers(mux, db, post, session)
	return mux
}

func readPassword(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, 1026))
	if err != nil {
		return "", err
	}
	if len(data) > 1025 {
		return "", fmt.Errorf("password too long")
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r"), nil
}
