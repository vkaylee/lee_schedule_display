-- +goose Up
CREATE TABLE token_lifetime_config_new (
    id INTEGER PRIMARY KEY CHECK(id=1),
    access_minutes INTEGER NOT NULL CHECK(access_minutes BETWEEN 1 AND 10080),
    refresh_hours INTEGER NOT NULL CHECK(refresh_hours BETWEEN 1 AND 720),
    CHECK(refresh_hours * 60 > access_minutes)
);
INSERT INTO token_lifetime_config_new(id,access_minutes,refresh_hours)
SELECT id,access_minutes,refresh_hours FROM token_lifetime_config;
DROP TABLE token_lifetime_config;
ALTER TABLE token_lifetime_config_new RENAME TO token_lifetime_config;
