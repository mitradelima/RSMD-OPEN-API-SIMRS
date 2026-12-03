package main

import (
	"api-simrs/internal/config"
	"api-simrs/internal/console"
	"api-simrs/internal/modules"
	"api-simrs/internal/providers"
	"api-simrs/internal/shared/middleware"
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/helmet"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/joho/godotenv"
)

// shutdownTimeout batas waktu menunggu request aktif selesai saat shutdown.
const shutdownTimeout = 10 * time.Second

func main() {
	// Di production biasanya tidak ada .env, pakai environment variable langsung.
	envErr := godotenv.Load()

	// Semua waktu (log, audit, query) dalam WIB.
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		log.Fatal("gagal load timezone Asia/Jakarta:", err)
	}
	time.Local = loc

	cfg := config.Load()

	// Perintah CLI: client:check (lihat internal/console)
	if args := os.Args[1:]; console.IsCommand(args) {
		if err := console.Run(cfg, args, os.Stdout); err != nil {
			console.Exit(err)
		}
		return
	}

	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}

	logs := providers.SetupLogger(cfg)
	defer logs.Close()
	if envErr != nil {
		slog.Warn("file .env tidak ditemukan, menggunakan environment variable sistem")
	}

	simrsDB, err := providers.NewSIMRSDB(cfg.SIMRSDSN())
	if err != nil {
		log.Fatal("database SIMRS: ", err)
	}
	defer simrsDB.Close()

	app := fiber.New(providers.FiberGlobalConfig(cfg.TrustedProxies))

	// Urutan penting:
	// 1. RequestID  — X-Request-Id, agar semua log & audit satu request bisa dikorelasikan
	// 2. HTTPLogger — log request (data sensitif disamarkan, body response tidak dicatat)
	// 3. Recover    — tangkap panic dari middleware & handler di bawahnya
	app.Use(middleware.RequestID())
	app.Use(middleware.HTTPLogger(logs.App, logs.HTTP))
	app.Use(recover.New(providers.Recover()))
	app.Use(helmet.New(providers.HelmetConfig()))
	app.Use(providers.RateLimitPerIP(cfg.RateLimitPerIP))

	providers.SetupHealthCheck(app, simrsDB)

	// Dokumentasi API (Scalar) dan spesifikasi OpenAPI di /api-docs.
	app.Use("/api-docs", providers.APIDocsSecurityHeaders())
	app.Static("/api-docs", "./api-docs")

	m, err := modules.Bootstrap(simrsDB, cfg, logs.SQL, logs.Audit)
	if err != nil {
		log.Fatal("daftar client: ", err)
	}
	m.Register(app)

	// Tangkap sinyal shutdown (Ctrl+C / SIGTERM dari docker stop, systemd, dll)
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("server berjalan", "port", cfg.AppPort)
		serverErr <- app.Listen(":" + cfg.AppPort)
	}()

	var listenErr error
	select {
	case listenErr = <-serverErr:
		slog.Error("server gagal berjalan", "error", listenErr)
	case <-sigCtx.Done():
		slog.Info("sinyal shutdown diterima, mematikan server...")
	}

	// Graceful shutdown: selesaikan request aktif, lalu tutup koneksi SIMRS.
	if err := app.ShutdownWithTimeout(shutdownTimeout); err != nil {
		slog.Error("gagal shutdown HTTP server", "error", err)
	}
	_ = simrsDB.Close()

	if listenErr != nil {
		logs.Close() // os.Exit melewati defer
		os.Exit(1)
	}
	slog.Info("server berhasil dimatikan")
}
