package providers

import (
	"context"
	"database/sql"
	"time"

	"github.com/gofiber/fiber/v2"
)

// SetupHealthCheck GET /health: status koneksi database SIMRS.
// Tidak butuh token dan tidak membuka detail error (hanya connected/unreachable).
func SetupHealthCheck(app *fiber.App, simrs *sql.DB) {
	app.Get("/health", func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()

		body := fiber.Map{"status": "ok", "simrs": state(ctx, simrs)}
		status := fiber.StatusOK
		if body["simrs"] != "connected" {
			body["status"] = "error"
			status = fiber.StatusServiceUnavailable
		}
		return c.Status(status).JSON(body)
	})
}

func state(ctx context.Context, db *sql.DB) string {
	if err := db.PingContext(ctx); err != nil {
		return "unreachable"
	}
	return "connected"
}
