package handler

import (
	"api-simrs/internal/modules/barangnonmedis/model"
	"api-simrs/internal/modules/barangnonmedis/service"
	"api-simrs/internal/shared/response"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type StokOpnameHandler struct {
	svc service.StokOpnameService
}

func NewStokOpnameHandler(svc service.StokOpnameService) *StokOpnameHandler {
	return &StokOpnameHandler{svc: svc}
}

// List GET /stok-opname-nonmedis?jenis=&dari=&sampai=&page=1&per_page=20
func (h *StokOpnameHandler) List(c *fiber.Ctx) error {
	data, err := h.svc.List(c.UserContext(), model.StokOpnameFilter{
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

// Create POST /stok-opname-nonmedis
func (h *StokOpnameHandler) Create(c *fiber.Ctx) error {
	var input model.StokOpnameInput
	if err := decodeStrict(c, &input); err != nil {
		return err
	}
	data, err := h.svc.Create(c.UserContext(), input)
	if err != nil {
		return err
	}
	return response.Success(c, "stock opname berhasil dicatat", data, fiber.StatusCreated)
}

// Get GET /stok-opname-nonmedis/:kode/:tanggal
func (h *StokOpnameHandler) Get(c *fiber.Ctx) error {
	data, err := h.svc.Get(c.UserContext(), strings.Clone(c.Params("kode")), strings.Clone(c.Params("tanggal")))
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// Update PUT /stok-opname-nonmedis/:kode/:tanggal
func (h *StokOpnameHandler) Update(c *fiber.Ctx) error {
	var input model.StokOpnameKoreksiInput
	if err := decodeStrict(c, &input); err != nil {
		return err
	}
	data, err := h.svc.Update(c.UserContext(), strings.Clone(c.Params("kode")), strings.Clone(c.Params("tanggal")), input)
	if err != nil {
		return err
	}
	return response.Success(c, "stock opname berhasil dikoreksi", data)
}
