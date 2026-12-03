-- Barang non-medis (IPSRS) beserta satuan dan jenisnya.
-- Filter berupa pola LIKE yang disusun service ('%' = semua); nilai dari user sudah di-escape.
-- status: '1' aktif, '0' sudah dihapus di Khanza.

-- name: ListBarangNonMedis :many
SELECT b.kode_brng, b.nama_brng, b.stok, b.harga, b.status,
       b.kode_sat, s.satuan, b.jenis, j.nm_jenis
FROM ipsrsbarang b
LEFT JOIN kodesatuan s ON s.kode_sat = b.kode_sat
LEFT JOIN ipsrsjenisbarang j ON j.kd_jenis = b.jenis
WHERE (b.kode_brng = sqlc.arg(kode) OR b.nama_brng LIKE sqlc.arg(nama_pola))
  AND IFNULL(b.jenis, '') LIKE sqlc.arg(jenis_pola)
  AND b.status LIKE sqlc.arg(status_pola)
ORDER BY b.kode_brng DESC -- kode terbesar (terbaru) di atas
LIMIT ? OFFSET ?;

-- name: CountBarangNonMedis :one
SELECT COUNT(*)
FROM ipsrsbarang b
WHERE (b.kode_brng = sqlc.arg(kode) OR b.nama_brng LIKE sqlc.arg(nama_pola))
  AND IFNULL(b.jenis, '') LIKE sqlc.arg(jenis_pola)
  AND b.status LIKE sqlc.arg(status_pola);

-- name: GetBarangNonMedis :one
SELECT b.kode_brng, b.nama_brng, b.stok, b.harga, b.status,
       b.kode_sat, s.satuan, b.jenis, j.nm_jenis
FROM ipsrsbarang b
LEFT JOIN kodesatuan s ON s.kode_sat = b.kode_sat
LEFT JOIN ipsrsjenisbarang j ON j.kd_jenis = b.jenis
WHERE b.kode_brng = ?;

-- name: ListJenisBarangNonMedis :many
SELECT j.kd_jenis, j.nm_jenis, COUNT(b.kode_brng) AS jumlah_barang
FROM ipsrsjenisbarang j
LEFT JOIN ipsrsbarang b ON b.jenis = j.kd_jenis AND b.status = '1'
GROUP BY j.kd_jenis, j.nm_jenis
ORDER BY j.nm_jenis;

-- name: ListSatuan :many
SELECT kode_sat, satuan FROM kodesatuan ORDER BY satuan;

-- name: CountSatuan :one
SELECT COUNT(*) FROM kodesatuan WHERE kode_sat = ?;

-- name: CountJenisBarangNonMedis :one
SELECT COUNT(*) FROM ipsrsjenisbarang WHERE kd_jenis = ?;

-- Stok diisi langsung oleh klien (keputusan user 2026-12-01), tanpa riwayat transaksi IPSRS.
-- name: CreateBarangNonMedis :exec
INSERT INTO ipsrsbarang (kode_brng, nama_brng, kode_sat, jenis, stok, harga, status)
VALUES (?, ?, ?, ?, ?, ?, '1');

-- name: UpdateBarangNonMedis :exec
UPDATE ipsrsbarang SET nama_brng = ?, kode_sat = ?, jenis = ?, stok = ?, harga = ?
WHERE kode_brng = ?;

-- Soft delete: status '0' (sama seperti hapus di Khanza), pulihkan: status '1'.
-- name: SetStatusBarangNonMedis :exec
UPDATE ipsrsbarang SET status = ? WHERE kode_brng = ?;

-- name: GetJenisBarangNonMedis :one
SELECT kd_jenis, nm_jenis FROM ipsrsjenisbarang WHERE kd_jenis = ?;

-- Nomor terakhir kode berformat B + angka (B00001, B00002, ...), sama seperti penomoran Khanza.
-- name: LastKodeBarangNonMedis :one
SELECT CAST(IFNULL(MAX(CAST(SUBSTRING(kode_brng, 2) AS UNSIGNED)), 0) AS SIGNED) AS nomor
FROM ipsrsbarang
WHERE kode_brng REGEXP '^B[0-9]+$';
