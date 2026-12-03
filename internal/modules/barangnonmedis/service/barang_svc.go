package service

import (
	"api-simrs/internal/modules/barangnonmedis/model"
	"api-simrs/internal/modules/barangnonmedis/repository"
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/response"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
)

const (
	defaultPerPage = 20
	maxPerPage     = 100
	maxCari        = 80 // panjang nama_brng

	kodePrefix     = "B"
	kodeDigits     = 5
	createAttempts = 3
)

// kode_brng varchar(15), kd_jenis char(5), kode_sat char(4).
var (
	kodePattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,15}$`)
	jenisPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,5}$`)
	satuanPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,4}$`)
	likeEscaper   = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
)

type ImplBarangService struct {
	repo repository.BarangRepository
}

var _ BarangService = (*ImplBarangService)(nil)

func NewBarangService(repo repository.BarangRepository) *ImplBarangService {
	return &ImplBarangService{repo: repo}
}

func (s *ImplBarangService) List(ctx context.Context, f model.Filter) (response.Paging, error) {
	f.Cari = strings.TrimSpace(f.Cari)
	if utf8.RuneCountInString(f.Cari) > maxCari {
		return response.Paging{}, exception.BadRequest("cari maksimal 80 karakter")
	}
	if f.Jenis != "" && !jenisPattern.MatchString(f.Jenis) {
		return response.Paging{}, exception.BadRequest("jenis tidak valid")
	}
	statusPola, err := statusPattern(f.Status)
	if err != nil {
		return response.Paging{}, err
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 {
		f.PerPage = defaultPerPage
	}
	if f.PerPage > maxPerPage {
		return response.Paging{}, exception.BadRequest("per_page maksimal 100")
	}

	q := repository.Query{
		Kode:       f.Cari, // kosong tidak cocok dengan kode mana pun; nama '%%' mencakup semua
		NamaPola:   "%" + likeEscaper.Replace(f.Cari) + "%",
		JenisPola:  "%",
		StatusPola: statusPola,
		Limit:      f.PerPage,
		Offset:     (f.Page - 1) * f.PerPage,
	}
	if f.Jenis != "" {
		q.JenisPola = likeEscaper.Replace(f.Jenis)
	}

	total, err := s.repo.Count(ctx, q)
	if err != nil {
		return response.Paging{}, exception.Internal(err)
	}
	items := []model.Barang{}
	if q.Offset < total {
		if items, err = s.repo.List(ctx, q); err != nil {
			return response.Paging{}, exception.Internal(err)
		}
	}
	return response.ToPaging(items, f.PerPage, f.Page, total), nil
}

func (s *ImplBarangService) Get(ctx context.Context, kode string) (model.Barang, error) {
	if !kodePattern.MatchString(kode) {
		return model.Barang{}, exception.BadRequest("kode barang tidak valid")
	}
	barang, err := s.repo.Get(ctx, kode)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Barang{}, exception.NotFound("barang tidak ditemukan")
	}
	if err != nil {
		return model.Barang{}, exception.Internal(err)
	}
	return barang, nil
}

func (s *ImplBarangService) ListJenis(ctx context.Context) ([]model.JenisRingkas, error) {
	items, err := s.repo.ListJenis(ctx)
	if err != nil {
		return nil, exception.Internal(err)
	}
	return items, nil
}

func (s *ImplBarangService) ListByJenis(ctx context.Context, kodeJenis string, f model.Filter) (model.BarangPerJenis, error) {
	if !jenisPattern.MatchString(kodeJenis) {
		return model.BarangPerJenis{}, exception.BadRequest("kode jenis tidak valid")
	}
	jenis, err := s.repo.GetJenis(ctx, kodeJenis)
	if errors.Is(err, repository.ErrNotFound) {
		return model.BarangPerJenis{}, exception.NotFound("jenis barang tidak ditemukan")
	}
	if err != nil {
		return model.BarangPerJenis{}, exception.Internal(err)
	}
	f.Jenis = kodeJenis
	page, err := s.List(ctx, f)
	if err != nil {
		return model.BarangPerJenis{}, err
	}
	return model.BarangPerJenis{Jenis: jenis, Items: page.Items, Meta: page.Meta}, nil
}

func (s *ImplBarangService) ListSatuan(ctx context.Context) ([]model.Satuan, error) {
	items, err := s.repo.ListSatuan(ctx)
	if err != nil {
		return nil, exception.Internal(err)
	}
	return items, nil
}

// Create kode dibuat otomatis seperti Khanza: B + 5 digit, lanjut dari nomor terbesar (B00001, B00002, ...).
// Bila bentrok dengan simpanan lain di saat yang sama (dari API atau aplikasi Khanza), nomor dihitung ulang.
func (s *ImplBarangService) Create(ctx context.Context, input model.BarangInput) (model.Barang, error) {
	if strings.TrimSpace(input.Kode) != "" {
		return model.Barang{}, exception.BadRequest("kode tidak perlu dikirim, dibuat otomatis (B00001, B00002, ...)")
	}
	w, err := s.validate(ctx, input)
	if err != nil {
		return model.Barang{}, err
	}

	for attempt := 0; attempt < createAttempts; attempt++ {
		last, err := s.repo.LastKodeNumber(ctx)
		if err != nil {
			return model.Barang{}, exception.Internal(err)
		}
		w.Kode = fmt.Sprintf("%s%0*d", kodePrefix, kodeDigits, last+1)

		err = s.repo.Create(ctx, w)
		if errors.Is(err, repository.ErrDuplicate) {
			continue
		}
		if err != nil {
			return model.Barang{}, writeError(err)
		}
		slog.InfoContext(ctx, "barang non-medis ditambah", "kode", w.Kode)
		return s.Get(ctx, w.Kode)
	}
	return model.Barang{}, exception.Conflict("gagal membuat kode barang karena simpanan bersamaan, coba lagi")
}

func (s *ImplBarangService) Update(ctx context.Context, kode string, input model.BarangInput) (model.Barang, error) {
	if _, err := s.activeBarang(ctx, kode); err != nil {
		return model.Barang{}, err
	}
	w, err := s.validate(ctx, input)
	if err != nil {
		return model.Barang{}, err
	}
	w.Kode = kode

	if err := s.repo.Update(ctx, w); err != nil {
		return model.Barang{}, writeError(err)
	}
	slog.InfoContext(ctx, "barang non-medis diubah", "kode", kode)
	return s.Get(ctx, kode)
}

func (s *ImplBarangService) Delete(ctx context.Context, kode string) (model.Barang, error) {
	if _, err := s.activeBarang(ctx, kode); err != nil {
		return model.Barang{}, err
	}
	if err := s.repo.SetActive(ctx, kode, false); err != nil {
		return model.Barang{}, writeError(err)
	}
	slog.InfoContext(ctx, "barang non-medis dihapus (status 0)", "kode", kode)
	return s.Get(ctx, kode)
}

func (s *ImplBarangService) Restore(ctx context.Context, kode string) (model.Barang, error) {
	barang, err := s.Get(ctx, kode)
	if err != nil {
		return model.Barang{}, err
	}
	if barang.Aktif {
		return model.Barang{}, exception.Conflict("barang tidak dalam keadaan dihapus")
	}
	if err := s.repo.SetActive(ctx, kode, true); err != nil {
		return model.Barang{}, writeError(err)
	}
	slog.InfoContext(ctx, "barang non-medis dipulihkan (status 1)", "kode", kode)
	return s.Get(ctx, kode)
}

// activeBarang barang harus ada dan belum dihapus.
func (s *ImplBarangService) activeBarang(ctx context.Context, kode string) (model.Barang, error) {
	barang, err := s.Get(ctx, kode)
	if err != nil {
		return model.Barang{}, err
	}
	if !barang.Aktif {
		return model.Barang{}, exception.Conflict("barang sudah dihapus; pulihkan dulu lewat POST /barang-nonmedis/" + kode + "/restore")
	}
	return barang, nil
}

// validate cek isian dan keberadaan satuan/jenis. Kode diisi pemanggil.
func (s *ImplBarangService) validate(ctx context.Context, input model.BarangInput) (repository.Write, error) {
	w := repository.Write{
		Nama:       strings.Join(strings.Fields(input.Nama), " "),
		KodeSatuan: strings.TrimSpace(input.KodeSatuan),
	}
	if input.KodeJenis != nil {
		w.KodeJenis = strings.TrimSpace(*input.KodeJenis)
	}

	n := utf8.RuneCountInString(w.Nama)
	if n == 0 || n > maxCari {
		return w, exception.BadRequest("nama wajib diisi, maksimal 80 karakter")
	}
	// Tabel Khanza memakai latin1: huruf di luar latin1 akan tersimpan sebagai '?'.
	for _, r := range w.Nama {
		if r > 0xFF || unicode.IsControl(r) {
			return w, exception.BadRequest("nama berisi karakter yang tidak didukung SIMRS")
		}
	}
	if !satuanPattern.MatchString(w.KodeSatuan) {
		return w, exception.BadRequest("kode_satuan wajib diisi, maksimal 4 karakter")
	}
	if w.KodeJenis != "" && !jenisPattern.MatchString(w.KodeJenis) {
		return w, exception.BadRequest("kode_jenis maksimal 5 karakter")
	}
	if input.Harga == nil || *input.Harga < 0 || math.IsInf(*input.Harga, 0) || math.IsNaN(*input.Harga) {
		return w, exception.BadRequest("harga wajib diisi, minimal 0")
	}
	w.Harga = *input.Harga
	if input.Stok == nil || *input.Stok < 0 || math.IsInf(*input.Stok, 0) || math.IsNaN(*input.Stok) {
		return w, exception.BadRequest("stok wajib diisi, minimal 0")
	}
	w.Stok = *input.Stok

	if ok, err := s.repo.SatuanExists(ctx, w.KodeSatuan); err != nil {
		return w, exception.Internal(err)
	} else if !ok {
		return w, exception.UnprocessableEntity("kode_satuan tidak ditemukan, lihat GET /barang-nonmedis/satuan")
	}
	if w.KodeJenis != "" {
		if ok, err := s.repo.JenisExists(ctx, w.KodeJenis); err != nil {
			return w, exception.Internal(err)
		} else if !ok {
			return w, exception.UnprocessableEntity("kode_jenis tidak ditemukan, lihat GET /barang-nonmedis/jenis")
		}
	}
	return w, nil
}

func writeError(err error) error {
	switch {
	case errors.Is(err, repository.ErrDuplicate):
		return exception.Conflict("kode barang sudah dipakai")
	case errors.Is(err, repository.ErrInvalidReference):
		return exception.UnprocessableEntity("kode_satuan atau kode_jenis tidak ditemukan")
	case errors.Is(err, repository.ErrReadOnly):
		return exception.New(fiber.StatusServiceUnavailable, "API sedang mode read-only")
	}
	return exception.Internal(err)
}

// statusPattern status '1' aktif, '0' sudah dihapus di Khanza. Default: aktif.
func statusPattern(status model.Status) (string, error) {
	switch status {
	case "", model.StatusAktif:
		return "1", nil
	case model.StatusNonaktif:
		return "0", nil
	case model.StatusSemua:
		return "%", nil
	}
	return "", exception.BadRequest("status harus aktif, nonaktif, atau semua")
}
