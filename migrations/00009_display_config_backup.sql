-- +goose Up
CREATE TABLE display_config_backups (device_id INTEGER PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE, display_config TEXT NOT NULL);

-- +goose Down
DROP TABLE display_config_backups;
