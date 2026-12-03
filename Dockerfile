FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o api .

FROM alpine:3.21

WORKDIR /app

RUN apk add --no-cache wget \
    && adduser -D -H -u 10001 app \
    && mkdir -p storage/log storage/clients \
    && chown -R app:app storage

COPY --from=builder /app/api .
COPY api-docs ./api-docs

# Konfigurasi lewat environment (env_file di compose), bukan .env di dalam image.
# storage/clients: clients.json + keys/*.pem, ditulis admin di host, mount read-only.
# storage/log: log aplikasi + audit, harus bisa ditulis user app (uid 10001).
USER app
EXPOSE 5000
VOLUME ["/app/storage/clients", "/app/storage/log"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -q --spider http://127.0.0.1:${APP_PORT:-5000}/health || exit 1

CMD ["./api"]
