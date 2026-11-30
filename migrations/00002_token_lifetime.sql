-- +goose Up
CREATE TABLE refresh_sessions (
    session_hash BLOB PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE ON UPDATE CASCADE,
    refresh_hash BLOB NOT NULL UNIQUE,
    access_hash BLOB NOT NULL UNIQUE,
    csrf TEXT NOT NULL,
    refresh_expires INTEGER NOT NULL
);
CREATE TABLE token_lifetime_config (
    id INTEGER PRIMARY KEY CHECK(id=1),
    access_minutes INTEGER NOT NULL CHECK(access_minutes BETWEEN 1 AND 60),
    refresh_hours INTEGER NOT NULL CHECK(refresh_hours BETWEEN 1 AND 720),
    CHECK(refresh_hours * 60 > access_minutes)
);
INSERT INTO token_lifetime_config(id,access_minutes,refresh_hours) VALUES(1,15,12);
