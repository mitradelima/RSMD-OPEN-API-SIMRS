package handler

import (
	"api-simrs/internal/modules/barangnonmedis/model"
	"api-simrs/internal/modules/barangnonmedis/service"
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/response"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type BarangHandler struct {
	svc service.BarangService
}

func NewBarangHandler(svc service.BarangService) *BarangHandler {
	return &BarangHandler{svc: svc}
}

// List GET /barang-nonmedis?cari=&jenis=&status=aktif|nonaktif|semua&page=1&per_page=20
func (h *BarangHandler) List(c *fiber.Ctx) error {
	data, err := h.svc.List(c.UserContext(), filterFrom(c))
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// ListByJenis GET /barang-nonmedis/jenis/:jenis?cari=&status=&page=&per_page=
func (h *BarangHandler) ListByJenis(c *fiber.Ctx) error {
	kodeJenis, err := param(c, "jenis")
	if err != nil {
		return err
	}
	data, err := h.svc.ListByJenis(c.UserContext(), kodeJenis, filterFrom(c))
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// Get GET /barang-nonmedis/:kode
func (h *BarangHandler) Get(c *fiber.Ctx) error {
	kode, err := param(c, "kode")
	if err != nil {
		return err
	}
	data, err := h.svc.Get(c.UserContext(), kode)
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// ListJenis GET /barang-nonmedis/jenis
func (h *BarangHandler) ListJenis(c *fiber.Ctx) error {
	data, err := h.svc.ListJenis(c.UserContext())
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// ListSatuan GET /barang-nonmedis/satuan (pilihan kode_satuan untuk tambah/ubah)
func (h *BarangHandler) ListSatuan(c *fiber.Ctx) error {
	data, err := h.svc.ListSatuan(c.UserContext())
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// Create POST /barang-nonmedis
func (h *BarangHandler) Create(c *fiber.Ctx) error {
	input, err := decode(c)
	if err != nil {
		return err
	}
	data, err := h.svc.Create(c.UserContext(), input)
	if err != nil {
		return err
	}
	return response.Success(c, "barang berhasil ditambahkan", data, fiber.StatusCreated)
}

// Update PUT /barang-nonmedis/:kode (semua field diganti; kode tidak bisa diubah)
func (h *BarangHandler) Update(c *fiber.Ctx) error {
	kode, err := param(c, "kode")
	if err != nil {
		return err
	}
	input, err := decode(c)
	if err != nil {
		return err
	}
	if input.Kode != "" && input.Kode != kode {
		return exception.BadRequest("kode barang tidak bisa diubah")
	}
	data, err := h.svc.Update(c.UserContext(), kode, input)
	if err != nil {
		return err
	}
	return response.Success(c, "barang berhasil diubah", data)
}

// Delete DELETE /barang-nonmedis/:kode (soft delete: status '0')
func (h *BarangHandler) Delete(c *fiber.Ctx) error {
	kode, err := param(c, "kode")
	if err != nil {
		return err
	}
	data, err := h.svc.Delete(c.UserContext(), kode)
	if err != nil {
		return err
	}
	return response.Success(c, "barang berhasil dihapus", data)
}

// Restore POST /barang-nonmedis/:kode/restore (status kembali '1')
func (h *BarangHandler) Restore(c *fiber.Ctx) error {
	kode, err := param(c, "kode")
	if err != nil {
		return err
	}
	data, err := h.svc.Restore(c.UserContext(), kode)
	if err != nil {
		return err
	}
	return response.Success(c, "barang berhasil dipulihkan", data)
}

func filterFrom(c *fiber.Ctx) model.Filter {
	return model.Filter{
		Cari:    strings.Clone(c.Query("cari")),
		Jenis:   strings.Clone(c.Query("jenis")),
		Status:  model.Status(strings.Clone(c.Query("status"))),
		Page:    c.QueryInt("page", 1),
		PerPage: c.QueryInt("per_page", 0),
	}
}

func param(c *fiber.Ctx, name string) (string, error) {
	v, err := url.PathUnescape(c.Params(name))
	if err != nil {
		return "", exception.BadRequest(name + " tidak valid")
	}
	return strings.Clone(v), nil
}

// decode body JSON secara ketat: field yang tidak dikenal ditolak, bukan diabaikan diam-diam.
func decode(c *fiber.Ctx) (model.BarangInput, error) {
	var input model.BarangInput
	if !strings.HasPrefix(strings.ToLower(c.Get(fiber.HeaderContentType)), fiber.MIMEApplicationJSON) {
		return input, exception.New(fiber.StatusUnsupportedMediaType, "body harus application/json")
	}
	dec := json.NewDecoder(bytes.NewReader(c.Body()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			return input, exception.BadRequest("field " + strings.TrimPrefix(err.Error(), "json: unknown field ") + " tidak dikenal")
		}
		return input, exception.BadRequest("body JSON tidak valid")
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return input, exception.BadRequest("body JSON tidak valid")
	}
	return input, nil
}
