// Package client kontrak yang diekspos modul pegawai ke modul lain.
//
// Aturan: modul lain HANYA boleh mengimpor paket ini, tidak model/repository/service/handler modul
// pegawai. Paket ini tidak mengimpor apa pun dari modul pegawai; implementasinya disediakan modul
// pegawai dan dipasang di modules.Bootstrap.
package client

import "context"

// Pegawai data minimum pegawai yang boleh dipakai modul lain.
type Pegawai struct {
	NIP     string
	Nama    string
	Aktif   bool // bukan pegawai yang sudah keluar
	Petugas bool // terdaftar sebagai petugas aktif (tabel petugas)
}

type PegawaiClient interface {
	// FindByNIP found false bila NIP tidak ada.
	FindByNIP(ctx context.Context, nip string) (p Pegawai, found bool, err error)
	// Names nama per NIP; NIP yang tidak ada tidak ikut.
	Names(ctx context.Context, nips []string) (map[string]string, error)
}
