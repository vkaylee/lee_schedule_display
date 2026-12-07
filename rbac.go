package main

import "sort"

var allPermissions = []string{
	"alerts.acknowledge",
	"alerts.read",
	"bookings.manage",
	"bookings.private.read",
	"bookings.read",
	"devices.link.read",
	"devices.manage",
	"devices.read",
	"displays.manage",
	"rooms.manage",
	"rooms.read",
}

var impliedPermissions = map[string][]string{
	"alerts.acknowledge":    {"alerts.read"},
	"bookings.manage":       {"bookings.private.read", "bookings.read"},
	"bookings.private.read": {"bookings.read"},
	"devices.link.read":     {"devices.read"},
	"devices.manage":        {"devices.link.read", "devices.read"},
	"displays.manage":       {"devices.read"},
	"rooms.manage":          {"rooms.read"},
}

func validPermission(permission string) bool {
	for _, p := range allPermissions {
		if p == permission {
			return true
		}
	}
	return false
}

func expandPermissions(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	for _, p := range raw {
		if !validPermission(p) {
			continue
		}
		seen[p] = struct{}{}
		for _, implied := range impliedPermissions[p] {
			seen[implied] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func loadUserAccess(db *ReadDB, userID int64) (int64, string, []string, error) {
	var isAdmin bool
	var roleID int64
	var roleName string
	err := db.QueryRow(`SELECT u.is_admin, COALESCE(r.id, 0), COALESCE(r.name, '') FROM users u LEFT JOIN user_roles ur ON ur.user_id=u.id LEFT JOIN roles r ON r.id=ur.role_id WHERE u.id=? AND u.active=1`, userID).Scan(&isAdmin, &roleID, &roleName)
	if err != nil {
		return 0, "", nil, err
	}
	if isAdmin {
		return roleID, roleName, append([]string(nil), allPermissions...), nil
	}
	if roleID == 0 {
		return 0, "", []string{}, nil
	}
	rows, err := db.Query("SELECT permission FROM role_permissions WHERE role_id=?", roleID)
	if err != nil {
		return 0, "", nil, err
	}
	defer func() { _ = rows.Close() }()
	var raw []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return 0, "", nil, err
		}
		raw = append(raw, p)
	}
	if err := rows.Err(); err != nil {
		return 0, "", nil, err
	}
	return roleID, roleName, expandPermissions(raw), nil
}

func routeAllowed(pattern string, isAdmin bool) bool {
	switch pattern {
	case "GET /api/session", "PUT /api/session/language":
		return true
	case "GET /api/admin/token-lifetime",
		"PUT /api/admin/token-lifetime",
		"GET /api/admin/ldap",
		"POST /api/admin/ldap/test",
		"PUT /api/admin/ldap",
		"GET /api/admin/rbac-audit",
		"GET /api/admin/database/events",
		"GET /api/users",
		"POST /api/users",
		"POST /api/users/{id}/disable",
		"POST /api/users/{id}/password",
		"POST /api/users/{id}/admin",
		"POST /api/users/{id}/role",
		"GET /api/roles",
		"POST /api/roles",
		"PUT /api/roles/{id}",
		"DELETE /api/roles/{id}",
		"POST /api/devices/{id}/presence/test",
		"DELETE /api/devices/{id}":
		return isAdmin
	case "GET /api/rooms",
		"POST /api/rooms",
		"POST /api/rooms/{id}",
		"GET /api/bookings",
		"GET /api/bookings/audit",
		"POST /api/bookings",
		"POST /api/bookings/{id}",
		"POST /api/bookings/{id}/cancel",
		"GET /api/series",
		"POST /api/series",
		"POST /api/series/{id}",
		"POST /api/series/{id}/cancel",
		"POST /api/series/{id}/occurrences/{original}",
		"POST /api/series/{id}/occurrences/{original}/cancel",
		"POST /api/series/preview",
		"GET /api/alerts/status",
		"GET /api/alerts",
		"POST /api/alerts/{id}/acknowledge",
		"GET /api/devices",
		"POST /api/devices",
		"POST /api/devices/{id}/clone",
		"PUT /api/devices/{id}/name",
		"POST /api/devices/{id}/revoke",
		"POST /api/devices/{id}/reactivate",
		"PUT /api/devices/{id}/language",
		"GET /api/devices/{id}/display",
		"POST /api/devices/{id}/display",
		"GET /api/session/events":
		return true
	default:
		return false
	}
}
