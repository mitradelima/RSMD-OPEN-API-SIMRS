package providers

import (
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/response"
	"log/slog"

	"github.com/gofiber/fiber/v2"
)

/*
 GLOBAL EXCEPTION AND ERROR HANDLING

*/

// FiberGlobalConfig trustedProxies: IP reverse proxy (nginx, dll) di depan API. Bila diisi,
// IP asli client dibaca dari X-Forwarded-For, tapi hanya bila request datang dari proxy itu.
func FiberGlobalConfig(trustedProxies []string) fiber.Config {
	config := fiber.Config{
		AppName:               "api-simrs",
		DisableStartupMessage: true,
		BodyLimit:             1 * 1024 * 1024, // API hanya menerima JSON kecil
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			// Satu-satunya tempat error diubah jadi response (lihat package exception).
			// Client hanya menerima Code & Message; error asli (Cause) hanya masuk log.
			appErr := exception.From(err)

			attrs := []any{
				"method", c.Method(),
				"path", c.Path(),
				"status", appErr.Code,
				"error", err.Error(), // memuat cause, khusus log
			}
			ctx := c.UserContext() // membawa request_id
			// 5xx = masalah di server (perlu ditindaklanjuti); 4xx = kesalahan request/user.
			switch {
			case appErr.Code >= fiber.StatusInternalServerError:
				slog.ErrorContext(ctx, "internal error", attrs...)
			case appErr.Cause != nil:
				slog.WarnContext(ctx, "request error (cause hidden from client)", attrs...)
			default:
				slog.WarnContext(ctx, "request error", attrs...)
			}

			return response.Error(c, appErr.Code, appErr.Message)
		},
	}
	if len(trustedProxies) > 0 {
		config.ProxyHeader = fiber.HeaderXForwardedFor
		config.EnableTrustedProxyCheck = true
		config.TrustedProxies = trustedProxies
		config.EnableIPValidation = true
	}
	return config
}
