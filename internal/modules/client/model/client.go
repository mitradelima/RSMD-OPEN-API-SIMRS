// Package model daftar aplikasi klien yang ditulis manual oleh admin.
//
// Isi folder klien (CLIENTS_FILE + public key-nya), di Docker di-mount read-only:
//
//	storage/clients/
//	├── clients.json
//	└── keys/
//	    └── ticket.pem      (public key, hasil: openssl pkey -in private.pem -pubout)
//
// clients.json:
//
//	{
//	  "clients": [
//	    {
//	      "client_id": "TICKET_APPS",
//	      "name": "Aplikasi Tiket IT",
//	      "public_key_file": "keys/ticket.pem",
//	      "scopes": ["barang_nonmedis.read"],
//	      "active": true
//	    }
//	  ]
//	}
package model

import "api-simrs/internal/shared/utils"

// File isi clients.json.
type File struct {
	Clients []Entry `json:"clients"`
}

// Entry satu aplikasi di clients.json.
type Entry struct {
	ClientID      string   `json:"client_id"`
	Name          string   `json:"name"`
	PublicKeyFile string   `json:"public_key_file"` // relatif terhadap folder clients.json
	Scopes        []string `json:"scopes"`
	Active        *bool    `json:"active"` // tidak ditulis = aktif
}

// Client entri yang sudah divalidasi, beserta public key yang sudah dibaca.
type Client struct {
	ClientID string
	Name     string
	KeyFile  string // path lengkap
	Key      utils.PublicKey
	KeyErr   error // file key hilang/rusak: client ini ditolak, client lain tetap jalan
	Scopes   []string
	Active   bool
}
