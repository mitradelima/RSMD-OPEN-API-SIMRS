-- Stok keluar barang non-medis (ipsrspengeluaran + rincian + kartu stok).
-- Semua query ini dijalankan di dalam satu transaksi. Jurnal akuntansi TIDAK dibuat.

-- Baris barang dikunci sampai transaksi selesai supaya stok tidak dipakai dua kali.
-- name: LockBarangNonMedis :one
SELECT kode_brng, nama_brng, kode_sat, stok, harga, status
FROM ipsrsbarang
WHERE kode_brng = ?
FOR UPDATE;

-- Nomor urut terakhir untuk pola SKNM + yymmdd + 3 digit.
-- name: LastNomorStokKeluar :one
SELECT CAST(IFNULL(MAX(CAST(RIGHT(no_keluar, 3) AS UNSIGNED)), 0) AS SIGNED) AS nomor
FROM ipsrspengeluaran
WHERE no_keluar LIKE sqlc.arg(pola);

-- name: CreateStokKeluar :exec
INSERT INTO ipsrspengeluaran (no_keluar, tanggal, nip, keterangan)
VALUES (?, ?, ?, ?);

-- name: CreateDetailStokKeluar :exec
INSERT INTO ipsrsdetailpengeluaran (no_keluar, kode_brng, kode_sat, jumlah, harga, total)
VALUES (?, ?, ?, ?, ?, ?);

-- name: SetStokBarangNonMedis :exec
UPDATE ipsrsbarang SET stok = ? WHERE kode_brng = ?;

-- name: CreateRiwayatStokKeluar :exec
INSERT INTO ipsrs_riwayat_barang
  (kode_brng, stok_awal, masuk, keluar, stok_akhir, posisi, tanggal, jam, petugas, status)
VALUES (sqlc.arg(kode_brng), sqlc.arg(stok_awal), 0, sqlc.arg(keluar), sqlc.arg(stok_akhir),
        'Stok Keluar', CURDATE(), CURTIME(), sqlc.arg(petugas), 'Simpan');

-- Riwayat: transaksi yang punya minimal satu barang dari jenis yang diminta ('%' = semua).
-- name: CountStokKeluar :one
SELECT COUNT(*)
FROM ipsrspengeluaran k
WHERE k.tanggal BETWEEN sqlc.arg(dari) AND sqlc.arg(sampai)
  AND EXISTS (SELECT 1 FROM ipsrsdetailpengeluaran d
              JOIN ipsrsbarang b ON b.kode_brng = d.kode_brng
              WHERE d.no_keluar = k.no_keluar AND IFNULL(b.jenis, '') LIKE sqlc.arg(jenis_pola));

-- name: ListStokKeluar :many
SELECT k.no_keluar, k.tanggal, k.nip, k.keterangan
FROM ipsrspengeluaran k
WHERE k.tanggal BETWEEN sqlc.arg(dari) AND sqlc.arg(sampai)
  AND EXISTS (SELECT 1 FROM ipsrsdetailpengeluaran d
              JOIN ipsrsbarang b ON b.kode_brng = d.kode_brng
              WHERE d.no_keluar = k.no_keluar AND IFNULL(b.jenis, '') LIKE sqlc.arg(jenis_pola))
ORDER BY k.tanggal DESC, k.no_keluar DESC
LIMIT ? OFFSET ?;

-- name: ListDetailStokKeluar :many
SELECT d.no_keluar, d.kode_brng, b.nama_brng, d.kode_sat, d.jumlah, d.harga, d.total
FROM ipsrsdetailpengeluaran d
JOIN ipsrsbarang b ON b.kode_brng = d.kode_brng
WHERE d.no_keluar IN (sqlc.slice(no_keluar))
  AND IFNULL(b.jenis, '') LIKE sqlc.arg(jenis_pola)
ORDER BY d.no_keluar, d.kode_brng;
