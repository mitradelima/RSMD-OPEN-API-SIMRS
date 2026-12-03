package middleware

import (
	"api-simrs/internal/shared/utils"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// RequestID beri setiap request `request_id` (dikirim balik di header `X-Request-Id`), supaya
// log app, http, sql dan audit milik satu request bisa dicocokkan. ID dari header client
// dipakai kalau valid.
func RequestID() fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Get(fiber.HeaderXRequestID)
		if strings.TrimSpace(id) == "" || len(id) > 64 {
			id = uuid.NewString()
		}
		c.Set(fiber.HeaderXRequestID, id)
		c.Locals(utils.RequestIDKey, id)
		c.SetUserContext(utils.WithRequestID(c.UserContext(), id))
		return c.Next()
	}
}
