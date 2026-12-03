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
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
)

const (
	nomorPrefix   = "SKNM" // SKNM + yymmdd + 3 digit, mis. SKNM240930001
	nomorMax      = 999
	maxItems      = 50
	maxKeterangan = 150
	maxJumlah     = 1e9
	attempts      = 3
	dateLayout    = "2006-01-02"
)

// nip varchar(20) (boleh berisi titik, garis, atau spasi di tengah), kode_brng varchar(15).
var (
	nipPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]([A-Za-z0-9._/ -]{0,18}[A-Za-z0-9._/-])?$`)
)

type StokKeluarService interface {
	// Create mencatat stok keluar dan mengurangi stok, semuanya dalam satu transaksi.
	Create(ctx context.Context, input model.StokKeluarInput) (model.StokKeluar, error)
	// List riwayat pengeluaran, terbaru di atas (termasuk yang dicatat di Khanza).
	List(ctx context.Context, filter model.StokKeluarFilter) (response.Paging, error)
}

type ImplStokKeluarService struct {
	repo    repository.StokKeluarRepository
	pegawai pegawaiclient.PegawaiClient
	now     func() time.Time
	// mu mengantrekan transaksi dari API ini supaya tidak saling berebut nomor SKNM.
	mu sync.Mutex
}

var _ StokKeluarService = (*ImplStokKeluarService)(nil)

func NewStokKeluarService(repo repository.StokKeluarRepository, pegawai pegawaiclient.PegawaiClient) *ImplStokKeluarService {
	return &ImplStokKeluarService{repo: repo, pegawai: pegawai, now: time.Now}
}

type request struct {
	nip        string
	tanggal    time.Time
	keterangan string
	items      []requestItem
}

type requestItem struct {
	kode   string
	jumlah float64
}

// Create diulang bila nomor bentrok dengan simpanan lain di saat yang sama (API atau aplikasi
// Khanza) atau terjadi deadlock; setiap ulangan adalah transaksi baru.
func (s *ImplStokKeluarService) Create(ctx context.Context, input model.StokKeluarInput) (model.StokKeluar, error) {
	req, err := s.validate(input)
	if err != nil {
		return model.StokKeluar{}, err
	}

	petugas, err := officer(ctx, s.pegawai, req.nip)
	if err != nil {
		return model.StokKeluar{}, err
	}
	req.nip = petugas.NIP // penulisan NIP mengikuti SIMRS

	for attempt := 1; ; attempt++ {
		var result model.StokKeluar
		err := s.transaction(ctx, func(tx repository.StokKeluarTx) error {
			var err error
			result, err = record(ctx, tx, req)
			return err
		})
		if err == nil {
			result.Petugas = petugas.Nama
			slog.InfoContext(ctx, "stok keluar non-medis dicatat", "no_keluar", result.NoKeluar, "jumlah_barang", len(result.Items))
			return result, nil
		}
		retryable := errors.Is(err, repository.ErrDuplicateNumber) || errors.Is(err, repository.ErrBusy)
		if retryable && attempt < attempts {
			continue
		}
		var appErr *exception.AppError
		switch {
		case errors.As(err, &appErr):
			return model.StokKeluar{}, err
		case retryable:
			return model.StokKeluar{}, exception.Conflict("data sedang dipakai transaksi lain, coba lagi")
		case errors.Is(err, repository.ErrReadOnly):
			return model.StokKeluar{}, exception.New(fiber.StatusServiceUnavailable, "API sedang mode read-only")
		}
		return model.StokKeluar{}, exception.Internal(err)
	}
}

// officer NIP harus pegawai yang masih bekerja dan terdaftar sebagai petugas.
func officer(ctx context.Context, pegawai pegawaiclient.PegawaiClient, nip string) (pegawaiclient.Pegawai, error) {
	p, found, err := pegawai.FindByNIP(ctx, nip)
	switch {
	case err != nil:
		return p, exception.Internal(err)
	case !found:
		return p, exception.UnprocessableEntity("nip tidak ditemukan di data pegawai SIMRS")
	case !p.Aktif:
		return p, exception.UnprocessableEntity("nip milik pegawai yang sudah keluar")
	case !p.Petugas:
		return p, exception.UnprocessableEntity("nip belum terdaftar sebagai petugas aktif di SIMRS")
	}
	return p, nil
}

func (s *ImplStokKeluarService) List(ctx context.Context, f model.StokKeluarFilter) (response.Paging, error) {
	var none response.Paging
	q, f, err := historyQuery(f)
	if err != nil {
		return none, err
	}

	total, err := s.repo.Count(ctx, q)
	if err != nil {
		return none, exception.Internal(err)
	}
	items := []model.StokKeluar{}
	if q.Offset < total {
		if items, err = s.history(ctx, q); err != nil {
			return none, exception.Internal(err)
		}
	}
	return response.ToPaging(items, f.PerPage, f.Page, total), nil
}

// historyQuery menyusun filter riwayat transaksi (dipakai stok keluar dan opname); f dikembalikan
// dengan page dan per_page yang sudah diisi.
func historyQuery(f model.StokKeluarFilter) (repository.StokKeluarQuery, model.StokKeluarFilter, error) {
	q := repository.StokKeluarQuery{
		JenisPola: "%",
		Dari:      time.Date(1000, 1, 1, 0, 0, 0, 0, time.Local),
		Sampai:    time.Date(9999, 12, 31, 0, 0, 0, 0, time.Local),
	}
	if f.Jenis != "" {
		if !jenisPattern.MatchString(f.Jenis) {
			return q, f, exception.BadRequest("jenis tidak valid")
		}
		q.JenisPola = likeEscaper.Replace(f.Jenis)
	}
	for _, d := range []struct {
		value string
		into  *time.Time
	}{{f.Dari, &q.Dari}, {f.Sampai, &q.Sampai}} {
		if d.value == "" {
			continue
		}
		date, err := time.ParseInLocation(dateLayout, d.value, time.Local)
		if err != nil {
			return q, f, exception.BadRequest("dari dan sampai harus berformat YYYY-MM-DD")
		}
		*d.into = date
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 {
		f.PerPage = defaultPerPage
	}
	if f.PerPage > maxPerPage {
		return q, f, exception.BadRequest("per_page maksimal 100")
	}
	q.Limit, q.Offset = f.PerPage, (f.Page-1)*f.PerPage
	return q, f, nil
}

func (s *ImplStokKeluarService) history(ctx context.Context, q repository.StokKeluarQuery) ([]model.StokKeluar, error) {
	headers, err := s.repo.List(ctx, q)
	if err != nil {
		return nil, err
	}
	numbers := make([]string, len(headers))
	nips := make([]string, len(headers))
	for i, h := range headers {
		numbers[i], nips[i] = h.NoKeluar, h.NIP
	}
	details, err := s.repo.Details(ctx, numbers, q.JenisPola)
	if err != nil {
		return nil, err
	}
	slices.Sort(nips)
	names, err := s.pegawai.Names(ctx, slices.Compact(nips))
	if err != nil {
		return nil, err
	}

	items := make([]model.StokKeluar, len(headers))
	index := make(map[string]int, len(headers))
	for i, h := range headers {
		index[h.NoKeluar] = i
		items[i] = model.StokKeluar{
			NoKeluar: h.NoKeluar, Tanggal: h.Tanggal.Format(dateLayout), NIP: h.NIP, Petugas: names[h.NIP],
			Keterangan: h.Keterangan, Items: []model.StokKeluarItem{},
		}
	}
	for _, d := range details {
		i, ok := index[d.NoKeluar]
		if !ok {
			continue
		}
		items[i].Items = append(items[i].Items, model.StokKeluarItem{
			KodeBarang: d.KodeBarang, Nama: d.Nama, KodeSatuan: d.KodeSatuan,
			Jumlah: d.Jumlah, Harga: d.Harga, Total: d.Total,
		})
		items[i].Total += d.Total
	}
	return items, nil
}

func (s *ImplStokKeluarService) transaction(ctx context.Context, fn func(repository.StokKeluarTx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.Transaction(ctx, fn)
}

func record(ctx context.Context, tx repository.StokKeluarTx, req request) (model.StokKeluar, error) {
	var none model.StokKeluar

	// req.items sudah urut kode, jadi urutan penguncian selalu sama (mengurangi deadlock).
	barang := make([]repository.StokBarang, len(req.items))
	for i, item := range req.items {
		b, err := tx.LockBarang(ctx, item.kode)
		if errors.Is(err, repository.ErrNotFound) {
			return none, exception.UnprocessableEntity("barang " + item.kode + " tidak ditemukan")
		}
		if err != nil {
			return none, err
		}
		if !b.Aktif {
			return none, exception.UnprocessableEntity("barang " + item.kode + " sudah dihapus")
		}
		if b.Stok < item.jumlah {
			return none, exception.Conflict(fmt.Sprintf("stok %s tidak cukup (tersedia %g)", item.kode, b.Stok))
		}
		barang[i] = b
	}

	prefix := nomorPrefix + req.tanggal.Format("060102")
	last, err := tx.LastNumber(ctx, prefix+"___")
	if err != nil {
		return none, err
	}
	if last >= nomorMax {
		return none, exception.Conflict("nomor stok keluar untuk tanggal ini sudah habis (999)")
	}
	noKeluar := fmt.Sprintf("%s%03d", prefix, last+1)

	if err := tx.CreateHeader(ctx, repository.StokKeluarHeader{
		NoKeluar: noKeluar, Tanggal: req.tanggal, NIP: req.nip, Keterangan: req.keterangan,
	}); err != nil {
		return none, err
	}

	result := model.StokKeluar{
		NoKeluar: noKeluar, Tanggal: req.tanggal.Format(dateLayout), NIP: req.nip, Keterangan: req.keterangan,
		Items: make([]model.StokKeluarItem, 0, len(req.items)),
	}
	for i, item := range req.items {
		b := barang[i]
		line := repository.StokKeluarLine{
			NoKeluar: noKeluar, KodeBarang: b.Kode, KodeSatuan: b.KodeSatuan, NIP: req.nip,
			Jumlah: item.jumlah, Harga: b.Harga, Total: item.jumlah * b.Harga,
			StokAwal: b.Stok, StokAkhir: b.Stok - item.jumlah,
		}
		if err := tx.CreateLine(ctx, line); err != nil {
			return none, err
		}
		result.Items = append(result.Items, model.StokKeluarItem{
			KodeBarang: b.Kode, Nama: b.Nama, KodeSatuan: b.KodeSatuan,
			Jumlah: line.Jumlah, Harga: line.Harga, Total: line.Total, StokAkhir: &line.StokAkhir,
		})
		result.Total += line.Total
	}
	return result, nil
}

func (s *ImplStokKeluarService) validate(input model.StokKeluarInput) (request, error) {
	req := request{
		nip:        strings.TrimSpace(input.NIP),
		keterangan: strings.Join(strings.Fields(input.Keterangan), " "),
	}
	if !nipPattern.MatchString(req.nip) {
		return req, exception.BadRequest("nip wajib diisi, maksimal 20 karakter")
	}

	n := utf8.RuneCountInString(req.keterangan)
	if n == 0 || n > maxKeterangan {
		return req, exception.BadRequest("keterangan wajib diisi, maksimal 150 karakter")
	}
	// Tabel Khanza memakai latin1: huruf di luar latin1 akan tersimpan sebagai '?'.
	for _, r := range req.keterangan {
		if r > 0xFF || unicode.IsControl(r) {
			return req, exception.BadRequest("keterangan berisi karakter yang tidak didukung SIMRS")
		}
	}

	now := s.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	req.tanggal = today
	if value := strings.TrimSpace(input.Tanggal); value != "" {
		date, err := time.ParseInLocation(dateLayout, value, time.Local)
		if err != nil {
			return req, exception.BadRequest("tanggal harus berformat YYYY-MM-DD")
		}
		if date.After(today) {
			return req, exception.BadRequest("tanggal tidak boleh melewati hari ini")
		}
		req.tanggal = date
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
		// Kode di SIMRS tidak membedakan huruf besar/kecil.
		if seen[strings.ToUpper(kode)] {
			return req, exception.BadRequest("barang " + kode + " ditulis lebih dari sekali, gabungkan jumlahnya")
		}
		seen[strings.ToUpper(kode)] = true
		if item.Jumlah == nil || !(*item.Jumlah > 0) || *item.Jumlah > maxJumlah || math.IsNaN(*item.Jumlah) {
			return req, exception.BadRequest("jumlah " + kode + " wajib diisi, lebih dari 0")
		}
		req.items = append(req.items, requestItem{kode: kode, jumlah: *item.Jumlah})
	}
	slices.SortFunc(req.items, func(a, b requestItem) int { return strings.Compare(a.kode, b.kode) })
	return req, nil
}
