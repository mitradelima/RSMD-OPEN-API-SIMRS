package service

import (
	"api-simrs/internal/modules/pegawai/model"
	"api-simrs/internal/modules/pegawai/repository"
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/response"
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	defaultPerPage = 20
	maxPerPage     = 100
	maxCari        = 50 // panjang pegawai.nama
)

// pegawai.nik varchar(20), boleh berisi titik, garis, atau spasi di tengah.
var (
	nipPattern  = regexp.MustCompile(`^[A-Za-z0-9._/-]([A-Za-z0-9._/ -]{0,18}[A-Za-z0-9._/-])?$`)
	likeEscaper = strings.NewReplacer(`\`, `\`, `%`, `\%`, `_`, `\_`)
)

type PegawaiService interface {
	List(ctx context.Context, filter model.Filter) (response.Paging, error)
	Get(ctx context.Context, nip string) (model.Pegawai, error)
}

type ImplPegawaiService struct {
	repo repository.PegawaiRepository
}

var _ PegawaiService = (*ImplPegawaiService)(nil)

func NewPegawaiService(repo repository.PegawaiRepository) *ImplPegawaiService {
	return &ImplPegawaiService{repo: repo}
}

func (s *ImplPegawaiService) List(ctx context.Context, f model.Filter) (response.Paging, error) {
	f.Cari = strings.TrimSpace(f.Cari)
	if utf8.RuneCountInString(f.Cari) > maxCari {
		return response.Paging{}, exception.BadRequest("cari maksimal 50 karakter")
	}
	if f.Status != "" && f.Status != "aktif" && f.Status != "semua" {
		return response.Paging{}, exception.BadRequest("status harus aktif atau semua")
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
		NIP: f.Cari, NamaPola: "%" + likeEscaper.Replace(f.Cari) + "%", Semua: f.Status == "semua",
		Limit: f.PerPage, Offset: (f.Page - 1) * f.PerPage,
	}
	total, err := s.repo.Count(ctx, q)
	if err != nil {
		return response.Paging{}, exception.Internal(err)
	}
	items := []model.Pegawai{}
	if q.Offset < total {
		if items, err = s.repo.List(ctx, q); err != nil {
			return response.Paging{}, exception.Internal(err)
		}
	}
	return response.ToPaging(items, f.PerPage, f.Page, total), nil
}

func (s *ImplPegawaiService) Get(ctx context.Context, nip string) (model.Pegawai, error) {
	if !nipPattern.MatchString(nip) {
		return model.Pegawai{}, exception.BadRequest("nip tidak valid")
	}
	p, err := s.repo.Get(ctx, nip)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Pegawai{}, exception.NotFound("pegawai tidak ditemukan")
	}
	if err != nil {
		return model.Pegawai{}, exception.Internal(err)
	}
	return p, nil
}
