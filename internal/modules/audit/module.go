// Package audit jejak akses API: aplikasi mana mengakses apa dan kapan.
//
// Ditulis ke file log `audit-YYYY-MM-DD.log` di LOG_DIR (bukan database), satu baris per
// request, disimpan AUDIT_RETENTION_DAYS hari. Path/query bisa memuat no RM atau NIK,
// jadi file audit termasuk data sensitif.
package audit

import (
	"api-simrs/internal/shared/middleware"
	"api-simrs/internal/shared/utils"
	"context"
	"fmt"
	"log/slog"
)

// Recorder menulis AuditEntry ke logger audit.
type Recorder struct {
	log *slog.Logger
}

var _ middleware.AuditRecorder = (*Recorder)(nil)

func New(log *slog.Logger) *Recorder {
	return &Recorder{log: log}
}

// Record format: `GET /api/v1/barang-nonmedis?cari=x -> 200 (3 ms) client=TICKET_APPS ip=192.168.1.10`.
func (r *Recorder) Record(entry middleware.AuditEntry) {
	ctx := utils.WithRequestID(context.Background(), entry.RequestID)
	target := entry.Path
	if entry.Query != "" {
		target += "?" + entry.Query
	}
	client := entry.ClientID
	if client == "" {
		client = "-"
	}
	r.log.InfoContext(ctx, fmt.Sprintf("%s %s -> %d (%d ms) client=%s ip=%s",
		entry.Method, target, entry.Status, entry.DurationMs, client, entry.IP))
}
