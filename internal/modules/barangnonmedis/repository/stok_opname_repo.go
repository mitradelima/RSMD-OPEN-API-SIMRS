package repository

import (
	"api-simrs/internal/shared/utils"
	"api-simrs/internal/simrs"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"
)

// ErrSudahOpname barang sudah punya opname pada tanggal itu (kunci kode_brng + tanggal).
var ErrSudahOpname = errors.New("barang sudah diopname pada tanggal ini")

// StokOpnameLine satu barang yang diopname.
type StokOpnameLine struct {
	KodeBarang  string
	Tanggal     time.Time
	Harga       float64
	Stok        int
	Real        int
	Selisih     int
	NilaiHilang float64
	Lebih       int
	NilaiLebih  float64
	Keterangan  string
	NIP         string
}

// StokOpnameRow satu baris riwayat.
type StokOpnameRow struct {
	StokOpnameLine
	Nama       string
	KodeSatuan string
}

// StokOpnameInfo satu opname beserta keadaan barangnya sekarang.
type StokOpnameInfo struct {
	StokOpnameRow
	StokSekarang float64
	Aktif        bool
	AdaSesudah   bool // ada opname barang ini pada tanggal yang lebih baru
}

// StokOpnameKoreksi perubahan satu opname. StokAwal/StokAkhir = stok barang sebelum dan sesudah
// koreksi; bila sama, stok dan kartu stok tidak disentuh.
type StokOpnameKoreksi struct {
	StokOpnameLine
	StokAwal  float64
	StokAkhir float64
}

// StokOpnameTx operasi di dalam satu transaksi database.
type StokOpnameTx interface {
	LockBarang(ctx context.Context, kode string) (StokBarang, error)
	// Create menyimpan opname, menyamakan stok barang dengan hasil fisik, dan mencatat kartu stok.
	Create(ctx context.Context, l StokOpnameLine) error
	// LockOpname membaca dan mengunci satu opname.
	LockOpname(ctx context.Context, kode string, tanggal time.Time) (StokOpnameLine, error)
	HasNewer(ctx context.Context, kode string, tanggal time.Time) (bool, error)
	// Update menyimpan koreksi opname, menyesuaikan stok barang, dan mencatat kartu stok.
	Update(ctx context.Context, k StokOpnameKoreksi) error
}

type StokOpnameRepository interface {
	// Transaction commit bila fn berhasil, rollback bila fn mengembalikan error.
	Transaction(ctx context.Context, fn func(StokOpnameTx) error) error

	Count(ctx context.Context, q StokKeluarQuery) (int, error)
	List(ctx context.Context, q StokKeluarQuery) ([]StokOpnameRow, error)
	Find(ctx context.Context, kode string, tanggal time.Time) (StokOpnameInfo, error)
}

type ImplStokOpnameRepository struct {
	db     *sql.DB
	sqlLog *slog.Logger
}

var _ StokOpnameRepository = (*ImplStokOpnameRepository)(nil)

func NewStokOpnameRepository(db *sql.DB, sqlLog *slog.Logger) *ImplStokOpnameRepository {
	return &ImplStokOpnameRepository{db: db, sqlLog: sqlLog}
}

func (r *ImplStokOpnameRepository) Transaction(ctx context.Context, fn func(StokOpnameTx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback() }() // tidak berpengaruh setelah Commit

	if err := fn(&opnameTx{sqlTx{q: simrs.New(utils.NewSQLLogger(tx, "simrs", r.sqlLog))}}); err != nil {
		return mapError(err)
	}
	return mapError(tx.Commit())
}

func (r *ImplStokOpnameRepository) queries() *simrs.Queries {
	return simrs.New(utils.NewSQLLogger(r.db, "simrs", r.sqlLog))
}

func (r *ImplStokOpnameRepository) Count(ctx context.Context, q StokKeluarQuery) (int, error) {
	n, err := r.queries().CountStokOpname(ctx, simrs.CountStokOpnameParams{
		Dari: q.Dari, Sampai: q.Sampai, JenisPola: pattern(q.JenisPola),
	})
	return int(n), err
}

func (r *ImplStokOpnameRepository) List(ctx context.Context, q StokKeluarQuery) ([]StokOpnameRow, error) {
	rows, err := r.queries().ListStokOpname(ctx, simrs.ListStokOpnameParams{
		Dari: q.Dari, Sampai: q.Sampai, JenisPola: pattern(q.JenisPola), Limit: int32(q.Limit), Offset: int32(q.Offset),
	})
	if err != nil {
		return nil, err
	}
	items := make([]StokOpnameRow, 0, len(rows))
	for _, row := range rows {
		items = append(items, StokOpnameRow{
			Nama: row.NamaBrng, KodeSatuan: row.KodeSat,
			StokOpnameLine: StokOpnameLine{
				KodeBarang: row.KodeBrng, Tanggal: row.Tanggal, Harga: row.HBeli.Float64,
				Stok: int(row.Stok), Real: int(row.Real), Selisih: int(row.Selisih), NilaiHilang: row.Nomihilang,
				Lebih: int(row.Lebih), NilaiLebih: row.Nomilebih, Keterangan: row.Keterangan,
			},
		})
	}
	return items, nil
}

func (r *ImplStokOpnameRepository) Find(ctx context.Context, kode string, tanggal time.Time) (StokOpnameInfo, error) {
	row, err := r.queries().GetStokOpname(ctx, simrs.GetStokOpnameParams{KodeBrng: kode, Tanggal: tanggal})
	if errors.Is(err, sql.ErrNoRows) {
		return StokOpnameInfo{}, ErrNotFound
	}
	if err != nil {
		return StokOpnameInfo{}, err
	}
	return StokOpnameInfo{
		StokSekarang: row.StokSekarang, Aktif: row.Status == "1", AdaSesudah: row.Sesudah > 0,
		StokOpnameRow: StokOpnameRow{
			Nama: row.NamaBrng, KodeSatuan: row.KodeSat,
			StokOpnameLine: StokOpnameLine{
				KodeBarang: row.KodeBrng, Tanggal: row.Tanggal, Harga: row.HBeli.Float64,
				Stok: int(row.Stok), Real: int(row.Real), Selisih: int(row.Selisih), NilaiHilang: row.Nomihilang,
				Lebih: int(row.Lebih), NilaiLebih: row.Nomilebih, Keterangan: row.Keterangan,
			},
		},
	}, nil
}

type opnameTx struct {
	sqlTx // LockBarang sama dengan stok keluar
}

func (t *opnameTx) Create(ctx context.Context, l StokOpnameLine) error {
	err := mapError(t.q.CreateStokOpname(ctx, simrs.CreateStokOpnameParams{
		KodeBrng: l.KodeBarang, HBeli: sql.NullFloat64{Float64: l.Harga, Valid: true}, Tanggal: l.Tanggal,
		Stok: int32(l.Stok), Real: int32(l.Real), Selisih: int32(l.Selisih), Nomihilang: l.NilaiHilang,
		Lebih: int32(l.Lebih), Nomilebih: l.NilaiLebih, Keterangan: l.Keterangan,
	}))
	if errors.Is(err, ErrDuplicateNumber) {
		return ErrSudahOpname
	}
	if err != nil {
		return err
	}
	if err := t.q.SetStokBarangNonMedis(ctx, simrs.SetStokBarangNonMedisParams{Stok: float64(l.Real), KodeBrng: l.KodeBarang}); err != nil {
		return mapError(err)
	}
	return mapError(t.q.CreateRiwayatOpname(ctx, simrs.CreateRiwayatOpnameParams{
		KodeBrng:  sql.NullString{String: l.KodeBarang, Valid: true},
		StokAwal:  sql.NullFloat64{Float64: float64(l.Stok), Valid: true},
		Masuk:     sql.NullFloat64{Float64: float64(l.Lebih), Valid: true},
		Keluar:    sql.NullFloat64{Float64: float64(l.Selisih), Valid: true},
		StokAkhir: float64(l.Real),
		Petugas:   sql.NullString{String: l.NIP, Valid: true},
	}))
}

func (t *opnameTx) LockOpname(ctx context.Context, kode string, tanggal time.Time) (StokOpnameLine, error) {
	row, err := t.q.LockStokOpname(ctx, simrs.LockStokOpnameParams{KodeBrng: kode, Tanggal: tanggal})
	if errors.Is(err, sql.ErrNoRows) {
		return StokOpnameLine{}, ErrNotFound
	}
	if err != nil {
		return StokOpnameLine{}, mapError(err)
	}
	return StokOpnameLine{
		KodeBarang: row.KodeBrng, Tanggal: row.Tanggal, Harga: row.HBeli.Float64,
		Stok: int(row.Stok), Real: int(row.Real), Selisih: int(row.Selisih), NilaiHilang: row.Nomihilang,
		Lebih: int(row.Lebih), NilaiLebih: row.Nomilebih, Keterangan: row.Keterangan,
	}, nil
}

func (t *opnameTx) HasNewer(ctx context.Context, kode string, tanggal time.Time) (bool, error) {
	n, err := t.q.CountStokOpnameSesudah(ctx, simrs.CountStokOpnameSesudahParams{KodeBrng: kode, Tanggal: tanggal})
	return n > 0, mapError(err)
}

func (t *opnameTx) Update(ctx context.Context, k StokOpnameKoreksi) error {
	if err := t.q.UpdateStokOpname(ctx, simrs.UpdateStokOpnameParams{
		Real: int32(k.Real), Selisih: int32(k.Selisih), Nomihilang: k.NilaiHilang, Lebih: int32(k.Lebih),
		Nomilebih: k.NilaiLebih, Keterangan: k.Keterangan, KodeBrng: k.KodeBarang, Tanggal: k.Tanggal,
	}); err != nil {
		return mapError(err)
	}
	if k.StokAwal == k.StokAkhir {
		return nil
	}
	if err := t.q.SetStokBarangNonMedis(ctx, simrs.SetStokBarangNonMedisParams{Stok: k.StokAkhir, KodeBrng: k.KodeBarang}); err != nil {
		return mapError(err)
	}
	return mapError(t.q.CreateRiwayatOpname(ctx, simrs.CreateRiwayatOpnameParams{
		KodeBrng:  sql.NullString{String: k.KodeBarang, Valid: true},
		StokAwal:  sql.NullFloat64{Float64: k.StokAwal, Valid: true},
		Masuk:     sql.NullFloat64{Float64: max(k.StokAkhir-k.StokAwal, 0), Valid: true},
		Keluar:    sql.NullFloat64{Float64: max(k.StokAwal-k.StokAkhir, 0), Valid: true},
		StokAkhir: k.StokAkhir,
		Petugas:   sql.NullString{String: k.NIP, Valid: true},
	}))
}
