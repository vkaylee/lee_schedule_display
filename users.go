package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/go-ldap/ldap/v3"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type sessionCheck func(http.ResponseWriter, *http.Request) (string, string, string, bool)

func registerLDAPAdminHandlers(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck) {
	mux.HandleFunc("GET /api/admin/ldap", func(w http.ResponseWriter, r *http.Request) {
		token, username, _, ok := session(w, r)
		if !ok {
			return
		}
		var admin bool
		if err := readDB.QueryRow("SELECT is_admin FROM users JOIN sessions ON users.id=sessions.user_id WHERE sessions.token_hash=? AND sessions.expires>? AND users.username=? AND users.active=1", tokenHash(token), time.Now().Unix(), username).Scan(&admin); err != nil || !admin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		settings := currentLDAPSettings()
		var configured bool
		if err := readDB.QueryRow("SELECT EXISTS(SELECT 1 FROM ldap_config WHERE id=1 AND url<>'')").Scan(&configured); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"url": settings.url, "bind_dn": settings.bindDN, "base_dn": settings.baseDN, "configured": configured})
	})
	mux.HandleFunc("POST /api/admin/ldap/test", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		var admin bool
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 || readDB.QueryRow("SELECT users.is_admin AND users.ldap_subject='' FROM sessions JOIN users ON users.id=sessions.user_id WHERE sessions.token_hash=? AND sessions.expires>? AND users.active=1", tokenHash(token), time.Now().Unix()).Scan(&admin) != nil || !admin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var input struct {
			URL          string `json:"url"`
			BindDN       string `json:"bind_dn"`
			BindPassword string `json:"bind_password"`
			BaseDN       string `json:"base_dn"`
		}
		if !decodeStrictJSON(w, r, 8192, &input) {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		current := currentLDAPSettings()
		if input.BindPassword == "" && input.URL == current.url && input.BindDN == current.bindDN {
			input.BindPassword = current.bindPassword
		}
		settings, err := validateLDAPSettings(input.URL, input.BindDN, input.BindPassword, input.BaseDN)
		if err != nil || settings.url == "" {
			http.Error(w, "invalid_settings", http.StatusBadRequest)
			return
		}
		conn, err := ldap.DialURL(settings.url, ldap.DialWithTLSConfig(settings.tlsConfig), ldap.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}))
		if err != nil {
			code := "connection_failed"
			var dns *net.DNSError
			var cert x509.UnknownAuthorityError
			var hostname x509.HostnameError
			var record tls.RecordHeaderError
			if errors.As(err, &dns) {
				code = "dns_failed"
			} else if errors.As(err, &cert) || errors.As(err, &hostname) || errors.As(err, &record) {
				code = "tls_failed"
			}
			http.Error(w, code, http.StatusBadGateway)
			return
		}
		defer func() { _ = conn.Close() }()
		conn.SetTimeout(5 * time.Second)
		if err := conn.Bind(settings.bindDN, settings.bindPassword); err != nil {
			http.Error(w, "bind_failed", http.StatusBadGateway)
			return
		}
		_, err = conn.Search(ldap.NewSearchRequest(settings.baseDN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", []string{"1.1"}, nil))
		if err != nil {
			http.Error(w, "search_failed", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("PUT /api/admin/ldap", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		ldapWriteMu.Lock()
		defer ldapWriteMu.Unlock()
		var input struct {
			URL          string `json:"url"`
			BindDN       string `json:"bind_dn"`
			BindPassword string `json:"bind_password"`
			BaseDN       string `json:"base_dn"`
		}
		if !decodeStrictJSON(w, r, 8192, &input) {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		current := currentLDAPSettings()
		if input.BindPassword == "" {
			input.BindPassword = current.bindPassword
		}
		settings, err := validateLDAPSettings(input.URL, input.BindDN, input.BindPassword, input.BaseDN)
		if err != nil {
			http.Error(w, "invalid LDAP settings", http.StatusBadRequest)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		var admin bool
		if err = tx.QueryRow("SELECT users.is_admin FROM sessions JOIN users ON users.id=sessions.user_id WHERE sessions.token_hash=? AND sessions.csrf=? AND sessions.expires>? AND users.active=1", tokenHash(token), csrf, time.Now().Unix()).Scan(&admin); err != nil || !admin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if _, err = tx.Exec("INSERT INTO ldap_config(id,url,bind_dn,bind_password,base_dn) VALUES(1,?,?,?,?) ON CONFLICT(id) DO UPDATE SET url=excluded.url,bind_dn=excluded.bind_dn,bind_password=excluded.bind_password,base_dn=excluded.base_dn", settings.url, settings.bindDN, settings.bindPassword, settings.baseDN); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if err = tx.Commit(); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		setLDAPSettings(settings)
		w.WriteHeader(http.StatusNoContent)
	}))
}

func registerUserHandlersWithReadPool(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck) {
	registerLDAPAdminHandlers(mux, db, readDB, post, session)
	mux.HandleFunc("GET /api/users", func(w http.ResponseWriter, r *http.Request) {
		if _, _, _, ok := session(w, r); !ok {
			return
		}
		rows, err := readDB.Query("SELECT u.id, u.username, u.display_name, u.active, u.ldap_subject <> '', u.is_admin, COALESCE(r.id, 1), COALESCE(r.name, 'Viewer') FROM users u LEFT JOIN user_roles ur ON ur.user_id=u.id LEFT JOIN roles r ON r.id=ur.role_id ORDER BY u.id")
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = rows.Close() }()
		users := make([]struct {
			ID          int64  `json:"id"`
			Username    string `json:"username"`
			DisplayName string `json:"display_name"`
			Active      bool   `json:"active"`
			LDAP        bool   `json:"ldap"`
			Admin       bool   `json:"is_admin"`
			RoleID      int64  `json:"role_id"`
			RoleName    string `json:"role_name"`
		}, 0)
		for rows.Next() {
			var user struct {
				ID          int64  `json:"id"`
				Username    string `json:"username"`
				DisplayName string `json:"display_name"`
				Active      bool   `json:"active"`
				LDAP        bool   `json:"ldap"`
				Admin       bool   `json:"is_admin"`
				RoleID      int64  `json:"role_id"`
				RoleName    string `json:"role_name"`
			}
			if err := rows.Scan(&user.ID, &user.Username, &user.DisplayName, &user.Active, &user.LDAP, &user.Admin, &user.RoleID, &user.RoleName); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			users = append(users, user)
		}
		if rows.Err() != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(users)
	})

	mutate := func(action string) http.HandlerFunc {
		return post(func(w http.ResponseWriter, r *http.Request) {
			token, _, csrf, ok := session(w, r)
			if !ok {
				return
			}
			if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			var target int64
			if action != "create" {
				var err error
				target, err = strconv.ParseInt(r.PathValue("id"), 10, 64)
				if err != nil || target <= 0 {
					http.Error(w, "invalid request", 400)
					return
				}
			}
			var input struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
			var salt, hash []byte
			if action != "disable" {
				if !decodeStrictJSON(w, r, 4096, &input) || len(input.Password) < 12 || len(input.Password) > 1024 || (action == "create" && (input.Username == "" || len(input.Username) > 128 || strings.TrimSpace(input.Username) != input.Username)) || (action == "password" && input.Username != "") {
					http.Error(w, "invalid request", 400)
					return
				}
				salt = make([]byte, 16)
				if _, err := rand.Read(salt); err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				var err error
				hash, err = pbkdf2.Key(sha256.New, input.Password, salt, passwordIterations, 32)
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
			}
			tx, err := db.Begin()
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			defer func() { _ = tx.Rollback() }()
			// Acquire the SQLite write lock before revalidating authorization and invariants.
			if _, err = tx.Exec("UPDATE users SET active = active WHERE 0"); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			var actor int64
			err = tx.QueryRow("SELECT users.id FROM sessions JOIN users ON users.id = sessions.user_id WHERE sessions.token_hash = ? AND sessions.csrf = ? AND sessions.expires > ? AND users.active = 1 AND users.is_admin=1", tokenHash(token), csrf, time.Now().Unix()).Scan(&actor)
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if action == "create" {
				var exists int
				if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE username = ?)", input.Username).Scan(&exists); err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if exists != 0 {
					http.Error(w, "conflict", http.StatusConflict)
					return
				}
				var result sql.Result
				result, err = tx.Exec("INSERT INTO users (username, salt, password_hash, is_admin) VALUES (?, ?, ?, 0)", input.Username, salt, hash)
				if err == nil {
					target, err = result.LastInsertId()
				}
			} else {
				var active, targetAdmin bool
				err = tx.QueryRow("SELECT active, is_admin FROM users WHERE id = ?", target).Scan(&active, &targetAdmin)
				if errors.Is(err, sql.ErrNoRows) {
					http.Error(w, "not found", 404)
					return
				}
				if err != nil {
					http.Error(w, "internal error", 500)
					return
				}
				if !active {
					http.Error(w, "conflict", http.StatusConflict)
					return
				}
				if action == "disable" {
					var count int
					if err = tx.QueryRow("SELECT COUNT(*) FROM users WHERE active = 1").Scan(&count); err != nil {
						http.Error(w, "internal error", 500)
						return
					}
					if count <= 1 {
						http.Error(w, "conflict", http.StatusConflict)
						return
					}
					if targetAdmin {
						if err = tx.QueryRow("SELECT COUNT(*) FROM users WHERE active=1 AND is_admin=1").Scan(&count); err != nil {
							http.Error(w, "internal error", 500)
							return
						}
						if count <= 1 {
							http.Error(w, "conflict", http.StatusConflict)
							return
						}
					}
					_, err = tx.Exec("UPDATE users SET active = 0 WHERE id = ?", target)
				} else {
					_, err = tx.Exec("UPDATE users SET salt = ?, password_hash = ? WHERE id = ?", salt, hash, target)
				}
				if err == nil {
					_, err = tx.Exec("DELETE FROM sessions WHERE user_id = ?", target)
				}
			}
			if err == nil {
				_, err = tx.Exec("INSERT INTO account_audit (actor_id, target_id, action, created_at) VALUES (?, ?, ?, ?)", actor, target, action, time.Now().Unix())
			}
			if err == nil {
				err = tx.Commit()
			}
			if err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if action == "create" {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusNoContent)
			}
		})
	}
	mux.HandleFunc("POST /api/users/{id}/admin", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "invalid request", 400)
			return
		}
		var input struct {
			Admin *bool `json:"is_admin"`
		}
		if !decodeStrictJSON(w, r, 1024, &input) || input.Admin == nil {
			http.Error(w, "invalid request", 400)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		var actor int64
		err = tx.QueryRow("SELECT users.id FROM sessions JOIN users ON users.id=sessions.user_id WHERE sessions.token_hash=? AND sessions.csrf=? AND sessions.expires>? AND users.active=1 AND users.is_admin=1", tokenHash(token), csrf, time.Now().Unix()).Scan(&actor)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var ldap, targetAdmin bool
		err = tx.QueryRow("SELECT ldap_subject<>'', is_admin FROM users WHERE id=? AND active=1", id).Scan(&ldap, &targetAdmin)
		if err == sql.ErrNoRows {
			http.Error(w, "not found", 404)
			return
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		if !ldap {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		if targetAdmin && !*input.Admin {
			var count int
			if err = tx.QueryRow("SELECT COUNT(*) FROM users WHERE active=1 AND is_admin=1").Scan(&count); err != nil {
				http.Error(w, "internal error", 500)
				return
			}
			if count <= 1 {
				http.Error(w, "conflict", http.StatusConflict)
				return
			}
		}
		_, err = tx.Exec("UPDATE users SET is_admin=? WHERE id=?", *input.Admin, id)
		if err == nil {
			_, err = tx.Exec("DELETE FROM sessions WHERE user_id=?", id)
		}
		if err == nil {
			_, err = tx.Exec("INSERT INTO account_audit(actor_id,target_id,action,created_at) VALUES(?,?,?,?)", actor, id, map[bool]string{true: "grant_admin", false: "revoke_admin"}[*input.Admin], time.Now().Unix())
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			http.Error(w, "internal error", 500)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/users", mutate("create"))
	mux.HandleFunc("POST /api/users/{id}/disable", mutate("disable"))
	mux.HandleFunc("POST /api/users/{id}/password", mutate("password"))
}
