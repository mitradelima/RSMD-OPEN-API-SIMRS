package handler

import (
	"api-simrs/internal/modules/pegawai/model"
	"api-simrs/internal/modules/pegawai/service"
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/response"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type PegawaiHandler struct {
	svc service.PegawaiService
}

func NewPegawaiHandler(svc service.PegawaiService) *PegawaiHandler {
	return &PegawaiHandler{svc: svc}
}

// List GET /pegawai?cari=&status=aktif|semua&page=1&per_page=20
func (h *PegawaiHandler) List(c *fiber.Ctx) error {
	data, err := h.svc.List(c.UserContext(), model.Filter{
		Cari:    strings.Clone(c.Query("cari")),
		Status:  strings.Clone(c.Query("status")),
		Page:    c.QueryInt("page", 1),
		PerPage: c.QueryInt("per_page", 0),
	})
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}

// Get GET /pegawai/:nip (NIP di-URL-encode)
func (h *PegawaiHandler) Get(c *fiber.Ctx) error {
	nip, err := url.PathUnescape(c.Params("nip"))
	if err != nil {
		return exception.BadRequest("nip tidak valid")
	}
	data, err := h.svc.Get(c.UserContext(), strings.Clone(nip))
	if err != nil {
		return err
	}
	return response.Success(c, "success", data)
}
