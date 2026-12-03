package model

// StokOpnameInput body POST /stok-opname-nonmedis. Tanggal selalu hari ini (stok yang dibandingkan
// adalah stok saat ini); harga dan selisih dihitung server.
type StokOpnameInput struct {
	NIP        string                `json:"nip"` // petugas aktif di SIMRS
	Keterangan string                `json:"keterangan"`
	Items      []StokOpnameItemInput `json:"items"`
}

type StokOpnameItemInput struct {
	KodeBarang string `json:"kode_barang"`
	// Real stok hasil hitung fisik.
	Real *int `json:"real"`
	// StokSistem stok yang dilihat saat menghitung; bila sudah berubah, penyimpanan ditolak.
	StokSistem *int `json:"stok_sistem"`
}

// StokOpnameResult jawaban pencatatan.
type StokOpnameResult struct {
	Tanggal string       `json:"tanggal"`
	NIP     string       `json:"nip"`
	Petugas string       `json:"petugas"`
	Items   []StokOpname `json:"items"`
}

// StokOpname satu barang yang diopname pada satu tanggal.
type StokOpname struct {
	KodeBarang  string  `json:"kode_barang"`
	Nama        string  `json:"nama"`
	KodeSatuan  string  `json:"kode_satuan"`
	Tanggal     string  `json:"tanggal"`
	Harga       float64 `json:"harga"`
	Stok        int     `json:"stok"` // menurut sistem
	Real        int     `json:"real"` // hasil hitung fisik
	Selisih     int     `json:"selisih"`
	NilaiHilang float64 `json:"nilai_hilang"`
	Lebih       int     `json:"lebih"`
	NilaiLebih  float64 `json:"nilai_lebih"`
	Keterangan  string  `json:"keterangan"`
}

// StokOpnameKoreksiInput body PUT /stok-opname-nonmedis/{kode}/{tanggal}.
type StokOpnameKoreksiInput struct {
	NIP        string `json:"nip"` // petugas aktif yang mengoreksi
	Keterangan string `json:"keterangan"`
	Real       *int   `json:"real"`
	// RealLama hasil fisik yang dilihat saat membuka form; bila sudah diubah orang lain, ditolak.
	RealLama *int `json:"real_lama"`
}

// StokOpnameDetail satu opname beserta keadaan barangnya sekarang.
type StokOpnameDetail struct {
	StokOpname
	StokSekarang float64 `json:"stok_sekarang"`
	BisaDiubah   bool    `json:"bisa_diubah"`
	Alasan       string  `json:"alasan"` // kenapa tidak bisa diubah
}

// StokOpnameFilter parameter riwayat (dari query string).
type StokOpnameFilter struct {
	Jenis   string
	Dari    string // YYYY-MM-DD
	Sampai  string // YYYY-MM-DD
	Page    int
	PerPage int
}
