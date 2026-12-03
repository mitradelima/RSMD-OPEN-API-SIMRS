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
	"strings"

	"github.com/gofiber/fiber/v2"
)

type StokKeluarHandler struct {
	svc service.StokKeluarService
}

func NewStokKeluarHandler(svc service.StokKeluarService) *StokKeluarHandler {
	return &StokKeluarHandler{svc: svc}
}

// List GET /stok-keluar-nonmedis?jenis=&dari=&sampai=&page=1&per_page=20
func (h *StokKeluarHandler) List(c *fiber.Ctx) error {
	data, err := h.svc.List(c.UserContext(), model.StokKeluarFilter{
		Jenis:   strings.Clone(c.Query("jenis")),
		Dari:    strings.Clone(c.Query("dari")),
		Sampai:  strings.Clone(c.Query("sampai")),
		Page:    c.QueryInt("page", 1),
		PerPage: c.QueryInt("per_page", 0),
	})
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// Create POST /stok-keluar-nonmedis
func (h *StokKeluarHandler) Create(c *fiber.Ctx) error {
	input, err := decodeStokKeluar(c)
	if err != nil {
		return err
	}
	data, err := h.svc.Create(c.UserContext(), input)
	if err != nil {
		return err
	}
	return response.Success(c, "stok keluar berhasil dicatat", data, fiber.StatusCreated)
}

// decode body JSON secara ketat: field yang tidak dikenal ditolak, bukan diabaikan diam-diam.
func decodeStokKeluar(c *fiber.Ctx) (model.StokKeluarInput, error) {
	var input model.StokKeluarInput
	return input, decodeStrict(c, &input)
}

func decodeStrict(c *fiber.Ctx, input any) error {
	if !strings.HasPrefix(strings.ToLower(c.Get(fiber.HeaderContentType)), fiber.MIMEApplicationJSON) {
		return exception.New(fiber.StatusUnsupportedMediaType, "body harus application/json")
	}
	dec := json.NewDecoder(bytes.NewReader(c.Body()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(input); err != nil {
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			return exception.BadRequest("field " + strings.TrimPrefix(err.Error(), "json: unknown field ") + " tidak dikenal")
		}
		return exception.BadRequest("body JSON tidak valid")
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return exception.BadRequest("body JSON tidak valid")
	}
	return nil
}
