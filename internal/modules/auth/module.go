// Package auth verifikasi tanda tangan request + GET /api/v1/me untuk mengetes koneksi.
package auth

import (
	"api-simrs/internal/modules/auth/service"
	clientrepo "api-simrs/internal/modules/client/repository"
	"api-simrs/internal/shared/auth"
	"api-simrs/internal/shared/response"

	"github.com/gofiber/fiber/v2"
)

type Module struct {
	Service *service.AuthService
}

func New(clients clientrepo.ClientRepository) *Module {
	return &Module{Service: service.NewAuthService(clients)}
}

// Register route yang butuh tanda tangan (router sudah dipasang middleware.ClientAuth).
func (m *Module) Register(protected fiber.Router) {
	protected.Get("/me", func(c *fiber.Ctx) error {
		client := auth.ClientFrom(c.UserContext())
		return response.Success(c, "success", fiber.Map{
			"client_id": client.ClientID,
			"name":      client.Name,
			"scopes":    client.Scopes,
		})
	})
}
