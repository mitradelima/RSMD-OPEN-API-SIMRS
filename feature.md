[Beranda](readme.md) · [Fitur](feature.md) · [SIMRS](simrs.md) · [Cara Menjalankan](run.md) · [Rilis](release.md)

# Fitur

Semua endpoint `/api/v1/*` wajib ditandatangani ([panduan auth](docs/auth.md))
dan membutuhkan scope yang sesuai. Rincian request/response ada di `/api-docs`.

## Umum

| Method | Path | Scope | Keterangan |
|---|---|---|---|
| GET | `/health` | tanpa auth | Status koneksi ke SIMRS |
| GET | `/api-docs` | tanpa auth | Dokumentasi OpenAPI (Scalar) |
| GET | `/api/v1/me` | cukup tanda tangan | Tes koneksi: client dan scope yang dikenali |

## Barang non-medis

| Method | Path | Scope | Keterangan |
|---|---|---|---|
| GET | `/api/v1/barang-nonmedis` | `barang_nonmedis.read` | Daftar barang |
| GET | `/api/v1/barang-nonmedis/jenis` | `barang_nonmedis.read` | Daftar jenis + jumlah barang aktif |
| GET | `/api/v1/barang-nonmedis/jenis/{jenis}` | `barang_nonmedis.read` | Barang dalam satu jenis |
| GET | `/api/v1/barang-nonmedis/satuan` | `barang_nonmedis.read` | Daftar satuan |
| GET | `/api/v1/barang-nonmedis/{kode}` | `barang_nonmedis.read` | Detail barang |
| POST | `/api/v1/barang-nonmedis` | `barang_nonmedis.write` | Tambah barang |
| PUT | `/api/v1/barang-nonmedis/{kode}` | `barang_nonmedis.write` | Ubah barang |
| DELETE | `/api/v1/barang-nonmedis/{kode}` | `barang_nonmedis.write` | Hapus (soft delete) |
| POST | `/api/v1/barang-nonmedis/{kode}/restore` | `barang_nonmedis.write` | Pulihkan barang |

Filter daftar: `cari`, `jenis`, `status` (`aktif` bawaan, `nonaktif`, `semua`), `page`, `per_page` (maks. 100).

Isi body tambah/ubah:

```json
{ "nama": "Kertas A4", "kode_satuan": "RIM", "kode_jenis": null, "stok": 10, "harga": 50000 }
```

- Kode barang dibuat otomatis (`B00001`, `B00002`, ...) dan tidak bisa diubah.
- Stok ditulis langsung ke data barang, **tanpa** riwayat transaksi.

## Stok keluar non-medis

| Method | Path | Scope | Keterangan |
|---|---|---|---|
| GET | `/api/v1/stok-keluar-nonmedis` | `stok_keluar_nonmedis.read` | Riwayat pengeluaran |
| POST | `/api/v1/stok-keluar-nonmedis` | `stok_keluar_nonmedis.write` | Catat pengeluaran |

Filter riwayat: `jenis`, `dari`, `sampai` (`YYYY-MM-DD`), `page`, `per_page`.

```json
{
  "nip": "123456",
  "tanggal": "2026-12-11",
  "keterangan": "Kebutuhan ruang IT",
  "items": [{ "kode_barang": "B00001", "jumlah": 2 }]
}
```

- Nomor transaksi `SKNM` + `yymmdd` + 3 digit.
- `tanggal` boleh dikosongkan (hari ini), tidak boleh di masa depan.
- 1–50 barang per transaksi; ditolak bila stok tidak cukup.
- Harga dan satuan diambil dari data barang.

## Stock opname non-medis

| Method | Path | Scope | Keterangan |
|---|---|---|---|
| GET | `/api/v1/stok-opname-nonmedis` | `stok_opname_nonmedis.read` | Riwayat opname |
| POST | `/api/v1/stok-opname-nonmedis` | `stok_opname_nonmedis.write` | Catat opname hari ini |
| GET | `/api/v1/stok-opname-nonmedis/{kode}/{tanggal}` | `stok_opname_nonmedis.read` | Detail satu opname |
| PUT | `/api/v1/stok-opname-nonmedis/{kode}/{tanggal}` | `stok_opname_nonmedis.write` | Koreksi opname |

Catat opname:

```json
{
  "nip": "123456",
  "keterangan": "Opname bulanan",
  "items": [{ "kode_barang": "B00001", "real": 8, "stok_sistem": 10 }]
}
```

- Tanggal selalu hari ini, satu barang hanya bisa diopname sekali sehari.
- `stok_sistem` harus sama dengan stok saat ini; bila sudah berubah, ditolak.
- Barang dengan stok pecahan harus diopname lewat aplikasi Khanza.

Koreksi opname:

```json
{ "nip": "123456", "keterangan": "Salah hitung", "real": 9, "real_lama": 8 }
```

- Hanya opname **terbaru** tiap barang yang bisa dikoreksi.
- Stok digeser sebesar perubahan hasil fisik, sehingga transaksi sesudahnya tetap terhitung.

## Pegawai (hanya baca)

| Method | Path | Scope | Keterangan |
|---|---|---|---|
| GET | `/api/v1/pegawai` | `pegawai.read` | Daftar pegawai |
| GET | `/api/v1/pegawai/{nip}` | `pegawai.read` | Detail pegawai |

Filter: `cari`, `status` (`aktif` bawaan, `semua`), `page`, `per_page`.
Data pribadi (KTP, alamat, tanggal lahir, gaji, rekening) tidak dibaca.

## Format response

```json
{ "status": "success", "code": 200, "message": "success", "data": {} }
```

Daftar berhalaman:

```json
{ "items": [], "meta": { "current_page": 1, "per_page": 20, "total": 0, "last_page": 0 } }
```

## Keamanan dan pencatatan

- Tanda tangan RSA (min. 2048 bit), EC P-256, atau Ed25519.
- Selisih waktu maksimal 5 menit, nonce sekali pakai.
- Daftar client bisa diubah tanpa restart.
- Rate limit per IP (bawaan 300 request/menit).
- Log aplikasi, HTTP, SQL, dan audit akses, dikorelasikan dengan `X-Request-Id`.
