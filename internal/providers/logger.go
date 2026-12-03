package providers

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"api-simrs/internal/config"
	"api-simrs/internal/shared/utils"
)

// Loggers tiga logger terpisah, masing-masing ke file sendiri di LOG_DIR:
//   - App:  log aplikasi (startup, error, ringkasan request). Juga tampil di console. `app-*.log`
//     Dipasang sebagai slog default, jadi cukup pakai slog.Info / slog.ErrorContext.
//   - HTTP: detail request & response (sudah di-redact). `http-*.log`
//   - SQL:  setiap query, nilai parameter TIDAK dicatat. `sql-*.log`. Matikan: LOG_SQL=false
//   - Audit: jejak akses API (client, method, path, status, IP). `audit-*.log`, disimpan AUDIT_RETENTION_DAYS hari.
//
// Setiap baris mencantumkan request_id (diambil dari context), jadi log satu request
// bisa dicari dengan `grep <request_id> logs/*.log`.
type Loggers struct {
	App   *slog.Logger
	HTTP  *slog.Logger
	SQL   *slog.Logger
	Audit *slog.Logger

	files []*rotatingFile
}

// Log diisi SetupLogger, dipakai middleware http logger & query logger database.
var Log *Loggers

func SetupLogger(cfg *config.Config) *Loggers {
	l := &Loggers{}
	file := func(name string, maxAge time.Duration) sink {
		f := &rotatingFile{dir: cfg.LogDir, name: name, maxAge: maxAge}
		l.files = append(l.files, f)
		return sink{w: f, timeLayout: "2006-01-02 15:04:05.000"}
	}

	appSinks := []sink{file("app", logMaxAge)}
	if cfg.LogConsole {
		appSinks = append(appSinks, sink{w: os.Stdout, timeLayout: "15:04:05.000"})
	}
	sqlLevel := slog.LevelInfo
	if !cfg.LogSQL {
		sqlLevel = slog.Level(100) // di atas semua level = mati
	}

	l.App = slog.New(&lineHandler{label: "app", sinks: appSinks, mu: &sync.Mutex{}})
	l.HTTP = slog.New(&lineHandler{label: "http", sinks: []sink{file("http", logMaxAge)}, mu: &sync.Mutex{}})
	l.SQL = slog.New(&lineHandler{label: "sql", level: sqlLevel, sinks: []sink{file("sql", logMaxAge)}, mu: &sync.Mutex{}})
	auditAge := time.Duration(cfg.AuditRetentionDays) * 24 * time.Hour
	l.Audit = slog.New(&lineHandler{label: "audit", sinks: []sink{file("audit", auditAge)}, mu: &sync.Mutex{}})

	slog.SetDefault(l.App)
	Log = l
	return l
}

func (l *Loggers) Close() {
	for _, f := range l.files {
		_ = f.Close()
	}
}

// ---------- Format baris log ----------

type sink struct {
	w          io.Writer
	timeLayout string
}

// lineHandler format:  2026-09-25 10:00:00.000 INFO  [request_id] app - pesan key=value
// Attribute `stack_trace` ditulis di baris berikutnya.
type lineHandler struct {
	label string
	level slog.Level
	sinks []sink
	attrs []slog.Attr
	mu    *sync.Mutex
}

func (h *lineHandler) Enabled(_ context.Context, level slog.Level) bool { return level >= h.level }

func (h *lineHandler) Handle(ctx context.Context, r slog.Record) error {
	requestID := utils.RequestID(ctx)
	if requestID == "" {
		requestID = "-"
	}

	var extra, stack strings.Builder
	write := func(a slog.Attr) bool {
		if a.Key == "stack_trace" {
			stack.WriteString("\n" + a.Value.String())
		} else {
			fmt.Fprintf(&extra, " %s=%v", a.Key, a.Value.Any())
		}
		return true
	}
	for _, a := range h.attrs {
		write(a)
	}
	r.Attrs(write)

	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.sinks {
		fmt.Fprintf(s.w, "%s %-5s [%s] %s - %s%s%s\n",
			r.Time.Format(s.timeLayout), r.Level, requestID, h.label, r.Message, extra.String(), stack.String())
	}
	return nil
}

func (h *lineHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &clone
}

func (h *lineHandler) WithGroup(string) slog.Handler { return h }

// ---------- File log dengan rotasi ----------

const (
	logMaxSize = 10 << 20            // 10MB per file
	logMaxAge  = 14 * 24 * time.Hour // disimpan 14 hari (kecuali audit)
)

// rotatingFile menulis ke `<dir>/<name>-YYYY-MM-DD.log`. Ganti file tiap hari atau tiap 10MB
// (`<name>-YYYY-MM-DD.1.log`, dst). File yang lebih tua dari maxAge dihapus.
type rotatingFile struct {
	mu     sync.Mutex
	dir    string
	name   string
	maxAge time.Duration
	file   *os.File
	day    string
	index  int
	size   int64
}

func (f *rotatingFile) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	today := time.Now().Format("2006-01-02")
	if f.file == nil || today != f.day || f.size+int64(len(p)) > logMaxSize {
		if err := f.rotate(today); err != nil {
			return 0, err
		}
	}
	n, err := f.file.Write(p)
	f.size += int64(n)
	return n, err
}

func (f *rotatingFile) rotate(today string) error {
	if f.file != nil {
		_ = f.file.Close()
		f.file = nil
	}
	if today != f.day {
		f.day, f.index = today, 0
		go f.cleanup()
	} else {
		f.index++
	}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return err
	}

	// Lanjutkan file hari ini yang belum penuh (mis. setelah restart).
	for {
		path := filepath.Join(f.dir, fmt.Sprintf("%s-%s.log", f.name, f.day))
		if f.index > 0 {
			path = filepath.Join(f.dir, fmt.Sprintf("%s-%s.%d.log", f.name, f.day, f.index))
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		info, err := file.Stat()
		if err == nil && info.Size() < logMaxSize {
			f.file, f.size = file, info.Size()
			return nil
		}
		_ = file.Close()
		if err != nil {
			return err
		}
		f.index++
	}
}

func (f *rotatingFile) cleanup() {
	entries, _ := os.ReadDir(f.dir)
	cutoff := time.Now().Add(-f.maxAge)
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), f.name+"-") {
			continue
		}
		if info, err := entry.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(f.dir, entry.Name()))
		}
	}
}

func (f *rotatingFile) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.file == nil {
		return nil
	}
	err := f.file.Close()
	f.file = nil
	return err
}
