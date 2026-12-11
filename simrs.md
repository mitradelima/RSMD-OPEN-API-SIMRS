[Beranda](readme.md) · [Fitur](feature.md) · [SIMRS](simrs.md) · [Cara Menjalankan](run.md) · [Rilis](release.md)

# Integrasi SIMRS Khanza

API ini bekerja langsung di atas database SIMRS Khanza (MariaDB 10.3).

## Prinsip

- **Skema Khanza tidak diubah.** Tidak ada migrasi, tabel tambahan, atau database milik API.
- **Bawaannya hanya baca.** `SIMRS_DB_READ_ONLY=true` membuat semua endpoint tulis menjawab `503`.
- **Tidak pernah `DELETE`.** Menghapus barang berarti `status = '0'`, dan bisa dipulihkan.
- **Hanya kolom yang perlu.** Data pribadi pegawai dan petugas tidak dibaca.
- Tabel Khanza kebanyakan `latin1`, jadi teks dengan karakter di luar latin1 ditolak.

## Tabel yang dipakai

| Tabel | Dipakai untuk | Akses |
|---|---|---|
| `ipsrsbarang` | Barang non-medis dan stoknya | baca, tambah, ubah |
| `ipsrsjenisbarang` | Jenis barang | baca |
| `kodesatuan` | Satuan | baca |
| `ipsrspengeluaran` | Kepala transaksi stok keluar | baca, tambah |
| `ipsrsdetailpengeluaran` | Rincian stok keluar | baca, tambah |
| `ipsrsopname` | Stock opname | baca, tambah, ubah |
| `ipsrs_riwayat_barang` | Kartu stok | tambah |
| `pegawai` | Data pegawai, validasi NIP | baca |
| `departemen` | Nama departemen | baca |
| `petugas` | Validasi petugas transaksi | baca |

## Yang terjadi saat menulis

Setiap transaksi di bawah berjalan utuh: bila satu langkah gagal, semuanya dibatalkan.

**Tambah/ubah barang**
Menulis `ipsrsbarang` saja. Perubahan stok lewat jalur ini tidak tercatat di kartu stok.

**Stok keluar**
1. Simpan `ipsrspengeluaran`.
2. Simpan `ipsrsdetailpengeluaran`.
3. Kurangi `ipsrsbarang.stok`.
4. Catat `ipsrs_riwayat_barang` (posisi `Stok Keluar`).

**Stock opname**
1. Simpan `ipsrsopname`.
2. Samakan `ipsrsbarang.stok` dengan hasil hitung fisik.
3. Catat `ipsrs_riwayat_barang` (posisi `Opname`).

> **Penting:** API **tidak membuat jurnal akuntansi** untuk stok keluar maupun stock opname.

## Syarat NIP petugas

NIP yang dikirim aplikasi klien harus:
1. ada di tabel `pegawai`,
2. belum berstatus `KELUAR`,
3. terdaftar sebagai petugas aktif di tabel `petugas`.

## User database

Pakai user MariaDB khusus dengan hak sesempit mungkin. Ganti `sik` dengan nama database SIMRS.

```sql
CREATE USER 'api_simrs'@'%' IDENTIFIED BY 'GANTI_PASSWORD';

-- baca
GRANT SELECT ON sik.ipsrsbarang            TO 'api_simrs'@'%';
GRANT SELECT ON sik.ipsrsjenisbarang       TO 'api_simrs'@'%';
GRANT SELECT ON sik.kodesatuan             TO 'api_simrs'@'%';
GRANT SELECT ON sik.ipsrspengeluaran       TO 'api_simrs'@'%';
GRANT SELECT ON sik.ipsrsdetailpengeluaran TO 'api_simrs'@'%';
GRANT SELECT ON sik.ipsrsopname            TO 'api_simrs'@'%';
GRANT SELECT ON sik.pegawai                TO 'api_simrs'@'%';
GRANT SELECT ON sik.departemen             TO 'api_simrs'@'%';
GRANT SELECT ON sik.petugas                TO 'api_simrs'@'%';

-- tulis (lewati bila API hanya untuk membaca)
GRANT INSERT, UPDATE ON sik.ipsrsbarang            TO 'api_simrs'@'%';
GRANT INSERT         ON sik.ipsrspengeluaran       TO 'api_simrs'@'%';
GRANT INSERT         ON sik.ipsrsdetailpengeluaran TO 'api_simrs'@'%';
GRANT INSERT, UPDATE ON sik.ipsrsopname            TO 'api_simrs'@'%';
GRANT INSERT         ON sik.ipsrs_riwayat_barang   TO 'api_simrs'@'%';
```

Jangan beri hak `DELETE`.

## Menambah data SIMRS lain

Endpoint ditambah satu per satu sesuai kebutuhan. Hanya `CREATE TABLE` yang disalin ke
`db/simrs/schema/`, tidak pernah baris data. Langkahnya ada di
[docs/menambah-endpoint.md](docs/menambah-endpoint.md).
