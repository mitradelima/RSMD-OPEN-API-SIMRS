package repository

import (
	"api-simrs/internal/shared/utils"
	"api-simrs/internal/simrs"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	// ErrDuplicateNumber nomor pengeluaran sudah dipakai (MySQL 1062).
	ErrDuplicateNumber = errors.New("nomor pengeluaran sudah dipakai")
	// ErrBusy deadlock / lock wait timeout (MySQL 1213, 1205): transaksi boleh diulang.
	ErrBusy = errors.New("data sedang dikunci transaksi lain")
)

// Barang baris ipsrsbarang yang sudah dikunci.
type StokBarang struct {
	Kode       string
	Nama       string
	KodeSatuan string
	Stok       float64
	Harga      float64
	Aktif      bool
}

type StokKeluarHeader struct {
	NoKeluar   string
	Tanggal    time.Time
	NIP        string
	Keterangan string
}

// Line satu barang yang dikeluarkan.
type StokKeluarLine struct {
	NoKeluar   string
	KodeBarang string
	KodeSatuan string
	Jumlah     float64
	Harga      float64
	Total      float64
	StokAwal   float64
	StokAkhir  float64
	NIP        string
}

// Query filter riwayat yang sudah disusun service.
type StokKeluarQuery struct {
	JenisPola string
	Dari      time.Time
	Sampai    time.Time
	Limit     int
	Offset    int
}

// Detail satu rincian pada riwayat.
type StokKeluarDetail struct {
	NoKeluar   string
	KodeBarang string
	Nama       string
	KodeSatuan string
	Jumlah     float64
	Harga      float64
	Total      float64
}

// Tx operasi di dalam satu transaksi database.
type StokKeluarTx interface {
	// LockBarang membaca dan mengunci baris barang sampai transaksi selesai.
	LockBarang(ctx context.Context, kode string) (StokBarang, error)
	// LastNumber nomor urut terbesar dari no_keluar yang cocok dengan pola LIKE.
	LastNumber(ctx context.Context, pattern string) (int64, error)
	CreateHeader(ctx context.Context, h StokKeluarHeader) error
	// CreateLine menyimpan rincian, mengubah stok barang, dan mencatat kartu stok.
	CreateLine(ctx context.Context, l StokKeluarLine) error
}

type StokKeluarRepository interface {
	// Transaction commit bila fn berhasil, rollback bila fn mengembalikan error.
	Transaction(ctx context.Context, fn func(StokKeluarTx) error) error

	Count(ctx context.Context, q StokKeluarQuery) (int, error)
	List(ctx context.Context, q StokKeluarQuery) ([]StokKeluarHeader, error)
	Details(ctx context.Context, noKeluar []string, jenisPola string) ([]StokKeluarDetail, error)
}

type ImplStokKeluarRepository struct {
	db     *sql.DB
	sqlLog *slog.Logger
}

var _ StokKeluarRepository = (*ImplStokKeluarRepository)(nil)

func NewStokKeluarRepository(db *sql.DB, sqlLog *slog.Logger) *ImplStokKeluarRepository {
	return &ImplStokKeluarRepository{db: db, sqlLog: sqlLog}
}

func (r *ImplStokKeluarRepository) Transaction(ctx context.Context, fn func(StokKeluarTx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback() }() // tidak berpengaruh setelah Commit

	if err := fn(&sqlTx{q: simrs.New(utils.NewSQLLogger(tx, "simrs", r.sqlLog))}); err != nil {
		return mapError(err)
	}
	return mapError(tx.Commit())
}

func (r *ImplStokKeluarRepository) queries() *simrs.Queries {
	return simrs.New(utils.NewSQLLogger(r.db, "simrs", r.sqlLog))
}

func (r *ImplStokKeluarRepository) Count(ctx context.Context, q StokKeluarQuery) (int, error) {
	n, err := r.queries().CountStokKeluar(ctx, simrs.CountStokKeluarParams{
		Dari: q.Dari, Sampai: q.Sampai, JenisPola: pattern(q.JenisPola),
	})
	return int(n), err
}

func (r *ImplStokKeluarRepository) List(ctx context.Context, q StokKeluarQuery) ([]StokKeluarHeader, error) {
	rows, err := r.queries().ListStokKeluar(ctx, simrs.ListStokKeluarParams{
		Dari: q.Dari, Sampai: q.Sampai, JenisPola: pattern(q.JenisPola), Limit: int32(q.Limit), Offset: int32(q.Offset),
	})
	if err != nil {
		return nil, err
	}
	items := make([]StokKeluarHeader, 0, len(rows))
	for _, row := range rows {
		items = append(items, StokKeluarHeader{NoKeluar: row.NoKeluar, Tanggal: row.Tanggal, NIP: row.Nip, Keterangan: row.Keterangan})
	}
	return items, nil
}

func (r *ImplStokKeluarRepository) Details(ctx context.Context, noKeluar []string, jenisPola string) ([]StokKeluarDetail, error) {
	if len(noKeluar) == 0 {
		return nil, nil
	}
	rows, err := r.queries().ListDetailStokKeluar(ctx, simrs.ListDetailStokKeluarParams{NoKeluar: noKeluar, JenisPola: pattern(jenisPola)})
	if err != nil {
		return nil, err
	}
	items := make([]StokKeluarDetail, 0, len(rows))
	for _, row := range rows {
		items = append(items, StokKeluarDetail{
			NoKeluar: row.NoKeluar, KodeBarang: row.KodeBrng, Nama: row.NamaBrng, KodeSatuan: row.KodeSat,
			Jumlah: row.Jumlah, Harga: row.Harga, Total: row.Total,
		})
	}
	return items, nil
}

func pattern(v string) sql.NullString {
	return sql.NullString{String: v, Valid: true}
}

type sqlTx struct {
	q *simrs.Queries
}

func (t *sqlTx) LockBarang(ctx context.Context, kode string) (StokBarang, error) {
	row, err := t.q.LockBarangNonMedis(ctx, kode)
	if errors.Is(err, sql.ErrNoRows) {
		return StokBarang{}, ErrNotFound
	}
	if err != nil {
		return StokBarang{}, mapError(err)
	}
	return StokBarang{
		Kode: row.KodeBrng, Nama: row.NamaBrng, KodeSatuan: row.KodeSat,
		Stok: row.Stok, Harga: row.Harga, Aktif: row.Status == "1",
	}, nil
}

func (t *sqlTx) LastNumber(ctx context.Context, pattern string) (int64, error) {
	n, err := t.q.LastNomorStokKeluar(ctx, pattern)
	return n, mapError(err)
}

func (t *sqlTx) CreateHeader(ctx context.Context, h StokKeluarHeader) error {
	return mapError(t.q.CreateStokKeluar(ctx, simrs.CreateStokKeluarParams{
		NoKeluar: h.NoKeluar, Tanggal: h.Tanggal, Nip: h.NIP, Keterangan: h.Keterangan,
	}))
}

func (t *sqlTx) CreateLine(ctx context.Context, l StokKeluarLine) error {
	if err := t.q.CreateDetailStokKeluar(ctx, simrs.CreateDetailStokKeluarParams{
		NoKeluar: l.NoKeluar, KodeBrng: l.KodeBarang, KodeSat: l.KodeSatuan,
		Jumlah: l.Jumlah, Harga: l.Harga, Total: l.Total,
	}); err != nil {
		return mapError(err)
	}
	if err := t.q.SetStokBarangNonMedis(ctx, simrs.SetStokBarangNonMedisParams{Stok: l.StokAkhir, KodeBrng: l.KodeBarang}); err != nil {
		return mapError(err)
	}
	return mapError(t.q.CreateRiwayatStokKeluar(ctx, simrs.CreateRiwayatStokKeluarParams{
		KodeBrng:  sql.NullString{String: l.KodeBarang, Valid: true},
		StokAwal:  sql.NullFloat64{Float64: l.StokAwal, Valid: true},
		Keluar:    sql.NullFloat64{Float64: l.Jumlah, Valid: true},
		StokAkhir: l.StokAkhir,
		Petugas:   sql.NullString{String: l.NIP, Valid: true},
	}))
}

// mapError ubah error MySQL yang perlu ditangani service; error lain diteruskan apa adanya.
func mapError(err error) error {
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		switch myErr.Number {
		case 1062:
			return ErrDuplicateNumber
		case 1205, 1213:
			return ErrBusy
		case 1792:
			return ErrReadOnly
		}
	}
	return err
}
