package repository

import (
	"api-simrs/internal/modules/barangnonmedis/model"
	"api-simrs/internal/simrs"
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
)

var (
	// ErrNotFound barang tidak ditemukan.
	ErrNotFound = errors.New("barang tidak ditemukan")
	// ErrDuplicate kode barang sudah dipakai (MySQL 1062).
	ErrDuplicate = errors.New("kode barang sudah dipakai")
	// ErrInvalidReference satuan/jenis tidak ada (MySQL 1452, foreign key).
	ErrInvalidReference = errors.New("satuan atau jenis tidak ditemukan")
	// ErrReadOnly koneksi SIMRS read-only (MySQL 1792, tx_read_only=1).
	ErrReadOnly = errors.New("koneksi SIMRS read-only")
)

// Query filter dalam bentuk pola LIKE ('%' = semua) yang sudah disusun service.
type Query struct {
	Kode       string
	NamaPola   string
	JenisPola  string
	StatusPola string
	Limit      int
	Offset     int
}

// Write data yang ditulis ke ipsrsbarang (sudah divalidasi service). KodeJenis "" = NULL.
type Write struct {
	Kode       string
	Nama       string
	KodeSatuan string
	KodeJenis  string
	Stok       float64
	Harga      float64
}

type BarangRepository interface {
	List(ctx context.Context, q Query) ([]model.Barang, error)
	Count(ctx context.Context, q Query) (int, error)
	Get(ctx context.Context, kode string) (model.Barang, error)
	ListJenis(ctx context.Context) ([]model.JenisRingkas, error)
	ListSatuan(ctx context.Context) ([]model.Satuan, error)
	SatuanExists(ctx context.Context, kode string) (bool, error)
	JenisExists(ctx context.Context, kode string) (bool, error)
	GetJenis(ctx context.Context, kode string) (model.Jenis, error)
	// LastKodeNumber angka terbesar dari kode berformat B<angka>; 0 bila belum ada.
	LastKodeNumber(ctx context.Context) (int64, error)

	Create(ctx context.Context, w Write) error
	Update(ctx context.Context, w Write) error
	SetActive(ctx context.Context, kode string, active bool) error
}

type ImplBarangRepository struct {
	q *simrs.Queries
}

var _ BarangRepository = (*ImplBarangRepository)(nil)

func NewBarangRepository(q *simrs.Queries) *ImplBarangRepository {
	return &ImplBarangRepository{q: q}
}

func (r *ImplBarangRepository) List(ctx context.Context, q Query) ([]model.Barang, error) {
	rows, err := r.q.ListBarangNonMedis(ctx, simrs.ListBarangNonMedisParams{
		Kode: q.Kode, NamaPola: q.NamaPola, JenisPola: nullString(q.JenisPola),
		StatusPola: simrs.IpsrsbarangStatus(q.StatusPola), Limit: int32(q.Limit), Offset: int32(q.Offset),
	})
	if err != nil {
		return nil, err
	}
	items := make([]model.Barang, 0, len(rows))
	for _, row := range rows {
		items = append(items, toBarang(simrs.GetBarangNonMedisRow(row)))
	}
	return items, nil
}

func (r *ImplBarangRepository) Count(ctx context.Context, q Query) (int, error) {
	total, err := r.q.CountBarangNonMedis(ctx, simrs.CountBarangNonMedisParams{
		Kode: q.Kode, NamaPola: q.NamaPola, JenisPola: nullString(q.JenisPola),
		StatusPola: simrs.IpsrsbarangStatus(q.StatusPola),
	})
	return int(total), err
}

func (r *ImplBarangRepository) Get(ctx context.Context, kode string) (model.Barang, error) {
	row, err := r.q.GetBarangNonMedis(ctx, kode)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Barang{}, ErrNotFound
	}
	if err != nil {
		return model.Barang{}, err
	}
	return toBarang(row), nil
}

func (r *ImplBarangRepository) ListJenis(ctx context.Context) ([]model.JenisRingkas, error) {
	rows, err := r.q.ListJenisBarangNonMedis(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]model.JenisRingkas, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.JenisRingkas{Kode: row.KdJenis, Nama: row.NmJenis.String, JumlahBarang: int(row.JumlahBarang)})
	}
	return items, nil
}

func (r *ImplBarangRepository) ListSatuan(ctx context.Context) ([]model.Satuan, error) {
	rows, err := r.q.ListSatuan(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]model.Satuan, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.Satuan{Kode: row.KodeSat, Nama: row.Satuan.String})
	}
	return items, nil
}

func (r *ImplBarangRepository) SatuanExists(ctx context.Context, kode string) (bool, error) {
	n, err := r.q.CountSatuan(ctx, kode)
	return n > 0, err
}

func (r *ImplBarangRepository) JenisExists(ctx context.Context, kode string) (bool, error) {
	n, err := r.q.CountJenisBarangNonMedis(ctx, kode)
	return n > 0, err
}

func (r *ImplBarangRepository) GetJenis(ctx context.Context, kode string) (model.Jenis, error) {
	row, err := r.q.GetJenisBarangNonMedis(ctx, kode)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Jenis{}, ErrNotFound
	}
	if err != nil {
		return model.Jenis{}, err
	}
	return model.Jenis{Kode: row.KdJenis, Nama: row.NmJenis.String}, nil
}

func (r *ImplBarangRepository) LastKodeNumber(ctx context.Context) (int64, error) {
	return r.q.LastKodeBarangNonMedis(ctx)
}

func (r *ImplBarangRepository) Create(ctx context.Context, w Write) error {
	return mapWriteError(r.q.CreateBarangNonMedis(ctx, simrs.CreateBarangNonMedisParams{
		KodeBrng: w.Kode, NamaBrng: w.Nama, KodeSat: w.KodeSatuan, Jenis: optionalString(w.KodeJenis), Stok: w.Stok, Harga: w.Harga,
	}))
}

func (r *ImplBarangRepository) Update(ctx context.Context, w Write) error {
	return mapWriteError(r.q.UpdateBarangNonMedis(ctx, simrs.UpdateBarangNonMedisParams{
		NamaBrng: w.Nama, KodeSat: w.KodeSatuan, Jenis: optionalString(w.KodeJenis), Stok: w.Stok, Harga: w.Harga, KodeBrng: w.Kode,
	}))
}

func (r *ImplBarangRepository) SetActive(ctx context.Context, kode string, active bool) error {
	status := simrs.IpsrsbarangStatus("0")
	if active {
		status = "1"
	}
	return mapWriteError(r.q.SetStatusBarangNonMedis(ctx, simrs.SetStatusBarangNonMedisParams{Status: status, KodeBrng: kode}))
}

// mapWriteError ubah error MySQL yang bisa dijelaskan ke klien menjadi error domain.
func mapWriteError(err error) error {
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		switch myErr.Number {
		case 1062:
			return ErrDuplicate
		case 1452:
			return ErrInvalidReference
		case 1792:
			return ErrReadOnly
		}
	}
	return err
}

func toBarang(row simrs.GetBarangNonMedisRow) model.Barang {
	b := model.Barang{
		Kode: row.KodeBrng, Nama: row.NamaBrng, Stok: row.Stok, Harga: row.Harga,
		Aktif:  row.Status == "1",
		Satuan: model.Satuan{Kode: row.KodeSat, Nama: row.Satuan.String},
	}
	if row.Jenis.Valid && row.Jenis.String != "" {
		b.Jenis = &model.Jenis{Kode: row.Jenis.String, Nama: row.NmJenis.String}
	}
	return b
}

// nullString parameter pola LIKE (selalu terisi).
func nullString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: true}
}

// optionalString "" disimpan sebagai NULL.
func optionalString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: v != ""}
}
