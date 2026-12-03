// Package model data barang non-medis (IPSRS) yang dikirim ke klien.
// Nama kolom Khanza diterjemahkan ke nama yang lebih jelas; nilai '0'/'1' jadi boolean.
package model

// Barang satu baris ipsrsbarang beserta satuan (kodesatuan) dan jenisnya (ipsrsjenisbarang).
type Barang struct {
	Kode   string  `json:"kode"`
	Nama   string  `json:"nama"`
	Stok   float64 `json:"stok"`
	Harga  float64 `json:"harga"`
	Aktif  bool    `json:"aktif"`
	Satuan Satuan  `json:"satuan"`
	Jenis  *Jenis  `json:"jenis"` // null bila barang belum diberi jenis
}

type Satuan struct {
	Kode string `json:"kode"`
	Nama string `json:"nama"`
}

type Jenis struct {
	Kode string `json:"kode"`
	Nama string `json:"nama"`
}

// JenisRingkas jenis barang beserta jumlah barang aktif di dalamnya.
type JenisRingkas struct {
	Kode         string `json:"kode"`
	Nama         string `json:"nama"`
	JumlahBarang int    `json:"jumlah_barang_aktif"`
}

// BarangPerJenis daftar barang dalam satu jenis.
type BarangPerJenis struct {
	Jenis Jenis `json:"jenis"`
	Items any   `json:"items"`
	Meta  any   `json:"meta"`
}

// Status filter status barang.
type Status string

const (
	StatusAktif    Status = "aktif"
	StatusNonaktif Status = "nonaktif"
	StatusSemua    Status = "semua"
)

// BarangInput body tambah (POST) dan ubah (PUT). Kode dibuat otomatis saat tambah dan tidak bisa diubah;
// field kode hanya ada supaya bisa ditolak dengan pesan yang jelas.
type BarangInput struct {
	Kode       string   `json:"kode"`
	Nama       string   `json:"nama"`
	KodeSatuan string   `json:"kode_satuan"`
	KodeJenis  *string  `json:"kode_jenis"` // null / "" = tanpa jenis
	Stok       *float64 `json:"stok"`
	Harga      *float64 `json:"harga"`
}

// Filter parameter daftar barang (dari query string).
type Filter struct {
	Cari    string // kode persis atau potongan nama
	Jenis   string // kode jenis; kosong = semua
	Status  Status
	Page    int
	PerPage int
}
