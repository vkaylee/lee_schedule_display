package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRoleManagementAndAuditAPI(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(&WriteDB{db}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(username,salt,password_hash,is_admin) VALUES ('viewer',X'01',X'02',0),('admin',X'01',X'02',1)`); err != nil {
		t.Fatal(err)
	}
	viewer, admin := strings.Repeat("v", 43), strings.Repeat("a", 43)
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,1,'csrf',?),(?,2,'csrf',?)", tokenHash(viewer), time.Now().Add(time.Hour).Unix(), tokenHash(admin), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h := handlerWithAuth(db, "https://example.test", netip.Addr{})
	req := func(method, path, body, token, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	// Non-admin blocked from all role and audit endpoints.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/roles", ""},
		{http.MethodPost, "/api/roles", `{"name":"Op","permissions":["rooms.read"]}`},
		{http.MethodPut, "/api/roles/1", `{"name":"Op","permissions":["rooms.read"]}`},
		{http.MethodDelete, "/api/roles/1", ""},
		{http.MethodPost, "/api/users/1/role", `{"role_id":1}`},
		{http.MethodGet, "/api/admin/rbac-audit", ""},
	} {
		if w := req(tc.method, tc.path, tc.body, viewer, "csrf"); w.Code != http.StatusForbidden {
			t.Fatalf("viewer %s %s=%d", tc.method, tc.path, w.Code)
		}
	}

	// Admin lists initial Viewer role.
	type roleItem struct {
		ID          int64    `json:"id"`
		Name        string   `json:"name"`
		Permissions []string `json:"permissions"`
		UserCount   int      `json:"user_count"`
		IsDefault   bool     `json:"is_default"`
	}
	w := req(http.MethodGet, "/api/roles", "", admin, "")
	if w.Code != http.StatusOK {
		t.Fatalf("list roles=%d %s", w.Code, w.Body.String())
	}
	var roles []roleItem
	if err := json.Unmarshal(w.Body.Bytes(), &roles); err != nil || len(roles) != 1 || roles[0].ID != 1 || !roles[0].IsDefault || roles[0].UserCount != 2 {
		t.Fatalf("initial roles=%+v err=%v", roles, err)
	}

	// Validation and duplicate checks.
	if w := req(http.MethodPost, "/api/roles", `{"name":"  ","permissions":["rooms.read"]}`, admin, "csrf"); w.Code != http.StatusBadRequest {
		t.Fatalf("blank role name=%d", w.Code)
	}
	if w := req(http.MethodPost, "/api/roles", `{"name":"Bad","permissions":["bogus.perm"]}`, admin, "csrf"); w.Code != http.StatusBadRequest {
		t.Fatalf("bad permission=%d", w.Code)
	}
	if w := req(http.MethodPost, "/api/roles", `{"name":"Viewer","permissions":["rooms.read"]}`, admin, "csrf"); w.Code != http.StatusConflict {
		t.Fatalf("duplicate role=%d", w.Code)
	}
	if w := req(http.MethodPost, "/api/roles", `{"name":"Operator","permissions":["bookings.manage","devices.link.read"]}`, admin, "wrong"); w.Code != http.StatusForbidden {
		t.Fatalf("bad csrf=%d", w.Code)
	}

	// Create custom role.
	w = req(http.MethodPost, "/api/roles", `{"name":"Operator","permissions":["bookings.manage","devices.link.read"]}`, admin, "csrf")
	if w.Code != http.StatusCreated {
		t.Fatalf("create role=%d %s", w.Code, w.Body.String())
	}
	var created roleItem
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ID < 2 || created.Name != "Operator" {
		t.Fatalf("created=%+v err=%v", created, err)
	}

	// Assign role to user 1 and verify session updates immediately.
	if w := req(http.MethodPost, "/api/users/1/role", `{"role_id":2}`, admin, "csrf"); w.Code != http.StatusNoContent {
		t.Fatalf("assign role=%d %s", w.Code, w.Body.String())
	}
	sw := req(http.MethodGet, "/api/session", "", viewer, "")
	if sw.Code != http.StatusOK {
		t.Fatalf("viewer session=%d", sw.Code)
	}
	var sess struct {
		RoleID      int64    `json:"role_id"`
		RoleName    string   `json:"role_name"`
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(sw.Body.Bytes(), &sess); err != nil {
		t.Fatal(err)
	}
	wantPerms := []string{"bookings.manage", "bookings.private.read", "bookings.read", "devices.link.read", "devices.read"}
	if sess.RoleID != 2 || sess.RoleName != "Operator" || !reflect.DeepEqual(sess.Permissions, wantPerms) {
		t.Fatalf("updated session=%+v want perms=%v", sess, wantPerms)
	}

	// Cannot delete in-use role or edit/delete default Viewer role.
	if w := req(http.MethodDelete, "/api/roles/2", "", admin, "csrf"); w.Code != http.StatusConflict {
		t.Fatalf("delete in-use role=%d", w.Code)
	}
	if w := req(http.MethodDelete, "/api/roles/1", "", admin, "csrf"); w.Code != http.StatusConflict {
		t.Fatalf("delete default role=%d", w.Code)
	}
	if w := req(http.MethodPut, "/api/roles/1", `{"name":"Viewer2","permissions":["rooms.read"]}`, admin, "csrf"); w.Code != http.StatusConflict {
		t.Fatalf("edit default role=%d", w.Code)
	}

	// Update custom role permissions and verify session immediately reflects it.
	if w := req(http.MethodPut, "/api/roles/2", `{"name":"Room Lead","permissions":["rooms.manage"]}`, admin, "csrf"); w.Code != http.StatusOK {
		t.Fatalf("update role=%d %s", w.Code, w.Body.String())
	}
	sw = req(http.MethodGet, "/api/session", "", viewer, "")
	if err := json.Unmarshal(sw.Body.Bytes(), &sess); err != nil {
		t.Fatal(err)
	}
	if sess.RoleName != "Room Lead" || !reflect.DeepEqual(sess.Permissions, []string{"rooms.manage", "rooms.read"}) {
		t.Fatalf("after role update session=%+v", sess)
	}

	// Verify GET /api/users includes role_id and role_name.
	uw := req(http.MethodGet, "/api/users", "", admin, "")
	if uw.Code != http.StatusOK || !strings.Contains(uw.Body.String(), `"role_name":"Room Lead"`) {
		t.Fatalf("users=%d %s", uw.Code, uw.Body.String())
	}

	// Reassign user 1 back to Viewer, then delete custom role.
	if w := req(http.MethodPost, "/api/users/1/role", `{"role_id":1}`, admin, "csrf"); w.Code != http.StatusNoContent {
		t.Fatalf("reassign viewer=%d", w.Code)
	}
	if w := req(http.MethodDelete, "/api/roles/2", "", admin, "csrf"); w.Code != http.StatusNoContent {
		t.Fatalf("delete unused role=%d %s", w.Code, w.Body.String())
	}

	// Audit log captures all actions.
	aw := req(http.MethodGet, "/api/admin/rbac-audit", "", admin, "")
	if aw.Code != http.StatusOK {
		t.Fatalf("audit=%d %s", aw.Code, aw.Body.String())
	}
	var audits []struct {
		Actor  string `json:"actor"`
		Action string `json:"action"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(aw.Body.Bytes(), &audits); err != nil || len(audits) != 5 {
		t.Fatalf("audits=%+v err=%v", audits, err)
	}
	if audits[0].Action != "role.delete" || audits[4].Action != "role.create" || audits[0].Actor != "admin" {
		t.Fatalf("unexpected audit order/content: %+v", audits)
	}
}
