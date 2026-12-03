package service

import (
	pegawaiclient "api-simrs/internal/modules/pegawai/client"
	"api-simrs/internal/modules/pegawai/repository"
	"context"
	"errors"
)

// PegawaiClientImpl implementasi kontrak pegawai/client untuk modul lain.
type PegawaiClientImpl struct {
	repo repository.PegawaiRepository
}

var _ pegawaiclient.PegawaiClient = (*PegawaiClientImpl)(nil)

func NewPegawaiClient(repo repository.PegawaiRepository) *PegawaiClientImpl {
	return &PegawaiClientImpl{repo: repo}
}

func (c *PegawaiClientImpl) FindByNIP(ctx context.Context, nip string) (pegawaiclient.Pegawai, bool, error) {
	p, err := c.repo.Get(ctx, nip)
	if errors.Is(err, repository.ErrNotFound) {
		return pegawaiclient.Pegawai{}, false, nil
	}
	if err != nil {
		return pegawaiclient.Pegawai{}, false, err
	}
	return pegawaiclient.Pegawai{NIP: p.NIP, Nama: p.Nama, Aktif: p.Aktif, Petugas: p.Petugas}, true, nil
}

func (c *PegawaiClientImpl) Names(ctx context.Context, nips []string) (map[string]string, error) {
	return c.repo.Names(ctx, nips)
}
