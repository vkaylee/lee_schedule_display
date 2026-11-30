-- +goose Up
CREATE TABLE roles (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE CHECK(length(trim(name)) > 0)
);
CREATE TABLE role_permissions (
    role_id INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK(permission IN ('rooms.read','rooms.manage','bookings.read','bookings.private.read','bookings.manage','alerts.read','alerts.acknowledge','devices.read','devices.link.read','devices.manage','displays.manage')),
    PRIMARY KEY(role_id, permission)
);
CREATE TABLE user_roles (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    role_id INTEGER NOT NULL REFERENCES roles(id) ON DELETE RESTRICT
);
INSERT INTO roles(id,name) VALUES(1,'Viewer');
INSERT INTO role_permissions(role_id,permission) VALUES
    (1,'rooms.read'),(1,'bookings.read'),(1,'alerts.read'),(1,'devices.read');
INSERT INTO user_roles(user_id,role_id) SELECT id,1 FROM users;
-- +goose StatementBegin
CREATE TRIGGER users_assign_viewer AFTER INSERT ON users BEGIN
    INSERT INTO user_roles(user_id,role_id) VALUES(NEW.id,1);
END;
-- +goose StatementEnd
