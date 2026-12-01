package main

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/pressly/goose/v3"
)

// ReadDB exposes read queries only; SQLite query_only also enforces this at runtime.
type ReadDB struct{ db *sql.DB }

type WriteDB struct{ db *sql.DB }

type writePoolKey struct{ db *sql.DB }

func (w *WriteDB) key() writePoolKey { return writePoolKey{w.db} }

func (r *ReadDB) Query(query string, args ...any) (*sql.Rows, error) {
	return r.db.Query(query, args...)
}

func (r *ReadDB) QueryRow(query string, args ...any) *sql.Row {
	return r.db.QueryRow(query, args...)
}

func (r *ReadDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return r.db.QueryRowContext(ctx, query, args...)
}

func (r *ReadDB) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
}

func (r *ReadDB) Stats() sql.DBStats       { return r.db.Stats() }
func (r *ReadDB) Close() error             { return r.db.Close() }
func (r *ReadDB) valid() bool              { return r != nil && r.db != nil }
func (r *ReadDB) setMaxIdleConns(n int)    { r.db.SetMaxIdleConns(n) }
func (w *WriteDB) Stats() sql.DBStats      { return w.db.Stats() }
func (w *WriteDB) Close() error            { return w.db.Close() }
func (w *WriteDB) valid() bool             { return w != nil && w.db != nil }
func (w *WriteDB) Ping() error             { return w.db.Ping() }
func (w *WriteDB) Begin() (*sql.Tx, error) { return w.db.Begin() }
func (w *WriteDB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	return w.db.BeginTx(ctx, opts)
}
func (w *WriteDB) Conn(ctx context.Context) (*sql.Conn, error) {
	return w.db.Conn(ctx)
}
func (w *WriteDB) gooseProvider(fsys fs.FS, table string) (*goose.Provider, error) {
	return goose.NewProvider(
		goose.DialectSQLite3,
		w.db,
		fsys,
		goose.WithTableName(table),
		goose.WithDisableGlobalRegistry(true),
		goose.WithLogger(goose.NopLogger()),
	)
}
func (w *WriteDB) Exec(query string, args ...any) (sql.Result, error) {
	return w.db.Exec(query, args...)
}
func (w *WriteDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return w.db.ExecContext(ctx, query, args...)
}
func (w *WriteDB) QueryRow(query string, args ...any) *sql.Row {
	return w.db.QueryRow(query, args...)
}
func (w *WriteDB) Query(query string, args ...any) (*sql.Rows, error) {
	return w.db.Query(query, args...)
}

func databaseReadLimit(value string) (int, error) {
	if value == "" {
		return 3, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("DB_MAX_READ_CONNS must be a positive integer")
	}
	return n, nil
}

func openDatabasePools(path string, readLimit int) (*ReadDB, *WriteDB, error) {
	if path == ":memory:" || strings.Contains(path, "mode=memory") || strings.HasPrefix(path, "file::memory:") {
		return nil, nil, fmt.Errorf("in-memory databases are not supported with separate pools")
	}
	if readLimit < 1 {
		return nil, nil, fmt.Errorf("read pool limit must be positive")
	}
	dsn := sqliteDSN(path) + "&_pragma=busy_timeout(5000)"
	write, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, nil, err
	}
	write.SetMaxOpenConns(1)
	var mode string
	if err = write.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		_ = write.Close()
		return nil, nil, err
	}
	if !strings.EqualFold(mode, "wal") {
		_ = write.Close()
		return nil, nil, fmt.Errorf("SQLite WAL unavailable: %s", mode)
	}
	read, err := sql.Open("sqlite", dsn+"&_pragma=query_only(1)")
	if err != nil {
		_ = write.Close()
		return nil, nil, err
	}
	read.SetMaxOpenConns(readLimit)
	if err = read.Ping(); err != nil {
		_ = read.Close()
		_ = write.Close()
		return nil, nil, err
	}
	return &ReadDB{read}, &WriteDB{write}, nil
}
