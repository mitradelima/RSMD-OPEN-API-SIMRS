package utils

import "context"

type requestIDKey struct{}

// RequestIDKey key request_id di context.
//
// Di Fiber v2 handler meneruskan c.Context() (*fasthttp.RequestCtx) ke service, dan
// Value() milik context itu membaca c.Locals. Karena itu middleware RequestID menyimpan
// ID lewat c.Locals(RequestIDKey, id) selain di c.UserContext().
var RequestIDKey = requestIDKey{}

// WithRequestID simpan request_id di context, supaya log di service/repository
// (termasuk query SQL) ikut mencantumkannya.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, RequestIDKey, requestID)
}

// RequestID milik request yang sedang diproses, "" di luar request.
func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(RequestIDKey).(string)
	return id
}
