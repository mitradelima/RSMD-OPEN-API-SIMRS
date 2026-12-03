// Package client daftar aplikasi klien. Ditulis manual oleh admin di clients.json + file public key
// (lihat model.File); API hanya membaca. Tidak punya route.
package client

import "api-simrs/internal/modules/client/repository"

type Module struct {
	Repo *repository.FileClientRepository
}

func New(clientsFile string) *Module {
	return &Module{Repo: repository.NewFileClientRepository(clientsFile)}
}
