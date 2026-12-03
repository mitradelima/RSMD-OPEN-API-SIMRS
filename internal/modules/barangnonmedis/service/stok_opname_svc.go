package service

import (
	"api-simrs/internal/modules/barangnonmedis/model"
	"api-simrs/internal/modules/barangnonmedis/repository"
	pegawaiclient "api-simrs/internal/modules/pegawai/client"
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/response"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
)

const (
	maxKeteranganOpname = 60 // ipsrsopname.keterangan varchar(60)
	maxReal             = 1_000_000_000
)

type StokOpnameService interface {
	// Create menyimpan opname hari ini dan menyamakan stok dengan hasil fisik, dalam satu transaksi.
	Create(ctx context.Context, input model.StokOpnameInput) (model.StokOpnameResult, error)
	// List riwayat opname, terbaru di atas (termasuk yang dicatat di Khanza).
	List(ctx context.Context, filter model.StokOpnameFilter) (response.Paging, error)
	Get(ctx context.Context, kode, tanggal string) (model.StokOpnameDetail, error)
	// Update mengoreksi satu opname; stok barang digeser sebesar perubahan hasil fisik, sehingga
	// transaksi sesudah opname tetap terhitung. Hanya opname terakhir sebuah barang yang bisa dikoreksi.
	Update(ctx context.Context, kode, tanggal string, input model.StokOpnameKoreksiInput) (model.StokOpnameDetail, error)
}

type ImplStokOpnameService struct {
	repo    repository.StokOpnameRepository
	pegawai pegawaiclient.PegawaiClient
	now     func() time.Time
}

var _ StokOpnameService = (*ImplStokOpnameService)(nil)

func NewStokOpnameService(repo repository.StokOpnameRepository, pegawai pegawaiclient.PegawaiClient) *ImplStokOpnameService {
	return &ImplStokOpnameService{repo: repo, pegawai: pegawai, now: time.Now}
}

type opnameRequest struct {
	nip        string
	keterangan string
	tanggal    time.Time
	items      []opnameItem
}

type opnameItem struct {
	kode       string
	real       int
	stokSistem int
}

// Create diulang bila terjadi deadlock; setiap ulangan adalah transaksi baru.
func (s *ImplStokOpnameService) Create(ctx context.Context, input model.StokOpnameInput) (model.StokOpnameResult, error) {
	var none model.StokOpnameResult
	req, err := s.validate(input)
	if err != nil {
		return none, err
	}
	petugas, err := officer(ctx, s.pegawai, req.nip)
	if err != nil {
		return none, err
	}
	req.nip = petugas.NIP // penulisan NIP mengikuti SIMRS

	var items []model.StokOpname
	err = s.transaction(ctx, func(tx repository.StokOpnameTx) error {
		var err error
		items, err = count(ctx, tx, req)
		return err
	})
	if err != nil {
		return none, err
	}
	slog.InfoContext(ctx, "stock opname non-medis dicatat", "jumlah_barang", len(items))
	return model.StokOpnameResult{Tanggal: req.tanggal.Format(dateLayout), NIP: req.nip, Petugas: petugas.Nama, Items: items}, nil
}

// transaction diulang bila terjadi deadlock; error dikembalikan sebagai AppError.
func (s *ImplStokOpnameService) transaction(ctx context.Context, fn func(repository.StokOpnameTx) error) error {
	for attempt := 1; ; attempt++ {
		err := s.repo.Transaction(ctx, fn)
		if err == nil {
			return nil
		}
		busy := errors.Is(err, repository.ErrBusy)
		if busy && attempt < attempts {
			continue
		}
		var appErr *exception.AppError
		switch {
		case errors.As(err, &appErr):
			return err
		case busy:
			return exception.Conflict("data sedang dipakai transaksi lain, coba lagi")
		case errors.Is(err, repository.ErrReadOnly):
			return exception.New(fiber.StatusServiceUnavailable, "API sedang mode read-only")
		}
		return exception.Internal(err)
	}
}

func (s *ImplStokOpnameService) Get(ctx context.Context, kode, tanggal string) (model.StokOpnameDetail, error) {
	var none model.StokOpnameDetail
	date, err := opnameKey(kode, tanggal)
	if err != nil {
		return none, err
	}
	info, err := s.repo.Find(ctx, kode, date)
	if errors.Is(err, repository.ErrNotFound) {
		return none, exception.NotFound("opname tidak ditemukan")
	}
	if err != nil {
		return none, exception.Internal(err)
	}
	detail := model.StokOpnameDetail{StokOpname: toOpname(info.StokOpnameRow), StokSekarang: info.StokSekarang}
	switch {
	case !info.Aktif:
		detail.Alasan = "barang " + info.KodeBarang + " sudah dihapus"
	case info.AdaSesudah:
		detail.Alasan = adaOpnameBaru
	default:
		detail.BisaDiubah = true
	}
	return detail, nil
}

const adaOpnameBaru = "sudah ada opname yang lebih baru untuk barang ini, koreksi opname terbaru"

func (s *ImplStokOpnameService) Update(ctx context.Context, kode, tanggal string, input model.StokOpnameKoreksiInput) (model.StokOpnameDetail, error) {
	var none model.StokOpnameDetail
	date, err := opnameKey(kode, tanggal)
	if err != nil {
		return none, err
	}
	nip := strings.TrimSpace(input.NIP)
	if !nipPattern.MatchString(nip) {
		return none, exception.BadRequest("nip wajib diisi, maksimal 20 karakter")
	}
	keterangan, err := keteranganOpname(input.Keterangan)
	if err != nil {
		return none, err
	}
	if input.Real == nil || *input.Real < 0 || *input.Real > maxReal {
		return none, exception.BadRequest("real wajib diisi, bilangan bulat 0 atau lebih")
	}
	if input.RealLama == nil {
		return none, exception.BadRequest("real_lama wajib diisi")
	}
	petugas, err := officer(ctx, s.pegawai, nip)
	if err != nil {
		return none, err
	}

	var delta int
	err = s.transaction(ctx, func(tx repository.StokOpnameTx) error {
		// Barang dikunci lebih dulu, sama seperti saat mencatat, supaya urutan kunci seragam.
		b, err := tx.LockBarang(ctx, kode)
		if errors.Is(err, repository.ErrNotFound) {
			return exception.NotFound("opname tidak ditemukan")
		}
		if err != nil {
			return err
		}
		if !b.Aktif {
			return exception.UnprocessableEntity("barang " + b.Kode + " sudah dihapus")
		}
		line, err := tx.LockOpname(ctx, kode, date)
		if errors.Is(err, repository.ErrNotFound) {
			return exception.NotFound("opname tidak ditemukan")
		}
		if err != nil {
			return err
		}
		if line.Real != *input.RealLama {
			return exception.Conflict(fmt.Sprintf("opname sudah diubah (hasil fisik sekarang %d), muat ulang lalu periksa lagi", line.Real))
		}
		newer, err := tx.HasNewer(ctx, kode, date)
		if err != nil {
			return err
		}
		if newer {
			return exception.Conflict(adaOpnameBaru)
		}

		delta = *input.Real - line.Real
		stok := b.Stok + float64(delta)
		if delta != 0 && stok < 0 {
			return exception.Conflict(fmt.Sprintf("stok %s tinggal %g, koreksi ini membuatnya minus", b.Kode, b.Stok))
		}
		line.Real, line.Keterangan, line.NIP = *input.Real, keterangan, petugas.NIP
		line.Selisih, line.Lebih = max(line.Stok-line.Real, 0), max(line.Real-line.Stok, 0)
		line.NilaiHilang = float64(line.Selisih) * line.Harga
		line.NilaiLebih = float64(line.Lebih) * line.Harga
		return tx.Update(ctx, repository.StokOpnameKoreksi{StokOpnameLine: line, StokAwal: b.Stok, StokAkhir: stok})
	})
	if err != nil {
		return none, err
	}
	slog.InfoContext(ctx, "stock opname non-medis dikoreksi", "kode_barang", kode, "tanggal", tanggal, "selisih_stok", delta)
	return s.Get(ctx, kode, tanggal)
}

func opnameKey(kode, tanggal string) (time.Time, error) {
	if !kodePattern.MatchString(kode) {
		return time.Time{}, exception.BadRequest("kode_barang tidak valid")
	}
	date, err := time.ParseInLocation(dateLayout, tanggal, time.Local)
	if err != nil {
		return date, exception.BadRequest("tanggal harus berformat YYYY-MM-DD")
	}
	return date, nil
}

func keteranganOpname(v string) (string, error) {
	v = strings.Join(strings.Fields(v), " ")
	if n := utf8.RuneCountInString(v); n == 0 || n > maxKeteranganOpname {
		return v, exception.BadRequest("keterangan wajib diisi, maksimal 60 karakter")
	}
	// Tabel Khanza memakai latin1: huruf di luar latin1 akan tersimpan sebagai '?'.
	for _, r := range v {
		if r > 0xFF || unicode.IsControl(r) {
			return v, exception.BadRequest("keterangan berisi karakter yang tidak didukung SIMRS")
		}
	}
	return v, nil
}

func count(ctx context.Context, tx repository.StokOpnameTx, req opnameRequest) ([]model.StokOpname, error) {
	result := make([]model.StokOpname, 0, len(req.items))
	// req.items sudah urut kode, jadi urutan penguncian selalu sama (mengurangi deadlock).
	for _, item := range req.items {
		b, err := tx.LockBarang(ctx, item.kode)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, exception.UnprocessableEntity("barang " + item.kode + " tidak ditemukan")
		}
		if err != nil {
			return nil, err
		}
		if !b.Aktif {
			return nil, exception.UnprocessableEntity("barang " + item.kode + " sudah dihapus")
		}
		// ipsrsopname hanya menyimpan bilangan bulat.
		if b.Stok != math.Trunc(b.Stok) || math.Abs(b.Stok) > maxReal {
			return nil, exception.UnprocessableEntity(fmt.Sprintf("stok %s tidak bulat (%g), opname barang ini lewat Khanza", item.kode, b.Stok))
		}
		stok := int(b.Stok)
		if stok != item.stokSistem {
			return nil, exception.Conflict(fmt.Sprintf("stok %s sudah berubah (sekarang %d), muat ulang lalu periksa lagi", item.kode, stok))
		}

		line := repository.StokOpnameLine{
			KodeBarang: b.Kode, Tanggal: req.tanggal, Harga: b.Harga, Stok: stok, Real: item.real,
			Selisih: max(stok-item.real, 0), Lebih: max(item.real-stok, 0), Keterangan: req.keterangan, NIP: req.nip,
		}
		line.NilaiHilang = float64(line.Selisih) * b.Harga
		line.NilaiLebih = float64(line.Lebih) * b.Harga
		if err := tx.Create(ctx, line); err != nil {
			if errors.Is(err, repository.ErrSudahOpname) {
				return nil, exception.Conflict("barang " + item.kode + " sudah diopname hari ini")
			}
			return nil, err
		}
		result = append(result, toOpname(repository.StokOpnameRow{StokOpnameLine: line, Nama: b.Nama, KodeSatuan: b.KodeSatuan}))
	}
	return result, nil
}

func (s *ImplStokOpnameService) List(ctx context.Context, f model.StokOpnameFilter) (response.Paging, error) {
	var none response.Paging
	q, filter, err := historyQuery(model.StokKeluarFilter(f))
	if err != nil {
		return none, err
	}
	total, err := s.repo.Count(ctx, q)
	if err != nil {
		return none, exception.Internal(err)
	}
	items := []model.StokOpname{}
	if q.Offset < total {
		rows, err := s.repo.List(ctx, q)
		if err != nil {
			return none, exception.Internal(err)
		}
		for _, row := range rows {
			items = append(items, toOpname(row))
		}
	}
	return response.ToPaging(items, filter.PerPage, filter.Page, total), nil
}

func toOpname(r repository.StokOpnameRow) model.StokOpname {
	return model.StokOpname{
		KodeBarang: r.KodeBarang, Nama: r.Nama, KodeSatuan: r.KodeSatuan, Tanggal: r.Tanggal.Format(dateLayout),
		Harga: r.Harga, Stok: r.Stok, Real: r.Real, Selisih: r.Selisih, NilaiHilang: r.NilaiHilang,
		Lebih: r.Lebih, NilaiLebih: r.NilaiLebih, Keterangan: r.Keterangan,
	}
}

func (s *ImplStokOpnameService) validate(input model.StokOpnameInput) (opnameRequest, error) {
	now := s.now()
	req := opnameRequest{
		nip:     strings.TrimSpace(input.NIP),
		tanggal: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local),
	}
	if !nipPattern.MatchString(req.nip) {
		return req, exception.BadRequest("nip wajib diisi, maksimal 20 karakter")
	}
	var err error
	if req.keterangan, err = keteranganOpname(input.Keterangan); err != nil {
		return req, err
	}
	if len(input.Items) == 0 || len(input.Items) > maxItems {
		return req, exception.BadRequest("items wajib diisi, 1 sampai 50 barang")
	}
	seen := make(map[string]bool, len(input.Items))
	for _, item := range input.Items {
		kode := strings.TrimSpace(item.KodeBarang)
		if !kodePattern.MatchString(kode) {
			return req, exception.BadRequest("kode_barang tidak valid")
		}
		if seen[strings.ToUpper(kode)] {
			return req, exception.BadRequest("barang " + kode + " ditulis lebih dari sekali")
		}
		seen[strings.ToUpper(kode)] = true
		if item.Real == nil || *item.Real < 0 || *item.Real > maxReal {
			return req, exception.BadRequest("real " + kode + " wajib diisi, bilangan bulat 0 atau lebih")
		}
		if item.StokSistem == nil {
			return req, exception.BadRequest("stok_sistem " + kode + " wajib diisi")
		}
		req.items = append(req.items, opnameItem{kode: kode, real: *item.Real, stokSistem: *item.StokSistem})
	}
	slices.SortFunc(req.items, func(a, b opnameItem) int { return strings.Compare(a.kode, b.kode) })
	return req, nil
}
