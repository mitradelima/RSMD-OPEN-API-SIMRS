package middleware

import (
	"api-simrs/internal/shared/utils"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

// Body request yang lebih panjang dari ini dipotong di log.
const maxLoggedBody = 10_000

// HTTPLogger catat setiap request:
//   - ringkasan satu baris di app log (console), khusus path `/api`
//   - detail di http log: header & body request (data sensitif disamarkan) dan header response.
//
// Body RESPONSE tidak pernah dicatat, hanya ukurannya: isinya bisa data pasien dari SIMRS.
func HTTPLogger(appLog, httpLog *slog.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()

		// Error dari handler diubah jadi response di sini (bukan di akhir oleh Fiber),
		// supaya status response-nya ikut tercatat.
		if err := c.Next(); err != nil {
			if err := c.App().Config().ErrorHandler(c, err); err != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
		}

		ctx := c.UserContext()
		ms := time.Since(start).Milliseconds()
		status := c.Response().StatusCode()
		path := c.Path()

		if strings.HasPrefix(path, "/api") {
			appLog.InfoContext(ctx, fmt.Sprintf("%d %s: %s - %s in %dms", status, http.StatusText(status), c.Method(), path, ms))
		}
		if !httpLog.Enabled(ctx, slog.LevelInfo) {
			return nil
		}

		query := map[string][]string{}
		c.Request().URI().QueryArgs().VisitAll(func(k, v []byte) {
			query[string(k)] = append(query[string(k)], string(v))
		})
		queryString := utils.RedactQuery(query)
		if queryString != "" {
			queryString = "?" + queryString
		}

		httpLog.InfoContext(ctx, strings.Join([]string{
			fmt.Sprintf("%s %s%s -> %d (%d ms)", c.Method(), path, queryString, status, ms),
			"  request headers : " + headersJSON(c.Request().Header.VisitAll),
			"  request body    : " + describeBody(c.Body(), c.Get(fiber.HeaderContentType)),
			"  response headers: " + headersJSON(c.Response().Header.VisitAll),
			fmt.Sprintf("  response body   : [%d bytes, tidak dicatat]", len(c.Response().Body())),
		}, "\n"))
		return nil
	}
}

func describeBody(body []byte, contentType string) string {
	contentType = strings.ToLower(contentType)
	switch {
	case len(body) == 0:
		return "-"
	case strings.Contains(contentType, "json"):
		return truncate(utils.RedactJSON(body))
	case strings.Contains(contentType, "x-www-form-urlencoded"):
		return truncate(redactForm(string(body)))
	case strings.HasPrefix(contentType, "text/"):
		return truncate(string(body))
	default:
		return fmt.Sprintf("[binary %d bytes, %s]", len(body), contentType)
	}
}

// redactForm samarkan field sensitif di body form (mis. password).
func redactForm(body string) string {
	values := map[string][]string{}
	for _, pair := range strings.Split(body, "&") {
		key, value, _ := strings.Cut(pair, "=")
		values[key] = append(values[key], value)
	}
	return utils.RedactQuery(values)
}

func truncate(text string) string {
	if len(text) > maxLoggedBody {
		return text[:maxLoggedBody] + "... [dipotong]"
	}
	return text
}

// headersJSON menerima VisitAll milik request/response header fasthttp.
func headersJSON(visitAll func(func(key, value []byte))) string {
	headers := map[string]string{}
	visitAll(func(key, value []byte) {
		name := strings.ToLower(string(key))
		if existing, ok := headers[name]; ok {
			headers[name] = existing + ", " + string(value)
		} else {
			headers[name] = string(value)
		}
	})
	b, _ := json.Marshal(utils.RedactHeaders(headers))
	return string(b)
}
