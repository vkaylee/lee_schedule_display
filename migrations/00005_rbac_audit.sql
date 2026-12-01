-- +goose Up
CREATE TABLE rbac_audit (
    id INTEGER PRIMARY KEY,
    actor_id INTEGER NOT NULL REFERENCES users(id),
    action TEXT NOT NULL CHECK(action IN ('role.create','role.update','role.delete','user.role')),
    target_role_id INTEGER,
    target_user_id INTEGER,
    detail TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
