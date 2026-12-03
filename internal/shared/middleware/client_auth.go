package middleware

import (
	"api-simrs/internal/shared/auth"
	"api-simrs/internal/shared/exception"
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// SignedRequest bagian request yang dibutuhkan untuk memeriksa tanda tangan.
type SignedRequest struct {
	ClientID  string
	Timestamp string
	Nonce     string
	Signature string
	Method    string
	URI       string // path + query persis seperti dikirim
	Body      []byte
	IP        string
}

// Authenticator memeriksa tanda tangan request (diimplementasikan modul auth).
type Authenticator interface {
	Authenticate(ctx context.Context, req SignedRequest) (*auth.CurrentClient, error)
}

// ClientAuth wajibkan request bertanda tangan private key client. Client hasil verifikasi
// disimpan di c.UserContext() (baca dengan auth.ClientFrom).
func ClientAuth(authenticator Authenticator) fiber.Handler {
	return func(c *fiber.Ctx) error {
		client, err := authenticator.Authenticate(c.UserContext(), SignedRequest{
			ClientID:  strings.TrimSpace(c.Get("X-Client-Id")),
			Timestamp: strings.TrimSpace(c.Get("X-Timestamp")),
			Nonce:     strings.TrimSpace(c.Get("X-Nonce")),
			Signature: strings.TrimSpace(c.Get("X-Signature")),
			Method:    c.Method(),
			URI:       c.OriginalURL(),
			Body:      c.Body(),
			IP:        c.IP(),
		})
		if err != nil {
			return err
		}
		c.SetUserContext(auth.WithClient(c.UserContext(), client))
		return c.Next()
	}
}

// RequireScope tolak (403) client yang tidak punya scope ini. Dipasang setelah ClientAuth.
func RequireScope(scope string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		client := auth.ClientFrom(c.UserContext())
		if client == nil {
			return exception.Unauthorized("request belum terverifikasi")
		}
		if !client.HasScope(scope) {
			return exception.Forbidden("client tidak punya akses " + scope)
		}
		return c.Next()
	}
}
