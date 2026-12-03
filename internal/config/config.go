package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// DB koneksi ke satu database MySQL/MariaDB.
type DB struct {
	Host string
	Port string
	User string
	Pass string
	Name string
}

type Config struct {
	AppPort string
	AppURL  string

	// SIMRS database SIMRS Khanza. HANYA DIBACA: pakai user MariaDB yang cuma punya hak SELECT.
	SIMRS DB
	// SIMRSReadOnly menambahkan `tx_read_only=1` ke koneksi SIMRS sebagai pengaman kedua.
	SIMRSReadOnly bool

	// ClientsFile daftar aplikasi klien (ditulis manual). File public key relatif terhadap foldernya.
	ClientsFile string

	TrustedProxies []string

	RateLimitPerIP int // request per menit per IP (semua route)

	// AuditRetentionDays file audit-*.log lebih tua dari ini dihapus otomatis.
	AuditRetentionDays int

	// Logging (lihat providers/logger.go)
	LogDir     string
	LogConsole bool
	LogSQL     bool
}

func Load() *Config {
	return &Config{
		AppPort: env("APP_PORT", "5000"),
		AppURL:  env("APP_URL", "http://localhost:5000"),

		SIMRS: DB{
			Host: env("SIMRS_DB_HOST", "127.0.0.1"),
			Port: env("SIMRS_DB_PORT", "3306"),
			User: os.Getenv("SIMRS_DB_USER"),
			Pass: os.Getenv("SIMRS_DB_PASS"),
			Name: os.Getenv("SIMRS_DB_NAME"),
		},
		SIMRSReadOnly: env("SIMRS_DB_READ_ONLY", "true") != "false",

		ClientsFile: env("CLIENTS_FILE", "storage/clients/clients.json"),

		TrustedProxies: list(os.Getenv("TRUSTED_PROXIES")),

		RateLimitPerIP: integer("RATE_LIMIT_PER_IP", 300),

		AuditRetentionDays: integer("AUDIT_RETENTION_DAYS", 365),

		LogDir:     env("LOG_DIR", "storage/log"),
		LogConsole: env("LOG_CONSOLE", "true") != "false",
		LogSQL:     env("LOG_SQL", "true") != "false",
	}
}

// Validate memastikan konfigurasi wajib terisi sebelum server jalan.
func (c *Config) Validate() error {
	var missing []string
	for key, value := range map[string]string{"SIMRS_DB_USER": c.SIMRS.User, "SIMRS_DB_NAME": c.SIMRS.Name} {
		if value == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("environment belum diisi: %s", strings.Join(missing, ", "))
	}
	return nil
}

// SIMRSDSN database SIMRS Khanza. Tabel Khanza kebanyakan latin1; dengan charset utf8mb4
// MariaDB mengonversi hasilnya ke UTF-8, jadi Go selalu menerima teks UTF-8.
func (c *Config) SIMRSDSN() string {
	params := url.Values{}
	params.Set("parseTime", "true")
	params.Set("loc", "Local")
	params.Set("charset", "utf8mb4")
	if c.SIMRSReadOnly {
		// MariaDB: sesi koneksi hanya boleh membaca. Pengaman utama tetap user SELECT-only.
		params.Set("tx_read_only", "1")
	}
	return c.SIMRS.dsn(params)
}

func (d DB) dsn(params url.Values) string {
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?%s", d.User, d.Pass, d.Host, d.Port, d.Name, params.Encode())
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func integer(key string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil && v > 0 {
		return v
	}
	return fallback
}

func list(value string) []string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
