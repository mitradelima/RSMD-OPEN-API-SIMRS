package providers

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// simrsMaxOpen pool dibuat kecil: API ini tamu di database produksi rumah sakit,
// jangan sampai menghabiskan koneksi yang dibutuhkan aplikasi SIMRS sendiri.
const simrsMaxOpen = 10

// NewSIMRSDB koneksi database SIMRS Khanza (read-only). Satu-satunya database yang dipakai API.
func NewSIMRSDB(dsn string) (*sql.DB, error) {
	return open(dsn, simrsMaxOpen)
}

func open(dsn string, maxOpen int) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxOpen / 2)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("gagal konek database: %w", err)
	}
	return db, nil
}
