# sqlc dijalankan lewat Docker, tidak perlu dipasang.
SQLC=docker run --rm -v "$(CURDIR):/src" -w /src sqlc/sqlc:1.30.0

run:
	go run .

dev:
	air

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o api .

sqlc:
	$(SQLC) generate

# Periksa storage/clients/clients.json + file public key-nya.
clients:
	go run . client:check
