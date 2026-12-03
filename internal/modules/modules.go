package modules

import (
	"api-simrs/internal/config"
	"api-simrs/internal/modules/audit"
	"api-simrs/internal/modules/auth"
	"api-simrs/internal/modules/barangnonmedis"
	"api-simrs/internal/modules/client"
	"api-simrs/internal/modules/pegawai"
	"api-simrs/internal/shared/middleware"
	"api-simrs/internal/shared/utils"
	"api-simrs/internal/simrs"
	"database/sql"
	"log/slog"

	"github.com/gofiber/fiber/v2"
)

// Modules menampung semua modul. Dependensi antar modul di-inject di sini.
//
// Menambah endpoint SIMRS baru (bertahap, sesuai kebutuhan): lihat docs/menambah-endpoint.md.
type Modules struct {
	// SIMRS koneksi database SIMRS Khanza, sudah dibungkus SQL logger.
	// Dipakai modul SIMRS, mis. poliklinik.New(simrs.New(m.SIMRS)).
	SIMRS utils.DBTX

	Client *client.Module
	Auth   *auth.Module
	Audit  *audit.Recorder

	BarangNonMedis *barangnonmedis.Module
	Pegawai        *pegawai.Module
}

// Bootstrap sqlLog: logger untuk setiap query (nil = tidak dicatat); auditLog: jejak akses.
// Error bila clients.json tidak ada atau salah tulis (server tidak boleh jalan).
func Bootstrap(simrsDB *sql.DB, cfg *config.Config, sqlLog, auditLog *slog.Logger) (*Modules, error) {
	m := &Modules{SIMRS: utils.NewSQLLogger(simrsDB, "simrs", sqlLog)}

	m.Client = client.New(cfg.ClientsFile)
	clients, err := m.Client.Repo.Load()
	if err != nil {
		return nil, err
	}
	slog.Info("daftar client dimuat", "file", cfg.ClientsFile, "jumlah", len(clients))
	m.Auth = auth.New(m.Client.Repo)
	m.Audit = audit.New(auditLog)

	queries := simrs.New(m.SIMRS)
	m.Pegawai = pegawai.New(queries)
	m.BarangNonMedis = barangnonmedis.New(queries, simrsDB, sqlLog, cfg.SIMRSReadOnly, m.Pegawai.Client)

	return m, nil
}

// Register semua route di bawah /api/v1. Setiap request wajib ditandatangani private key
// client (middleware.ClientAuth); endpoint SIMRS memasang RequireScope-nya sendiri.
func (m *Modules) Register(app *fiber.App) {
	v1 := app.Group("/api/v1", middleware.Audit(m.Audit))
	protected := v1.Group("", middleware.ClientAuth(m.Auth.Service))

	m.Auth.Register(protected)           // GET /me
	m.BarangNonMedis.Register(protected) // barang_nonmedis.* dan stok_keluar_nonmedis.*
	m.Pegawai.Register(protected)        // pegawai.read
}
