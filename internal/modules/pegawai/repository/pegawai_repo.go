package repository

import (
	"api-simrs/internal/modules/pegawai/model"
	"api-simrs/internal/simrs"
	"context"
	"database/sql"
	"errors"
)

// ErrNotFound pegawai tidak ditemukan.
var ErrNotFound = errors.New("pegawai tidak ditemukan")

// Query filter yang sudah disusun service.
type Query struct {
	NIP      string
	NamaPola string
	Semua    bool // termasuk yang sudah keluar
	Limit    int
	Offset   int
}

type PegawaiRepository interface {
	List(ctx context.Context, q Query) ([]model.Pegawai, error)
	Count(ctx context.Context, q Query) (int, error)
	Get(ctx context.Context, nip string) (model.Pegawai, error)
	Names(ctx context.Context, nips []string) (map[string]string, error)
}

type ImplPegawaiRepository struct {
	q *simrs.Queries
}

var _ PegawaiRepository = (*ImplPegawaiRepository)(nil)

func NewPegawaiRepository(q *simrs.Queries) *ImplPegawaiRepository {
	return &ImplPegawaiRepository{q: q}
}

func (r *ImplPegawaiRepository) List(ctx context.Context, q Query) ([]model.Pegawai, error) {
	rows, err := r.q.ListPegawai(ctx, simrs.ListPegawaiParams{
		Nik: q.NIP, NamaPola: q.NamaPola, Semua: flag(q.Semua), Limit: int32(q.Limit), Offset: int32(q.Offset),
	})
	if err != nil {
		return nil, err
	}
	items := make([]model.Pegawai, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPegawai(simrs.GetPegawaiRow(row)))
	}
	return items, nil
}

func (r *ImplPegawaiRepository) Count(ctx context.Context, q Query) (int, error) {
	total, err := r.q.CountPegawai(ctx, simrs.CountPegawaiParams{Nik: q.NIP, NamaPola: q.NamaPola, Semua: flag(q.Semua)})
	return int(total), err
}

func (r *ImplPegawaiRepository) Get(ctx context.Context, nip string) (model.Pegawai, error) {
	row, err := r.q.GetPegawai(ctx, nip)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Pegawai{}, ErrNotFound
	}
	if err != nil {
		return model.Pegawai{}, err
	}
	return toPegawai(row), nil
}

func (r *ImplPegawaiRepository) Names(ctx context.Context, nips []string) (map[string]string, error) {
	names := map[string]string{}
	if len(nips) == 0 {
		return names, nil
	}
	rows, err := r.q.ListNamaPegawai(ctx, nips)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		names[row.Nik] = row.Nama
	}
	return names, nil
}

func toPegawai(row simrs.GetPegawaiRow) model.Pegawai {
	p := model.Pegawai{
		NIP: row.Nik, Nama: row.Nama, Jabatan: row.Jbtn, Status: string(row.SttsAktif),
		Aktif: string(row.SttsAktif) != "KELUAR", Petugas: row.Petugas,
	}
	if row.Departemen != "" {
		p.Departemen = &model.Departemen{Kode: row.Departemen, Nama: row.NamaDepartemen.String}
	}
	return p
}

func flag(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
