[Beranda](readme.md) · [Fitur](feature.md) · [SIMRS](simrs.md) · [Cara Menjalankan](run.md) · [Rilis](release.md)

# Catatan Rilis

## Rilis awal — 3 Desember 2026

### Fitur

- Autentikasi tanda tangan request dengan key pair (RSA, EC P-256, Ed25519), tanpa JWT.
- Public key bisa berformat PEM, SSH2 (PuTTYgen), atau OpenSSH.
- Pendaftaran client lewat `clients.json`, berlaku tanpa restart, dengan perintah `client:check`.
- Hak akses per scope.
- Barang non-medis: daftar, per jenis, detail, jenis, satuan, tambah, ubah, hapus (soft delete), pulihkan.
- Stok keluar non-medis: riwayat dan pencatatan.
- Stock opname non-medis: riwayat, pencatatan, detail, dan koreksi.
- Pegawai: daftar dan detail (hanya baca, tanpa data pribadi).
- Health check, dokumentasi OpenAPI, rate limit, log, dan audit akses.

### Yang perlu disiapkan saat memasang

- User database dengan hak sesuai [simrs.md](simrs.md).
- Scope untuk tiap aplikasi klien di `clients.json`.
- `SIMRS_DB_READ_ONLY=false` bila endpoint tulis akan dipakai.

### Keterbatasan

- Stok keluar dan stock opname tidak membuat jurnal akuntansi.
- Ubah stok lewat data barang tidak tercatat di kartu stok.
- Barang dengan stok pecahan tidak bisa diopname lewat API.
- Hasil opname dari API belum dibandingkan dengan hasil opname aplikasi Khanza.
- Pencegahan replay disimpan di memori: direset saat restart dan tidak dibagi antar instance.
