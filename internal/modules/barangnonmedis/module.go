// Package barangnonmedis barang non-medis IPSRS: data barang (ipsrsbarang) beserta satuan dan
// jenisnya, serta stok keluar (ipsrspengeluaran) dan stock opname-nya (ipsrsopname). Hapus barang = soft delete (status '0'),
// sama seperti di aplikasi Khanza.
package barangnonmedis

import (
	"api-simrs/internal/modules/barangnonmedis/handler"
	"api-simrs/internal/modules/barangnonmedis/repository"
	"api-simrs/internal/modules/barangnonmedis/service"
	pegawaiclient "api-simrs/internal/modules/pegawai/client"
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/middleware"
	"api-simrs/internal/simrs"
	"database/sql"
	"log/slog"

	"github.com/gofiber/fiber/v2"
)

const (
	ScopeRead  = "barang_nonmedis.read"
	ScopeWrite = "barang_nonmedis.write" // tambah, ubah, hapus, pulihkan

	ScopeStokKeluarRead  = "stok_keluar_nonmedis.read"
	ScopeStokKeluarWrite = "stok_keluar_nonmedis.write"

	ScopeStokOpnameRead  = "stok_opname_nonmedis.read"
	ScopeStokOpnameWrite = "stok_opname_nonmedis.write"
)

type Module struct {
	Service    service.BarangService
	handler    *handler.BarangHandler
	stokKeluar *handler.StokKeluarHandler
	stokOpname *handler.StokOpnameHandler
	readOnly   bool
}

// New readOnly = SIMRS_DB_READ_ONLY: endpoint tulis menjawab 503 tanpa menyentuh database.
// db dipakai stok keluar dan opname untuk transaksi; pegawai untuk memvalidasi NIP petugas.
func New(queries *simrs.Queries, db *sql.DB, sqlLog *slog.Logger, readOnly bool, pegawai pegawaiclient.PegawaiClient) *Module {
	return NewWithRepositories(
		repository.NewBarangRepository(queries), repository.NewStokKeluarRepository(db, sqlLog),
		repository.NewStokOpnameRepository(db, sqlLog), readOnly, pegawai,
	)
}

// NewWithRepositories dipakai test untuk memasang repository palsu.
func NewWithRepositories(
	barang repository.BarangRepository, stok repository.StokKeluarRepository, opname repository.StokOpnameRepository,
	readOnly bool, pegawai pegawaiclient.PegawaiClient,
) *Module {
	svc := service.NewBarangService(barang)
	return &Module{
		Service:    svc,
		handler:    handler.NewBarangHandler(svc),
		stokKeluar: handler.NewStokKeluarHandler(service.NewStokKeluarService(stok, pegawai)),
		stokOpname: handler.NewStokOpnameHandler(service.NewStokOpnameService(opname, pegawai)),
		readOnly:   readOnly,
	}
}

// Register route yang butuh tanda tangan (router sudah dipasang middleware.ClientAuth).
func (m *Module) Register(protected fiber.Router) {
	g := protected.Group("/barang-nonmedis")
	read := middleware.RequireScope(ScopeRead)
	write := middleware.RequireScope(ScopeWrite)

	// Route statis didaftarkan sebelum /:kode.
	g.Get("/", read, m.handler.List)
	g.Get("/jenis", read, m.handler.ListJenis)
	g.Get("/jenis/:jenis", read, m.handler.ListByJenis)
	g.Get("/satuan", read, m.handler.ListSatuan)
	g.Get("/:kode", read, m.handler.Get)

	g.Post("/", write, m.writable, m.handler.Create)
	g.Put("/:kode", write, m.writable, m.handler.Update)
	g.Delete("/:kode", write, m.writable, m.handler.Delete)
	g.Post("/:kode/restore", write, m.writable, m.handler.Restore)

	out := protected.Group("/stok-keluar-nonmedis")
	out.Get("/", middleware.RequireScope(ScopeStokKeluarRead), m.stokKeluar.List)
	out.Post("/", middleware.RequireScope(ScopeStokKeluarWrite), m.writable, m.stokKeluar.Create)

	so := protected.Group("/stok-opname-nonmedis")
	so.Get("/", middleware.RequireScope(ScopeStokOpnameRead), m.stokOpname.List)
	so.Post("/", middleware.RequireScope(ScopeStokOpnameWrite), m.writable, m.stokOpname.Create)
	so.Get("/:kode/:tanggal", middleware.RequireScope(ScopeStokOpnameRead), m.stokOpname.Get)
	so.Put("/:kode/:tanggal", middleware.RequireScope(ScopeStokOpnameWrite), m.writable, m.stokOpname.Update)
}

func (m *Module) writable(c *fiber.Ctx) error {
	if m.readOnly {
		return exception.New(fiber.StatusServiceUnavailable, "API sedang mode read-only (SIMRS_DB_READ_ONLY=true)")
	}
	return c.Next()
}
