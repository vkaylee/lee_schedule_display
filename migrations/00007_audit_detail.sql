-- +goose Up
ALTER TABLE booking_audit ADD COLUMN detail TEXT NOT NULL DEFAULT '';
ALTER TABLE series_audit ADD COLUMN detail TEXT NOT NULL DEFAULT '';
ALTER TABLE occurrence_audit ADD COLUMN detail TEXT NOT NULL DEFAULT '';
