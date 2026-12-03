# API SIMRS

API terpusat di atas database SIMRS Khanza. Go + Fiber v2.
Tidak punya database sendiri: client ditulis manual di `storage/clients/clients.json`, audit di `storage/log/audit-*.log`.

## Menjalankan

```
cp .env.example .env      # isi SIMRS_DB_*
go run .                  # atau: make dev (air)
```

- `GET  /health` — status koneksi SIMRS (tanpa auth)
- `GET  /api/v1/me` — tes koneksi: client yang dikenali API
- `/api/v1/barang-nonmedis` — barang non-medis IPSRS
- `/api-docs` — dokumentasi OpenAPI (Scalar)

## Auth

Tanpa JWT/token: setiap request ditandatangani private key aplikasi, API memeriksanya dengan
public key yang didaftarkan. Daftarkan client manual: public key di `storage/clients/keys/`,
entri di `storage/clients/clients.json` (contoh: `storage/clients/clients.example.json`).
Format tanda tangan dan contoh PHP/bash: `docs/auth.md`.

```
./api client:check        # periksa clients.json + key
```

## Docker

Dua volume: `storage/clients` (diisi admin, di-mount read-only) dan `storage/log`.
Contoh: `docker-compose.example.yml`.

## Struktur

Sama dengan regulasi-be (modular, handler → service → repository). Menambah endpoint: `docs/menambah-endpoint.md`.
