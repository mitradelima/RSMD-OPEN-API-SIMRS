# Menambah endpoint SIMRS

Endpoint dibuat **satu per satu sesuai kebutuhan nyata**, bukan dibuka semua sekaligus.

## Langkah

1. **Skema** — salin `CREATE TABLE` tabel yang dipakai saja dari dump skema Khanza ke
   `db/simrs/schema/<tabel>.sql`. Jangan salin baris `INSERT` (data).
2. **Query** — tulis query `SELECT` di `db/simrs/queries/<modul>.sql`:
   - pilih kolom yang dibutuhkan saja (jangan `SELECT *` untuk tabel pasien),
   - selalu pakai `LIMIT` untuk daftar.
3. **Generate** — buka komentar blok SIMRS di `sqlc.yaml` (sekali saja), lalu `make sqlc`.
   Hasilnya di `internal/simrs` (jangan diedit manual).
4. **Modul** — buat `internal/modules/<modul>/{handler,service,repository,model}` + `module.go`,
   pola sama dengan modul lain (handler → service → repository).
   - Model response memakai nama field yang rapi (snake_case Inggris/Indonesia konsisten),
     dan menerjemahkan nilai khas Khanza (mis. `status '0'/'1'` → `aktif: true/false`,
     `hari_kerja 'AKHAD'` → `MINGGU`).
5. **Daftarkan** di `internal/modules/modules.go`: buat modulnya di `Bootstrap`, lalu
   `m.Poliklinik.Register(protected)` di `Register`. Di modulnya pasang scope:
   ```go
   g.Get("/", middleware.RequireScope("poli.read"), m.handler.List)
   ```
   Format scope: `<sumber>.<aksi>`, mis. `poli.read`, `jadwal_dokter.read`.
6. **Dokumentasi** — tambahkan path-nya di `api-docs/openapi.json`.
7. **Test** — `test/modules/<modul>/`.
8. **Beri akses** hanya ke aplikasi yang meminta: tambahkan scope di `scopes` client tersebut
   pada `storage/clients/clients.json`, lalu cek dengan `./api client:check`.

## Aturan data sensitif

- Data pasien (NIK, nama ibu, alamat, telepon, diagnosis) hanya lewat scope khusus,
  mis. `pasien.read`, dan hanya diberikan bila benar-benar perlu.
- Body response tidak pernah ditulis ke log; parameter SQL juga tidak.
- `audit-*.log` mencatat path + query setiap request, jadi termasuk data sensitif.
