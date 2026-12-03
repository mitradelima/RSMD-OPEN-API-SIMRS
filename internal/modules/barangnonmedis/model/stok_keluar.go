package model

// Input body POST /stok-keluar-nonmedis. Harga dan satuan diambil dari data barang, bukan dari klien.
type StokKeluarInput struct {
	NIP        string                `json:"nip"`     // petugas aktif di SIMRS
	Tanggal    string                `json:"tanggal"` // YYYY-MM-DD, kosong = hari ini
	Keterangan string                `json:"keterangan"`
	Items      []StokKeluarItemInput `json:"items"`
}

type StokKeluarItemInput struct {
	KodeBarang string   `json:"kode_barang"`
	Jumlah     *float64 `json:"jumlah"`
}

// StokKeluar satu transaksi pengeluaran. Di riwayat, Items dan Total hanya memuat barang dari
// jenis yang diminta.
type StokKeluar struct {
	NoKeluar   string           `json:"no_keluar"`
	Tanggal    string           `json:"tanggal"`
	NIP        string           `json:"nip"`
	Petugas    string           `json:"petugas"` // nama pegawai
	Keterangan string           `json:"keterangan"`
	Items      []StokKeluarItem `json:"items"`
	Total      float64          `json:"total"`
}

type StokKeluarItem struct {
	KodeBarang string  `json:"kode_barang"`
	Nama       string  `json:"nama"`
	KodeSatuan string  `json:"kode_satuan"`
	Jumlah     float64 `json:"jumlah"`
	Harga      float64 `json:"harga"`
	Total      float64 `json:"total"`
	// StokAkhir hanya terisi pada jawaban pencatatan.
	StokAkhir *float64 `json:"stok_akhir,omitempty"`
}

// Filter parameter riwayat (dari query string).
type StokKeluarFilter struct {
	Jenis   string // kode jenis barang; kosong = semua
	Dari    string // YYYY-MM-DD
	Sampai  string // YYYY-MM-DD
	Page    int
	PerPage int
}
