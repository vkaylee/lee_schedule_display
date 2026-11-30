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
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-ldap/ldap/v3"
	"io"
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

func migrate(db *sql.DB) error {
	return migrateContext(context.Background(), db)
}

func migrateContext(ctx context.Context, db *sql.DB) (resultErr error) {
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
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != 0 && version != 19 && version != 20 && version != 21 && version != 22 && version != 23 {
		return errors.New("unsupported database version")
	}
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
	if version == 0 {
		var objects int
		if err := tx.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'`).Scan(&objects); err != nil {
			return err
		}
		if objects != 0 {
			return errors.New("database is not empty: create a new empty database")
		}
		if _, err := tx.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE, salt BLOB NOT NULL, password_hash BLOB NOT NULL, active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')), is_admin INTEGER NOT NULL DEFAULT 1 CHECK(is_admin IN (0,1)), ldap_subject TEXT NOT NULL DEFAULT '');
CREATE UNIQUE INDEX users_ldap_subject ON users(ldap_subject) WHERE ldap_subject<>'';
CREATE TABLE sessions (token_hash BLOB PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id), csrf TEXT NOT NULL, expires INTEGER NOT NULL);
CREATE TABLE account_audit (id INTEGER PRIMARY KEY, actor_id INTEGER NOT NULL, target_id INTEGER NOT NULL, action TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE rooms (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)), show_title INTEGER NOT NULL DEFAULT 0 CHECK (show_title IN (0,1)), show_organizer INTEGER NOT NULL DEFAULT 0 CHECK (show_organizer IN (0,1)));
CREATE TABLE bookings (id INTEGER PRIMARY KEY, room_id INTEGER NOT NULL REFERENCES rooms(id), title TEXT NOT NULL, organizer TEXT NOT NULL, private INTEGER NOT NULL CHECK(private IN (0,1)), starts INTEGER NOT NULL, ends INTEGER NOT NULL CHECK(ends > starts), canceled INTEGER NOT NULL DEFAULT 0 CHECK(canceled IN (0,1)), version INTEGER NOT NULL DEFAULT 1);
CREATE INDEX bookings_room_time ON bookings(room_id, starts, ends) WHERE canceled = 0;
CREATE TABLE booking_audit (id INTEGER PRIMARY KEY, actor_id INTEGER NOT NULL, booking_id INTEGER NOT NULL, action TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE devices (id INTEGER PRIMARY KEY, name TEXT NOT NULL, revoked INTEGER NOT NULL DEFAULT 0 CHECK(revoked IN (0,1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')), display_config TEXT NOT NULL DEFAULT '', public_id TEXT NOT NULL DEFAULT '');
CREATE UNIQUE INDEX devices_public_id ON devices(public_id) WHERE public_id<>'';
CREATE TABLE booking_series (id INTEGER PRIMARY KEY, room_id INTEGER NOT NULL REFERENCES rooms(id), title TEXT NOT NULL, organizer TEXT NOT NULL, private INTEGER NOT NULL CHECK(private IN (0,1)), rule TEXT NOT NULL, actor_id INTEGER NOT NULL REFERENCES users(id), checked_through INTEGER, version INTEGER NOT NULL DEFAULT 1, canceled INTEGER NOT NULL DEFAULT 0 CHECK(canceled IN (0,1)));
CREATE TABLE series_occurrences (series_id INTEGER NOT NULL REFERENCES booking_series(id), original_starts INTEGER NOT NULL, starts INTEGER NOT NULL, ends INTEGER NOT NULL CHECK(ends > starts), version INTEGER NOT NULL DEFAULT 1, canceled INTEGER NOT NULL DEFAULT 0 CHECK(canceled IN (0,1)), skipped INTEGER NOT NULL DEFAULT 0 CHECK(skipped IN (0,1)), room_id INTEGER REFERENCES rooms(id), title TEXT, organizer TEXT, private INTEGER CHECK(private IN (0,1)), PRIMARY KEY(series_id,original_starts));
CREATE INDEX series_occurrences_time ON series_occurrences(starts,ends);
CREATE TABLE occurrence_audit (id INTEGER PRIMARY KEY, actor_id INTEGER NOT NULL, series_id INTEGER NOT NULL, original_starts INTEGER NOT NULL, action TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE conflict_alerts (id INTEGER PRIMARY KEY, series_a INTEGER NOT NULL, original_a INTEGER NOT NULL, series_b INTEGER NOT NULL, original_b INTEGER NOT NULL, active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)), acknowledged INTEGER NOT NULL DEFAULT 0 CHECK(acknowledged IN (0,1)), UNIQUE(series_a,original_a,series_b,original_b));
CREATE TABLE conflict_scan_status(id INTEGER PRIMARY KEY CHECK(id=1),last_success INTEGER,checked_from INTEGER,checked_through INTEGER,attempt INTEGER NOT NULL DEFAULT 0,failed INTEGER NOT NULL DEFAULT 0 CHECK(failed IN (0,1)));
INSERT INTO conflict_scan_status(id) VALUES(1);
CREATE TABLE room_scan_status(room_id INTEGER PRIMARY KEY REFERENCES rooms(id),last_success INTEGER,checked_from INTEGER,checked_through INTEGER,attempt INTEGER NOT NULL DEFAULT 0,failed INTEGER NOT NULL DEFAULT 0 CHECK(failed IN (0,1)));
CREATE TABLE materialization_coverage(series_id INTEGER PRIMARY KEY REFERENCES booking_series(id), starts INTEGER NOT NULL, ends INTEGER NOT NULL CHECK(ends>starts));
CREATE TABLE series_audit (id INTEGER PRIMARY KEY, actor_id INTEGER NOT NULL, series_id INTEGER NOT NULL, action TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE series_creation_keys (actor_id INTEGER NOT NULL REFERENCES users(id), idempotency_key TEXT NOT NULL, payload_hash BLOB NOT NULL, series_id INTEGER NOT NULL REFERENCES booking_series(id), created_at INTEGER NOT NULL, PRIMARY KEY(actor_id, idempotency_key));
CREATE TABLE ldap_config (id INTEGER PRIMARY KEY CHECK(id=1), url TEXT NOT NULL, bind_dn TEXT NOT NULL, bind_password TEXT NOT NULL, base_dn TEXT NOT NULL);
PRAGMA user_version=23`); err != nil {
			return err
		}
	}
	var compatible bool
	if err := tx.QueryRow(`SELECT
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
	if version == 19 || version == 20 || version == 21 {
		rows, err := tx.Query("PRAGMA foreign_key_check")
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
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return tx.Commit()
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
	secureCookie := true
	if u, err := url.Parse(origin); err == nil && u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		cookieName = "dev-session"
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
		expires := time.Now().Add(sessionDuration)
		result, err := db.Exec("INSERT INTO sessions (token_hash, user_id, csrf, expires) SELECT ?, id, ?, ? FROM users WHERE id = ? AND active = 1 AND password_hash = ? AND salt = ?", tokenHash(token), csrf, expires.Unix(), id, hash, salt)
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			http.Error(w, "invalid credentials", 401)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: secureCookie, SameSite: http.SameSiteStrictMode, Expires: expires, MaxAge: int(sessionDuration.Seconds())})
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
		err := db.QueryRow("SELECT users.username, sessions.csrf, users.ldap_subject, users.is_admin FROM sessions JOIN users ON users.id = sessions.user_id WHERE sessions.token_hash = ? AND sessions.expires > ? AND users.active = 1", tokenHash(c.Value), time.Now().Unix()).Scan(&username, &csrf, &subject, &isAdmin)
		if err == sql.ErrNoRows {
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
		result, err := db.Exec("UPDATE users SET language = ? WHERE active = 1 AND id = (SELECT user_id FROM sessions WHERE token_hash = ? AND expires > ?)", input.Language, tokenHash(token), time.Now().Unix())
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
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		if _, err := db.Exec("DELETE FROM sessions WHERE token_hash = ?", tokenHash(token)); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", Secure: secureCookie, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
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
