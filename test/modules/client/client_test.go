package client_test

import (
	"api-simrs/internal/modules/client/repository"
	"api-simrs/test/testutil"
	"context"
	"path/filepath"
	"testing"
)

func TestLoadClients(t *testing.T) {
	dir := t.TempDir()
	path := testutil.WriteClients(t, dir,
		testutil.ClientSpec{ClientID: "TICKET_APPS", Name: "Aplikasi Tiket", PublicKey: testutil.NewKeyPair(t, "rsa").Public, Scopes: []string{"barang_nonmedis.read"}},
		testutil.ClientSpec{ClientID: "farmasi", Name: "Farmasi", PublicKey: testutil.NewKeyPair(t, "ec").Public, Inactive: true},
	)

	clients, err := repository.NewFileClientRepository(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) != 2 {
		t.Fatalf("= %d client, mau 2", len(clients))
	}
	ticket, farmasi := clients[0], clients[1]
	if ticket.Key.Alg != "RSA-SHA256" || ticket.KeyErr != nil || !ticket.Active || ticket.Scopes[0] != "barang_nonmedis.read" {
		t.Fatalf("ticket salah: %+v", ticket)
	}
	if farmasi.Key.Alg != "ECDSA-SHA256" || farmasi.Active {
		t.Fatalf("farmasi salah: %+v", farmasi)
	}
}

func TestActiveDefaultsToTrue(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(dir, "k.pem"), testutil.NewKeyPair(t, "ec").Public)
	path := filepath.Join(dir, "clients.json")
	testutil.WriteFile(t, path, `{"clients":[{"client_id":"TICKET_APPS","name":"Tiket","public_key_file":"k.pem"}]}`)

	clients, err := repository.NewFileClientRepository(path).Load()
	if err != nil || !clients[0].Active || len(clients[0].Scopes) != 0 {
		t.Fatalf("= %+v %v", clients, err)
	}
}

func TestInvalidFileRejected(t *testing.T) {
	key := testutil.NewKeyPair(t, "ec").Public
	cases := map[string]string{
		"bukan JSON":         `{"clients": [`,
		"field salah ketik":  `{"clients":[{"client_id":"A1","name":"G","public_key_file":"k.pem","scope":["a.read"]}]}`,
		"client_id kosong":   `{"clients":[{"name":"G","public_key_file":"k.pem"}]}`,
		"client_id berspasi": `{"clients":[{"client_id":"tiket apps","name":"G","public_key_file":"k.pem"}]}`,
		"tanpa nama":         `{"clients":[{"client_id":"A1","public_key_file":"k.pem"}]}`,
		"tanpa key":          `{"clients":[{"client_id":"A1","name":"G"}]}`,
		"key di luar folder": `{"clients":[{"client_id":"A1","name":"G","public_key_file":"../k.pem"}]}`,
		"key path absolut":   `{"clients":[{"client_id":"A1","name":"G","public_key_file":"/etc/k.pem"}]}`,
		"scope salah":        `{"clients":[{"client_id":"A1","name":"G","public_key_file":"k.pem","scopes":["poli"]}]}`,
		"client_id dobel":    `{"clients":[{"client_id":"A1","name":"G","public_key_file":"k.pem"},{"client_id":"A1","name":"H","public_key_file":"k.pem"}]}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			testutil.WriteFile(t, filepath.Join(dir, "k.pem"), key)
			path := filepath.Join(dir, "clients.json")
			testutil.WriteFile(t, path, content)
			if _, err := repository.NewFileClientRepository(path).Load(); err == nil {
				t.Fatal("seharusnya ditolak")
			}
		})
	}
	if _, err := repository.NewFileClientRepository(filepath.Join(t.TempDir(), "tidak-ada.json")).Load(); err == nil {
		t.Fatal("file tidak ada seharusnya error saat start")
	}
}

// Key rusak hanya mematikan client itu, bukan semua client.
func TestBadKeyOnlyDisablesThatClient(t *testing.T) {
	dir := t.TempDir()
	pair := testutil.NewKeyPair(t, "ec")
	cases := map[string]string{
		"private key": pair.Private,
		"RSA 1024":    testutil.NewKeyPair(t, "rsa1024").Public,
		"EC P-384":    testutil.NewKeyPair(t, "ec384").Public,
		"SSH2 rusak":  "---- BEGIN SSH2 PUBLIC KEY ----\nAAAA\n---- END SSH2 PUBLIC KEY ----\n",
		"teks biasa":  "bukan key",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := testutil.WriteClients(t, dir,
				testutil.ClientSpec{ClientID: "rusak", Name: "Rusak", PublicKey: content},
				testutil.ClientSpec{ClientID: "sehat", Name: "Sehat", PublicKey: pair.Public},
			)
			clients, err := repository.NewFileClientRepository(path).Load()
			if err != nil {
				t.Fatal(err)
			}
			if clients[0].KeyErr == nil || clients[1].KeyErr != nil {
				t.Fatalf("rusak=%v sehat=%v", clients[0].KeyErr, clients[1].KeyErr)
			}
		})
	}
}

// Admin mengedit file saat server jalan: perubahan langsung terbaca, file rusak diabaikan.
func TestHotReload(t *testing.T) {
	dir := t.TempDir()
	first := testutil.NewKeyPair(t, "ec")
	path := testutil.WriteClients(t, dir, testutil.ClientSpec{ClientID: "A1", Name: "A", PublicKey: first.Public})
	repo := repository.NewFileClientRepository(path)
	if _, err := repo.Load(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	testutil.WriteClients(t, dir,
		testutil.ClientSpec{ClientID: "A1", Name: "A", PublicKey: first.Public},
		testutil.ClientSpec{ClientID: "B2", Name: "B", PublicKey: first.Public},
	)
	if _, err := repo.FindByClientID(ctx, "B2"); err != nil {
		t.Fatalf("client baru belum terbaca: %v", err)
	}

	testutil.WriteFile(t, filepath.Join(dir, "keys", "A1.pem"), testutil.NewKeyPair(t, "rsa").Public)
	if c, _ := repo.FindByClientID(ctx, "A1"); c.Key.Alg != "RSA-SHA256" {
		t.Fatalf("key baru belum terbaca: %s", c.Key.Alg)
	}

	testutil.WriteFile(t, path, `{"clients": [ salah`)
	if _, err := repo.FindByClientID(ctx, "B2"); err != nil {
		t.Fatalf("file rusak seharusnya tidak menghapus daftar lama: %v", err)
	}

	testutil.WriteClients(t, dir, testutil.ClientSpec{ClientID: "A1", Name: "A", PublicKey: first.Public, Inactive: true})
	if c, _ := repo.FindByClientID(ctx, "A1"); c.Active {
		t.Fatal("perubahan active belum terbaca")
	}
	if _, err := repo.FindByClientID(ctx, "B2"); err != repository.ErrNotFound {
		t.Fatalf("client yang dihapus dari file masih ada: %v", err)
	}
}

// Public key format SSH2 (PuTTYgen) dan OpenSSH satu baris dibaca langsung, tanpa konversi.
func TestSSHPublicKeyFormats(t *testing.T) {
	for _, kind := range []string{"rsa", "ec", "ed25519"} {
		t.Run(kind, func(t *testing.T) {
			pair := testutil.NewKeyPair(t, kind)
			dir := t.TempDir()
			path := testutil.WriteClients(t, dir,
				testutil.ClientSpec{ClientID: "pem", Name: "PEM", PublicKey: pair.Public},
				testutil.ClientSpec{ClientID: "ssh2", Name: "SSH2", PublicKey: pair.SSH2Public(t)},
				testutil.ClientSpec{ClientID: "openssh", Name: "OpenSSH", PublicKey: pair.OpenSSHPublic(t)},
			)
			clients, err := repository.NewFileClientRepository(path).Load()
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range clients {
				if c.KeyErr != nil {
					t.Fatalf("%s: %v", c.ClientID, c.KeyErr)
				}
				if c.Key.Fingerprint != clients[0].Key.Fingerprint {
					t.Fatalf("%s fingerprint %s, mau %s", c.ClientID, c.Key.Fingerprint, clients[0].Key.Fingerprint)
				}
			}
		})
	}
}
