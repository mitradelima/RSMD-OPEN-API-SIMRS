// Package model data pegawai SIMRS yang dikirim ke klien. Data pribadi (KTP, alamat, tanggal
// lahir, gaji, rekening) sengaja tidak dibaca.
package model

type Pegawai struct {
	NIP        string      `json:"nip"`
	Nama       string      `json:"nama"`
	Jabatan    string      `json:"jabatan"`
	Departemen *Departemen `json:"departemen"`
	Status     string      `json:"status"`  // stts_aktif: AKTIF, CUTI, KELUAR, TENAGA LUAR
	Aktif      bool        `json:"aktif"`   // status bukan KELUAR
	Petugas    bool        `json:"petugas"` // boleh tercatat sebagai petugas transaksi
}

type Departemen struct {
	Kode string `json:"kode"`
	Nama string `json:"nama"`
}

// Filter parameter daftar pegawai (dari query string).
type Filter struct {
	Cari    string // NIP persis atau potongan nama
	Status  string // aktif (default, tanpa yang KELUAR) atau semua
	Page    int
	PerPage int
}
