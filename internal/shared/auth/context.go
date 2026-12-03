// Package auth client yang sedang mengakses API (hasil verifikasi tanda tangan request).
package auth

import (
	"context"
	"slices"
)

type contextClientKey struct{}

// CurrentClient aplikasi klien pemilik request.
type CurrentClient struct {
	ClientID string
	Name     string
	Scopes   []string
}

func (c *CurrentClient) HasScope(scope string) bool {
	return slices.Contains(c.Scopes, scope)
}

func WithClient(ctx context.Context, client *CurrentClient) context.Context {
	return context.WithValue(ctx, contextClientKey{}, client)
}

// ClientFrom nil bila request belum/tidak terverifikasi.
func ClientFrom(ctx context.Context) *CurrentClient {
	client, _ := ctx.Value(contextClientKey{}).(*CurrentClient)
	return client
}
