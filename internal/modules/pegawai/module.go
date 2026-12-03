// Package pegawai data pegawai SIMRS (pegawai, departemen, petugas), hanya baca.
// Modul lain memakainya lewat paket pegawai/client.
package pegawai

import (
	pegawaiclient "api-simrs/internal/modules/pegawai/client"
	"api-simrs/internal/modules/pegawai/handler"
	"api-simrs/internal/modules/pegawai/repository"
	"api-simrs/internal/modules/pegawai/service"
	"api-simrs/internal/shared/middleware"
	"api-simrs/internal/simrs"

	"github.com/gofiber/fiber/v2"
)

const ScopeRead = "pegawai.read"

type Module struct {
	// Client untuk di-inject ke modul lain.
	Client  pegawaiclient.PegawaiClient
	handler *handler.PegawaiHandler
}

func New(queries *simrs.Queries) *Module {
	return NewWithRepository(repository.NewPegawaiRepository(queries))
}

// NewWithRepository dipakai test untuk memasang repository palsu.
func NewWithRepository(repo repository.PegawaiRepository) *Module {
	return &Module{
		Client:  service.NewPegawaiClient(repo),
		handler: handler.NewPegawaiHandler(service.NewPegawaiService(repo)),
	}
}

// Register route yang butuh tanda tangan (router sudah dipasang middleware.ClientAuth).
func (m *Module) Register(protected fiber.Router) {
	g := protected.Group("/pegawai")
	read := middleware.RequireScope(ScopeRead)
	g.Get("/", read, m.handler.List)
	g.Get("/:nip", read, m.handler.Get)
}
