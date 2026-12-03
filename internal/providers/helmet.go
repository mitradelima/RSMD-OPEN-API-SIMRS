package providers

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/helmet"
)

// APIDocsCSP CSP khusus halaman dokumentasi API (Scalar, /api-docs). Scalar memuat
// script & style dari jsDelivr serta font dari fonts.scalar.com. connect-src: domain sendiri
// (openapi.json & request "Try it") dan jsDelivr (source map .map yang diambil DevTools).
const APIDocsCSP = "default-src 'self'; " +
	"script-src 'self' https://cdn.jsdelivr.net; " +
	"style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net https://fonts.scalar.com; " +
	"font-src 'self' data: https://cdn.jsdelivr.net https://fonts.scalar.com; " +
	"img-src 'self' data: https:; " +
	"connect-src 'self' https://cdn.jsdelivr.net; " +
	"worker-src 'self' blob:"

// APIDocsSecurityHeaders melonggarkan header keamanan HANYA untuk path dokumentasi API.
// Dipasang setelah helmet: CSP global (default-src 'self') diganti APIDocsCSP, dan
// Cross-Origin-Embedder-Policy dihapus karena require-corp ikut memblokir aset CDN.
func APIDocsSecurityHeaders() fiber.Handler {
	return func(c *fiber.Ctx) error {
		err := c.Next()
		c.Set(fiber.HeaderContentSecurityPolicy, APIDocsCSP)
		c.Response().Header.Del("Cross-Origin-Embedder-Policy")
		return err
	}
}

func HelmetConfig() helmet.Config {
	return helmet.Config{
		// Matikan XSS filter lama browser (digantikan CSP)
		XSSProtection: "0",

		// Cegah MIME sniffing
		ContentTypeNosniff: "nosniff",

		// Cegah clickjacking
		XFrameOptions: "SAMEORIGIN",

		// Paksa HTTPS selama 1 tahun
		//HSTSMaxAge:         31536000,
		HSTSMaxAge:         0,
		HSTSPreloadEnabled: false,

		// CSP — hanya izinkan resource dari domain sendiri
		ContentSecurityPolicy: "default-src 'self'",

		// Tidak kirim referrer ke domain lain
		ReferrerPolicy: "strict-origin-when-cross-origin",

		// Cegah domain lain embed resource dari app ini
		CrossOriginEmbedderPolicy: "require-corp",
		CrossOriginOpenerPolicy:   "same-origin",
		CrossOriginResourcePolicy: "same-origin",

		// Matikan DNS prefetch
		XDNSPrefetchControl: "off",

		// Cegah IE buka file download langsung
		XDownloadOptions: "noopen",

		// Larang Flash/PDF cross-domain
		XPermittedCrossDomain: "none",
	}
}
