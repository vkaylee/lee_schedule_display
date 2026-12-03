-- +goose Up
CREATE TABLE devices_next (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, revoked INTEGER NOT NULL DEFAULT 0 CHECK(revoked IN (0,1)), language TEXT NOT NULL DEFAULT 'vi' CHECK(language IN ('vi','en','zh-CN')), display_config TEXT NOT NULL DEFAULT '', public_id TEXT NOT NULL DEFAULT '');
INSERT INTO devices_next(id,name,revoked,language,display_config,public_id) SELECT id,name,revoked,language,display_config,public_id FROM devices;
DROP TABLE devices;
ALTER TABLE devices_next RENAME TO devices;
CREATE UNIQUE INDEX devices_public_id ON devices(public_id) WHERE public_id<>'';
