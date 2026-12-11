[Beranda](readme.md) · [Fitur](feature.md) · [SIMRS](simrs.md) · [Cara Menjalankan](run.md) · [Rilis](release.md)

# RSMD Open API SIMRS

API terpusat untuk data SIMRS Khanza di RS Mitra Delima. Aplikasi lain di rumah sakit
mengambil dan menulis data SIMRS lewat API ini, tanpa perlu koneksi langsung ke database.

- **Bahasa/framework:** Go 1.26 + Fiber v2
- **Database:** hanya database SIMRS Khanza (MariaDB). API tidak punya database sendiri dan tidak melakukan migrasi.
- **Autentikasi:** tanda tangan request dengan key pair (tanpa JWT/token)
- **Bawaan:** mode hanya baca

## Dokumentasi

| File | Isi |
|---|---|
| [feature.md](feature.md) | Daftar fitur dan endpoint |
| [run.md](run.md) | Cara memasang dan menjalankan |
| [simrs.md](simrs.md) | Integrasi dengan database SIMRS Khanza |
| [release.md](release.md) | Catatan rilis |
| [docs/auth.md](docs/auth.md) | Panduan autentikasi untuk aplikasi klien |
| [docs/menambah-endpoint.md](docs/menambah-endpoint.md) | Panduan pengembang |

## Mulai cepat

```bash
cp .env.example .env                                          # isi SIMRS_DB_*
cp storage/clients/clients.example.json storage/clients/clients.json
# taruh public key aplikasi klien di storage/clients/keys/
go run . client:check
go run .
```

API berjalan di `http://localhost:5000`. Cek dengan `GET /health`, dokumentasi OpenAPI ada di `/api-docs`.
Langkah lengkap ada di [run.md](run.md).

## Struktur folder

```
.
├── main.go
├── api-docs/            dokumentasi OpenAPI
├── db/simrs/            skema (hanya tabel yang dipakai) dan query sqlc
├── docs/                panduan auth dan pengembangan
├── internal/
│   ├── config/          pembacaan environment
│   ├── modules/         satu folder per domain: handler → service → repository
│   ├── providers/       database, logger, middleware global
│   ├── shared/          response, error, middleware, utilitas
│   └── simrs/           kode hasil sqlc (jangan diedit manual)
├── storage/             daftar client dan log
└── test/
```

## Keamanan

- Setiap request `/api/v1/*` wajib ditandatangani; akses dibatasi per scope.
- Tidak ada CORS (hanya untuk panggilan server-ke-server) dan tidak ada upload file.
- Tidak ada penghapusan data secara fisik.
- Isi response tidak dicatat di log, parameter SQL disamarkan.
- Jangan pernah memasukkan `.env`, private key, atau dump database ke git.
