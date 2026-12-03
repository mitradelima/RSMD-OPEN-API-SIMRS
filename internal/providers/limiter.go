package providers

import (
	"api-simrs/internal/shared/response"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
)

// RateLimitPerIP batas global semua route, per IP.
func RateLimitPerIP(max int) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string { return "ip:" + c.IP() },
		LimitReached: tooMany("terlalu banyak request, coba lagi nanti"),
	})
}

func tooMany(message string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		return response.Error(c, fiber.StatusTooManyRequests, message)
	}
}
