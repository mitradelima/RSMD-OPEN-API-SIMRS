package providers

import (
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/gofiber/fiber/v2"
	recover2 "github.com/gofiber/fiber/v2/middleware/recover"
)

// Recover tangkap panic dari middleware & handler, catat stack trace-nya (beserta request_id),
// lalu panic diteruskan sebagai error ke error handler global -> 500 "internal server error".
func Recover() recover2.Config {
	return recover2.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c *fiber.Ctx, e interface{}) {
			slog.ErrorContext(c.UserContext(), fmt.Sprintf("panic: %s %s - %v", c.Method(), c.Path(), e),
				"ip", c.IP(),
				"stack_trace", string(debug.Stack()),
			)
		},
	}
}
