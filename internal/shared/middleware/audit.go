package middleware

import (
	"api-simrs/internal/shared/auth"
	"api-simrs/internal/shared/utils"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

// AuditEntry satu baris jejak akses API.
type AuditEntry struct {
	RequestID  string
	ClientID   string // X-Client-Id yang lolos verifikasi, "" bila ditolak
	Method     string
	Path       string
	Query      string
	Status     int
	IP         string
	DurationMs int
}

// AuditRecorder menyimpan AuditEntry (diimplementasikan service modul audit, async).
type AuditRecorder interface {
	Record(entry AuditEntry)
}

// Audit catat setiap request: siapa (client + IP), apa (method + path + query), hasilnya, kapan.
// Dipasang SEBELUM ClientAuth supaya request yang ditolak (401/403) ikut tercatat.
func Audit(recorder AuditRecorder) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()

		// Error diubah jadi response di sini supaya status yang tercatat benar.
		if err := c.Next(); err != nil {
			if err := c.App().Config().ErrorHandler(c, err); err != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
		}

		// strings.Clone wajib: string dari Fiber menunjuk buffer yang dipakai ulang setelah
		// request selesai, sedangkan entri ini baru ditulis ke database di background.
		entry := AuditEntry{
			RequestID:  strings.Clone(utils.RequestID(c.UserContext())),
			Method:     strings.Clone(c.Method()),
			Path:       strings.Clone(c.Path()),
			Query:      string(c.Request().URI().QueryString()),
			Status:     c.Response().StatusCode(),
			IP:         strings.Clone(c.IP()),
			DurationMs: int(time.Since(start).Milliseconds()),
		}
		if client := auth.ClientFrom(c.UserContext()); client != nil {
			entry.ClientID = client.ClientID
		}
		recorder.Record(entry)
		return nil
	}
}
