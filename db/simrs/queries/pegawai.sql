-- Data pegawai untuk validasi NIP dan pencarian. NIP pegawai = pegawai.nik.
-- petugas: terdaftar di tabel petugas dengan status '1' (syarat transaksi seperti stok keluar).

-- name: ListPegawai :many
SELECT pg.nik, pg.nama, pg.jbtn, pg.departemen, d.nama AS nama_departemen, pg.stts_aktif,
       (p.nip IS NOT NULL) AS petugas
FROM pegawai pg
LEFT JOIN departemen d ON d.dep_id = pg.departemen
LEFT JOIN petugas p ON p.nip = pg.nik AND p.status = '1'
WHERE (pg.nik = sqlc.arg(nik) OR pg.nama LIKE sqlc.arg(nama_pola))
  AND (sqlc.arg(semua) = '1' OR pg.stts_aktif <> 'KELUAR')
ORDER BY pg.nama, pg.nik
LIMIT ? OFFSET ?;

-- name: CountPegawai :one
SELECT COUNT(*)
FROM pegawai pg
WHERE (pg.nik = sqlc.arg(nik) OR pg.nama LIKE sqlc.arg(nama_pola))
  AND (sqlc.arg(semua) = '1' OR pg.stts_aktif <> 'KELUAR');

-- name: GetPegawai :one
SELECT pg.nik, pg.nama, pg.jbtn, pg.departemen, d.nama AS nama_departemen, pg.stts_aktif,
       (p.nip IS NOT NULL) AS petugas
FROM pegawai pg
LEFT JOIN departemen d ON d.dep_id = pg.departemen
LEFT JOIN petugas p ON p.nip = pg.nik AND p.status = '1'
WHERE pg.nik = ?;

-- name: ListNamaPegawai :many
SELECT nik, nama FROM pegawai WHERE nik IN (sqlc.slice(nik));
