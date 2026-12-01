package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type roleRecord struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	UserCount   int      `json:"user_count"`
	IsDefault   bool     `json:"is_default"`
}

func validateRolePayload(name string, rawPerms []string) (string, []string, bool) {
	if name == "" || strings.TrimSpace(name) != name || len(name) > 64 {
		return "", nil, false
	}
	seen := make(map[string]struct{}, len(rawPerms))
	perms := make([]string, 0, len(rawPerms))
	for _, p := range rawPerms {
		if !validPermission(p) {
			return "", nil, false
		}
		if _, dup := seen[p]; !dup {
			seen[p] = struct{}{}
			perms = append(perms, p)
		}
	}
	sort.Strings(perms)
	return name, perms, true
}

func txAdminActor(tx *sql.Tx, token, csrf string) (int64, int, error) {
	var actor int64
	var isAdmin bool
	h := tokenHash(token)
	err := tx.QueryRow(`SELECT users.id, users.is_admin FROM sessions JOIN users ON users.id=sessions.user_id LEFT JOIN refresh_sessions ON refresh_sessions.session_hash=sessions.token_hash WHERE ((sessions.token_hash=? AND (refresh_sessions.access_hash IS NULL OR refresh_sessions.access_hash=?)) OR refresh_sessions.access_hash=?) AND sessions.csrf=? AND sessions.expires>? AND users.active=1`, h, h, h, csrf, time.Now().Unix()).Scan(&actor, &isAdmin)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, http.StatusUnauthorized, err
	}
	if err != nil {
		return 0, http.StatusInternalServerError, err
	}
	if !isAdmin {
		return 0, http.StatusForbidden, errors.New("forbidden")
	}
	return actor, 0, nil
}

func requireAdminRead(db *ReadDB, username string) (int, bool) {
	var isAdmin bool
	err := db.QueryRow("SELECT is_admin FROM users WHERE username=? AND active=1", username).Scan(&isAdmin)
	if err != nil {
		return http.StatusInternalServerError, false
	}
	if !isAdmin {
		return http.StatusForbidden, false
	}
	return 0, true
}

func registerRoleHandlers(mux *http.ServeMux, db *WriteDB, readDB *ReadDB, post func(http.HandlerFunc) http.HandlerFunc, session sessionCheck) {
	mux.HandleFunc("GET /api/roles", func(w http.ResponseWriter, r *http.Request) {
		_, username, _, ok := session(w, r)
		if !ok {
			return
		}
		if status, allowed := requireAdminRead(readDB, username); !allowed {
			http.Error(w, http.StatusText(status), status)
			return
		}
		rows, err := readDB.Query(`SELECT r.id, r.name, (SELECT COUNT(*) FROM user_roles ur WHERE ur.role_id=r.id) FROM roles r ORDER BY r.id`)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = rows.Close() }()
		roles := make([]roleRecord, 0)
		byID := make(map[int64]int)
		for rows.Next() {
			var role roleRecord
			if err := rows.Scan(&role.ID, &role.Name, &role.UserCount); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			role.Permissions = []string{}
			role.IsDefault = role.ID == 1
			byID[role.ID] = len(roles)
			roles = append(roles, role)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		permRows, err := readDB.Query("SELECT role_id, permission FROM role_permissions ORDER BY role_id, permission")
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = permRows.Close() }()
		for permRows.Next() {
			var roleID int64
			var perm string
			if err := permRows.Scan(&roleID, &perm); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if idx, exists := byID[roleID]; exists {
				roles[idx].Permissions = append(roles[idx].Permissions, perm)
			}
		}
		if err := permRows.Err(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(roles)
	})

	mux.HandleFunc("POST /api/roles", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var input struct {
			Name        string   `json:"name"`
			Permissions []string `json:"permissions"`
		}
		if !decodeStrictJSON(w, r, 4096, &input) {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		name, perms, valid := validateRolePayload(input.Name, input.Permissions)
		if !valid {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		actor, status, err := txAdminActor(tx, token, csrf)
		if err != nil {
			http.Error(w, "forbidden", status)
			return
		}
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM roles WHERE lower(name)=lower(?))", name).Scan(&exists); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if exists {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		res, err := tx.Exec("INSERT INTO roles(name) VALUES(?)", name)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		roleID, err := res.LastInsertId()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		for _, p := range perms {
			if _, err := tx.Exec("INSERT INTO role_permissions(role_id, permission) VALUES(?,?)", roleID, p); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}
		detail, _ := json.Marshal(map[string]any{"name": name, "permissions": perms})
		if _, err := tx.Exec("INSERT INTO rbac_audit(actor_id,action,target_role_id,detail,created_at) VALUES(?,?,?,?,?)", actor, "role.create", roleID, string(detail), time.Now().Unix()); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(roleRecord{
			ID:          roleID,
			Name:        name,
			Permissions: perms,
			UserCount:   0,
			IsDefault:   false,
		})
	}))

	mux.HandleFunc("PUT /api/roles/{id}", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		roleID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || roleID <= 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		var input struct {
			Name        string   `json:"name"`
			Permissions []string `json:"permissions"`
		}
		if !decodeStrictJSON(w, r, 4096, &input) {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		name, perms, valid := validateRolePayload(input.Name, input.Permissions)
		if !valid {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		actor, status, err := txAdminActor(tx, token, csrf)
		if err != nil {
			http.Error(w, "forbidden", status)
			return
		}
		if roleID == 1 {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		var prevName string
		err = tx.QueryRow("SELECT name FROM roles WHERE id=?", roleID).Scan(&prevName)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		var dup bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM roles WHERE lower(name)=lower(?) AND id<>?)", name, roleID).Scan(&dup); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if dup {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		if _, err := tx.Exec("UPDATE roles SET name=? WHERE id=?", name, roleID); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if _, err := tx.Exec("DELETE FROM role_permissions WHERE role_id=?", roleID); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		for _, p := range perms {
			if _, err := tx.Exec("INSERT INTO role_permissions(role_id, permission) VALUES(?,?)", roleID, p); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}
		var userCount int
		if err := tx.QueryRow("SELECT COUNT(*) FROM user_roles WHERE role_id=?", roleID).Scan(&userCount); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		detail, _ := json.Marshal(map[string]any{"name": name, "permissions": perms})
		if _, err := tx.Exec("INSERT INTO rbac_audit(actor_id,action,target_role_id,detail,created_at) VALUES(?,?,?,?,?)", actor, "role.update", roleID, string(detail), time.Now().Unix()); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(roleRecord{
			ID:          roleID,
			Name:        name,
			Permissions: perms,
			UserCount:   userCount,
			IsDefault:   false,
		})
	}))

	mux.HandleFunc("DELETE /api/roles/{id}", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		roleID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || roleID <= 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		actor, status, err := txAdminActor(tx, token, csrf)
		if err != nil {
			http.Error(w, "forbidden", status)
			return
		}
		if roleID == 1 {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		var roleName string
		err = tx.QueryRow("SELECT name FROM roles WHERE id=?", roleID).Scan(&roleName)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		var inUse bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM user_roles WHERE role_id=?)", roleID).Scan(&inUse); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if inUse {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		if _, err := tx.Exec("DELETE FROM roles WHERE id=?", roleID); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		detail, _ := json.Marshal(map[string]any{"name": roleName})
		if _, err := tx.Exec("INSERT INTO rbac_audit(actor_id,action,target_role_id,detail,created_at) VALUES(?,?,?,?,?)", actor, "role.delete", roleID, string(detail), time.Now().Unix()); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("POST /api/users/{id}/role", post(func(w http.ResponseWriter, r *http.Request) {
		token, _, csrf, ok := session(w, r)
		if !ok {
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		userID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || userID <= 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		var input struct {
			RoleID int64 `json:"role_id"`
		}
		if !decodeStrictJSON(w, r, 1024, &input) || input.RoleID <= 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec("UPDATE users SET active=active WHERE 0"); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		actor, status, err := txAdminActor(tx, token, csrf)
		if err != nil {
			http.Error(w, "forbidden", status)
			return
		}
		var targetUser string
		err = tx.QueryRow("SELECT username FROM users WHERE id=?", userID).Scan(&targetUser)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		var targetRole string
		err = tx.QueryRow("SELECT name FROM roles WHERE id=?", input.RoleID).Scan(&targetRole)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if _, err := tx.Exec("INSERT INTO user_roles(user_id, role_id) VALUES(?, ?) ON CONFLICT(user_id) DO UPDATE SET role_id=excluded.role_id", userID, input.RoleID); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		detail, _ := json.Marshal(map[string]any{"username": targetUser, "role_name": targetRole})
		if _, err := tx.Exec("INSERT INTO rbac_audit(actor_id,action,target_role_id,target_user_id,detail,created_at) VALUES(?,?,?,?,?,?)", actor, "user.role", input.RoleID, userID, string(detail), time.Now().Unix()); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("GET /api/admin/rbac-audit", func(w http.ResponseWriter, r *http.Request) {
		_, username, _, ok := session(w, r)
		if !ok {
			return
		}
		if status, allowed := requireAdminRead(readDB, username); !allowed {
			http.Error(w, http.StatusText(status), status)
			return
		}
		rows, err := readDB.Query(`SELECT a.id, u.username, a.action, COALESCE(a.target_role_id, 0), COALESCE(a.target_user_id, 0), a.detail, a.created_at FROM rbac_audit a JOIN users u ON u.id=a.actor_id ORDER BY a.id DESC LIMIT 100`)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		defer func() { _ = rows.Close() }()
		entries := make([]struct {
			ID           int64  `json:"id"`
			Actor        string `json:"actor"`
			Action       string `json:"action"`
			TargetRoleID int64  `json:"target_role_id"`
			TargetUserID int64  `json:"target_user_id"`
			Detail       string `json:"detail"`
			CreatedAt    int64  `json:"created_at"`
		}, 0)
		for rows.Next() {
			var e struct {
				ID           int64  `json:"id"`
				Actor        string `json:"actor"`
				Action       string `json:"action"`
				TargetRoleID int64  `json:"target_role_id"`
				TargetUserID int64  `json:"target_user_id"`
				Detail       string `json:"detail"`
				CreatedAt    int64  `json:"created_at"`
			}
			if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.TargetRoleID, &e.TargetUserID, &e.Detail, &e.CreatedAt); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			entries = append(entries, e)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(entries)
	})
}
