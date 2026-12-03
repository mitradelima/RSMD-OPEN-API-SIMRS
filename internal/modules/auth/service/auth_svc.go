// Package service verifikasi tanda tangan request (lihat utils.SigningString).
package service

import (
	clientrepo "api-simrs/internal/modules/client/repository"
	"api-simrs/internal/shared/auth"
	"api-simrs/internal/shared/exception"
	"api-simrs/internal/shared/middleware"
	"api-simrs/internal/shared/utils"
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// Pesan sengaja sama untuk client tidak ada, nonaktif, key rusak, tanda tangan salah, atau
// nonce dipakai ulang, supaya tidak membocorkan apa pun. Alasan sebenarnya dicatat di log.
const invalidSignature = "tanda tangan request tidak valid"

type AuthService struct {
	clients clientrepo.ClientRepository
	nonces  *utils.NonceGuard
	now     func() time.Time
}

var _ middleware.Authenticator = (*AuthService)(nil)

func NewAuthService(clients clientrepo.ClientRepository) *AuthService {
	return &AuthService{clients: clients, nonces: utils.NewNonceGuard(), now: time.Now}
}

func (s *AuthService) Authenticate(ctx context.Context, req middleware.SignedRequest) (*auth.CurrentClient, error) {
	if req.ClientID == "" || req.Timestamp == "" || req.Nonce == "" || req.Signature == "" {
		return nil, exception.Unauthorized("header X-Client-Id, X-Timestamp, X-Nonce, dan X-Signature wajib diisi")
	}
	if len(req.Nonce) < 16 || len(req.Nonce) > 128 {
		return nil, exception.Unauthorized("X-Nonce harus 16-128 karakter acak")
	}
	unix, err := strconv.ParseInt(req.Timestamp, 10, 64)
	if err != nil {
		return nil, exception.Unauthorized("X-Timestamp harus detik Unix")
	}
	signedAt := time.Unix(unix, 0)
	if skew := s.now().Sub(signedAt); skew > utils.SignatureMaxSkew || skew < -utils.SignatureMaxSkew {
		return nil, exception.Unauthorized("X-Timestamp di luar batas 5 menit; samakan jam server (NTP)")
	}

	reject := func(reason string, args ...any) (*auth.CurrentClient, error) {
		slog.WarnContext(ctx, "request ditolak: "+reason, append([]any{"client_id", req.ClientID, "ip", req.IP}, args...)...)
		return nil, exception.Unauthorized(invalidSignature)
	}

	client, err := s.clients.FindByClientID(ctx, req.ClientID)
	if errors.Is(err, clientrepo.ErrNotFound) {
		return reject("client tidak ada")
	}
	if err != nil {
		return nil, exception.Internal(err)
	}
	if client.KeyErr != nil {
		return reject("public key client tidak bisa dipakai", "error", client.KeyErr)
	}
	signature, err := decodeSignature(req.Signature)
	if err != nil {
		return reject("X-Signature bukan base64")
	}
	message := utils.SigningString(req.Method, req.URI, req.Timestamp, req.Nonce, req.Body)
	if err := utils.VerifySignature(client.Key, message, signature); err != nil {
		return reject("tanda tangan tidak cocok", "uri", req.URI)
	}
	if !client.Active {
		return reject("client nonaktif")
	}
	// Dicek terakhir supaya request yang ditolak karena alasan lain tidak ikut "memakai" nonce.
	if !s.nonces.Use(req.ClientID+"|"+req.Nonce, signedAt.Add(utils.SignatureMaxSkew)) {
		return reject("nonce sudah pernah dipakai (replay)")
	}

	return &auth.CurrentClient{ClientID: client.ClientID, Name: client.Name, Scopes: client.Scopes}, nil
}

func decodeSignature(value string) ([]byte, error) {
	value = strings.TrimRight(value, "=")
	if sig, err := base64.RawStdEncoding.DecodeString(value); err == nil {
		return sig, nil
	}
	return base64.RawURLEncoding.DecodeString(value)
}
