-- Stock opname barang non-medis (ipsrsopname + stok barang + kartu stok).
-- Penyimpanan dijalankan dalam satu transaksi, memakai LockBarangNonMedis dan SetStokBarangNonMedis
-- dari stok_keluar_nonmedis.sql. Jurnal akuntansi TIDAK dibuat.

-- name: CreateStokOpname :exec
INSERT INTO ipsrsopname
  (kode_brng, h_beli, tanggal, stok, `real`, selisih, nomihilang, lebih, nomilebih, keterangan)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: CreateRiwayatOpname :exec
INSERT INTO ipsrs_riwayat_barang
  (kode_brng, stok_awal, masuk, keluar, stok_akhir, posisi, tanggal, jam, petugas, status)
VALUES (sqlc.arg(kode_brng), sqlc.arg(stok_awal), sqlc.arg(masuk), sqlc.arg(keluar), sqlc.arg(stok_akhir),
        'Opname', CURDATE(), CURTIME(), sqlc.arg(petugas), 'Simpan');

-- name: CountStokOpname :one
SELECT COUNT(*)
FROM ipsrsopname o
JOIN ipsrsbarang b ON b.kode_brng = o.kode_brng
WHERE o.tanggal BETWEEN sqlc.arg(dari) AND sqlc.arg(sampai)
  AND IFNULL(b.jenis, '') LIKE sqlc.arg(jenis_pola);

-- name: ListStokOpname :many
SELECT o.kode_brng, b.nama_brng, b.kode_sat, o.tanggal, o.h_beli, o.stok, o.`real`, o.selisih,
       o.nomihilang, o.lebih, o.nomilebih, o.keterangan
FROM ipsrsopname o
JOIN ipsrsbarang b ON b.kode_brng = o.kode_brng
WHERE o.tanggal BETWEEN sqlc.arg(dari) AND sqlc.arg(sampai)
  AND IFNULL(b.jenis, '') LIKE sqlc.arg(jenis_pola)
ORDER BY o.tanggal DESC, b.nama_brng, o.kode_brng
LIMIT ? OFFSET ?;

-- name: GetStokOpname :one
SELECT o.kode_brng, b.nama_brng, b.kode_sat, o.tanggal, o.h_beli, o.stok, o.`real`, o.selisih,
       o.nomihilang, o.lebih, o.nomilebih, o.keterangan, b.stok AS stok_sekarang, b.status,
       (SELECT COUNT(*) FROM ipsrsopname n WHERE n.kode_brng = o.kode_brng AND n.tanggal > o.tanggal) AS sesudah
FROM ipsrsopname o
JOIN ipsrsbarang b ON b.kode_brng = o.kode_brng
WHERE o.kode_brng = sqlc.arg(kode_brng) AND o.tanggal = sqlc.arg(tanggal);

-- name: LockStokOpname :one
SELECT kode_brng, h_beli, tanggal, stok, `real`, selisih, nomihilang, lebih, nomilebih, keterangan
FROM ipsrsopname
WHERE kode_brng = sqlc.arg(kode_brng) AND tanggal = sqlc.arg(tanggal)
FOR UPDATE;

-- name: CountStokOpnameSesudah :one
SELECT COUNT(*) FROM ipsrsopname WHERE kode_brng = sqlc.arg(kode_brng) AND tanggal > sqlc.arg(tanggal);

-- name: UpdateStokOpname :exec
UPDATE ipsrsopname
SET `real` = ?, selisih = ?, nomihilang = ?, lebih = ?, nomilebih = ?, keterangan = ?
WHERE kode_brng = ? AND tanggal = ?;
