package utils

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// DBTX sama dengan interface DBTX hasil sqlc, jadi SQLLogger bisa dipakai untuk
// database API (internal/generated) maupun SIMRS (internal/simrs).
type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// SQLLogger membungkus koneksi (*sql.DB atau *sql.Tx) supaya setiap query dicatat ke sql log.
// Dipakai sebagai pengganti db di `generated.New(...)`.
type SQLLogger struct {
	conn   DBTX
	label  string
	logger *slog.Logger
}

// NewSQLLogger label membedakan database di log, mis. "api" atau "simrs".
func NewSQLLogger(conn DBTX, label string, logger *slog.Logger) *SQLLogger {
	return &SQLLogger{conn: conn, label: label, logger: logger}
}

func (d *SQLLogger) log(ctx context.Context, query string, start time.Time) {
	if d.logger == nil || !d.logger.Enabled(ctx, slog.LevelInfo) {
		return
	}
	d.logger.InfoContext(ctx, fmt.Sprintf("[%s] %s (%d ms)", d.label, FormatQuery(query), time.Since(start).Milliseconds()))
}

func (d *SQLLogger) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	defer d.log(ctx, query, time.Now())
	return d.conn.ExecContext(ctx, query, args...)
}

func (d *SQLLogger) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return d.conn.PrepareContext(ctx, query)
}

func (d *SQLLogger) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	defer d.log(ctx, query, time.Now())
	return d.conn.QueryContext(ctx, query, args...)
}

func (d *SQLLogger) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	defer d.log(ctx, query, time.Now())
	return d.conn.QueryRowContext(ctx, query, args...)
}

// FormatQuery isi baris log satu query, mis. `GetBarang: SELECT ... WHERE kode = ...`.
// sqlc menaruh komentar `-- name: <Nama> :one` di awal query, dipakai sebagai prefix.
//
// Nilai parameter TIDAK PERNAH dicatat: setiap placeholder `?` ditulis sebagai Mask ("..."),
// karena nilainya bisa berisi data pasien (no RM, NIK, nama, dll).
func FormatQuery(query string) string {
	name, statement := "", strings.TrimSpace(query)
	for strings.HasPrefix(statement, "--") {
		line, rest, _ := strings.Cut(statement, "\n")
		if fields := strings.Fields(strings.TrimPrefix(line, "-- name:")); strings.HasPrefix(line, "-- name:") && len(fields) > 0 {
			name = fields[0] + ": "
		}
		statement = strings.TrimSpace(rest)
	}
	statement = strings.Join(strings.Fields(statement), " ")
	return name + strings.ReplaceAll(statement, "?", Mask)
}
