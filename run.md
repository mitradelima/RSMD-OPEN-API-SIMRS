[Beranda](readme.md) · [Fitur](feature.md) · [SIMRS](simrs.md) · [Cara Menjalankan](run.md) · [Rilis](release.md)

# Cara Menjalankan

Semua perintah dijalankan dari folder utama proyek API.

## Kebutuhan

- Go 1.26 (disarankan 1.26.11 atau lebih baru)
- Akses ke database SIMRS Khanza (lihat [simrs.md](simrs.md) untuk user database)
- Docker (opsional, untuk deploy dan `make sqlc`)

## 1. Konfigurasi

```bash
cp .env.example .env
```

| Variabel | Bawaan | Keterangan |
|---|---|---|
| `APP_PORT` | `5000` | Port API |
| `APP_URL` | `http://localhost:5000` | Alamat API |
| `SIMRS_DB_HOST` | `127.0.0.1` | Host database SIMRS |
| `SIMRS_DB_PORT` | `3306` | Port database |
| `SIMRS_DB_USER` | — | **Wajib** |
| `SIMRS_DB_PASS` | — | Password |
| `SIMRS_DB_NAME` | — | **Wajib** |
| `SIMRS_DB_READ_ONLY` | `true` | Isi `false` untuk mengaktifkan endpoint tulis |
| `CLIENTS_FILE` | `storage/clients/clients.json` | Daftar aplikasi klien |
| `TRUSTED_PROXIES` | kosong | IP reverse proxy, dipisah koma |
| `RATE_LIMIT_PER_IP` | `300` | Request per menit per IP |
| `LOG_DIR` | `storage/log` | Folder log |
| `LOG_CONSOLE` | `true` | Tampilkan log di konsol |
| `LOG_SQL` | `true` | Catat query SQL (parameter disamarkan) |
| `AUDIT_RETENTION_DAYS` | `365` | Lama menyimpan log audit |

## 2. Daftarkan aplikasi klien

Aplikasi klien membuat key pair, lalu menyerahkan **public key** saja:

```bash
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out private.pem
openssl pkey -in private.pem -pubout -out public.pem
```

Di server API, simpan public key ke `storage/clients/keys/`, lalu buat `storage/clients/clients.json`:

```json
{
  "clients": [
    {
      "client_id": "TICKET_APPS",
      "name": "Aplikasi Tiket IT",
      "public_key_file": "keys/ticket.pem",
      "scopes": ["barang_nonmedis.read"],
      "active": true
    }
  ]
}
```

Periksa:

```bash
go run . client:check
```

Daftar scope ada di [feature.md](feature.md).

## 3. Jalankan

```bash
go run .        # atau: make run
make dev        # auto-reload, butuh air
```

Cek:

```bash
curl http://localhost:5000/health
```

Untuk mengetes endpoint yang butuh tanda tangan, pakai skrip bash di
[docs/auth.md](docs/auth.md).

## 4. Build

```bash
make build      # menghasilkan binary ./api
./api client:check
./api
```

Jalankan dari folder utama proyek agar `api-docs/` dan `storage/` ditemukan.

## 5. Docker

```bash
docker build --pull -t api-simrs .
```

File compose tidak ikut git. Buat `docker-compose.yml` di server:

```yaml
services:
  api-simrs:
    image: api-simrs
    build: .
    restart: unless-stopped
    env_file: .env
    ports:
      - "5000:5000"
    volumes:
      - ./storage/clients:/app/storage/clients:ro
      - ./storage/log:/app/storage/log
```

Folder `storage/log` harus bisa ditulis oleh uid `10001`:

```bash
sudo chown -R 10001 storage/log
docker compose up -d --build
docker compose exec api-simrs ./api client:check
```

## Tes

```bash
go vet ./... && go test ./...
```

## Masalah umum

| Gejala | Penyebab / solusi |
|---|---|
| `environment belum diisi` | Isi `SIMRS_DB_USER` dan `SIMRS_DB_NAME` |
| Server tidak jalan, error daftar client | `clients.json` tidak ada atau salah tulis |
| `/health` menjawab 503 | Database SIMRS tidak bisa dihubungi |
| 401 | Tanda tangan salah, jam server selisih lebih dari 5 menit, nonce dipakai ulang, atau client nonaktif |
| 403 | Client belum punya scope yang dibutuhkan |
| 503 pada endpoint tulis | `SIMRS_DB_READ_ONLY` masih `true` |
