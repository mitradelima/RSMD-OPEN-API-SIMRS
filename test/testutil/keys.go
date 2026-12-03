package testutil

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"api-simrs/internal/shared/utils"
)

// KeyPair PEM private (PKCS#8) + public (PKIX), seperti hasil openssl.
type KeyPair struct {
	Private string
	Public  string
	signer  crypto.Signer
}

// NewKeyPair kind: rsa, rsa1024, ec, ec384, ed25519.
func NewKeyPair(t *testing.T, kind string) KeyPair {
	t.Helper()
	var signer crypto.Signer
	var err error
	switch kind {
	case "rsa":
		signer, err = rsa.GenerateKey(rand.Reader, 2048)
	case "rsa1024":
		signer, err = rsa.GenerateKey(rand.Reader, 1024)
	case "ec":
		signer, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case "ec384":
		signer, err = ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	case "ed25519":
		_, signer, err = ed25519.GenerateKey(rand.Reader)
	default:
		t.Fatalf("jenis key tidak dikenal: %s", kind)
	}
	if err != nil {
		t.Fatal(err)
	}
	priv, err := x509.MarshalPKCS8PrivateKey(signer)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		t.Fatal(err)
	}
	return KeyPair{
		Private: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv})),
		Public:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})),
		signer:  signer,
	}
}

// Sign tanda tangan base64 atas teks, dengan cara yang sama seperti klien (openssl_sign SHA-256).
func (k KeyPair) Sign(t *testing.T, message string) string {
	t.Helper()
	var sig []byte
	var err error
	if _, ok := k.signer.(ed25519.PrivateKey); ok {
		sig, err = k.signer.Sign(rand.Reader, []byte(message), crypto.Hash(0))
	} else {
		digest := sha256.Sum256([]byte(message))
		sig, err = k.signer.Sign(rand.Reader, digest[:], crypto.SHA256)
	}
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

var nonceCounter atomic.Int64

// SignedHeaders header X-* untuk satu request, waktu = at.
func (k KeyPair) SignedHeaders(t *testing.T, clientID, method, uri, body string, at time.Time) map[string]string {
	t.Helper()
	timestamp := strconv.FormatInt(at.Unix(), 10)
	nonce := "nonce-test-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "-" + strconv.FormatInt(nonceCounter.Add(1), 10)
	return map[string]string{
		"X-Client-Id": clientID,
		"X-Timestamp": timestamp,
		"X-Nonce":     nonce,
		"X-Signature": k.Sign(t, utils.SigningString(method, uri, timestamp, nonce, []byte(body))),
	}
}

// ClientSpec satu client untuk ditulis ke folder client test.
type ClientSpec struct {
	ClientID  string
	Name      string
	PublicKey string // PEM; ditulis ke keys/<client_id>.pem
	Scopes    []string
	Inactive  bool
}

// WriteClients menulis clients.json + keys/*.pem seperti yang dilakukan admin, lalu
// mengembalikan path clients.json. Memanggil ulang dengan dir yang sama menimpa isinya.
func WriteClients(t *testing.T, dir string, specs ...ClientSpec) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "keys"), 0o755); err != nil {
		t.Fatal(err)
	}
	entries := []map[string]any{}
	for _, s := range specs {
		keyFile := "keys/" + s.ClientID + ".pem"
		WriteFile(t, filepath.Join(dir, keyFile), s.PublicKey)
		entry := map[string]any{"client_id": s.ClientID, "name": s.Name, "public_key_file": keyFile, "scopes": s.Scopes}
		if s.Inactive {
			entry["active"] = false
		}
		entries = append(entries, entry)
	}
	raw, _ := json.MarshalIndent(map[string]any{"clients": entries}, "", "  ")
	path := filepath.Join(dir, "clients.json")
	WriteFile(t, path, string(raw))
	return path
}

var writeCounter atomic.Int64

// WriteFile menulis file lalu memajukan waktu modifikasinya, supaya perubahan beruntun
// di dalam test pasti terdeteksi walau resolusi jam file system kasar.
func WriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Duration(writeCounter.Add(1)) * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
}

// SSH2Public public key format SSH2 / RFC 4716 seperti hasil PuTTYgen, termasuk header
// Comment panjang yang bersambung dengan "\".
func (k KeyPair) SSH2Public(t *testing.T) string {
	t.Helper()
	b64 := base64.StdEncoding.EncodeToString(k.sshWire(t))
	var lines []string
	for len(b64) > 70 {
		lines = append(lines, b64[:70])
		b64 = b64[70:]
	}
	lines = append(lines, b64)
	return "---- BEGIN SSH2 PUBLIC KEY ----\r\n" +
		"Comment: \"rsa-key-20261201 komentar yang sangat panjang sekali sampai harus \\\r\n" +
		"bersambung ke baris berikutnya\"\r\n" +
		strings.Join(lines, "\r\n") + "\r\n---- END SSH2 PUBLIC KEY ----\r\n"
}

// OpenSSHPublic public key format satu baris "ssh-rsa AAAA... komentar".
func (k KeyPair) OpenSSHPublic(t *testing.T) string {
	t.Helper()
	wire := k.sshWire(t)
	kind := string(wire[4 : 4+binary.BigEndian.Uint32(wire)])
	return kind + " " + base64.StdEncoding.EncodeToString(wire) + " admin@rs\n"
}

func (k KeyPair) sshWire(t *testing.T) []byte {
	t.Helper()
	var out []byte
	put := func(b []byte) {
		out = binary.BigEndian.AppendUint32(out, uint32(len(b)))
		out = append(out, b...)
	}
	mpint := func(b []byte) []byte {
		if len(b) > 0 && b[0]&0x80 != 0 {
			return append([]byte{0}, b...)
		}
		return b
	}
	switch pub := k.signer.Public().(type) {
	case *rsa.PublicKey:
		put([]byte("ssh-rsa"))
		put(mpint(big.NewInt(int64(pub.E)).Bytes()))
		put(mpint(pub.N.Bytes()))
	case *ecdsa.PublicKey:
		raw, err := pub.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		put([]byte("ecdsa-sha2-nistp256"))
		put([]byte("nistp256"))
		put(raw)
	case ed25519.PublicKey:
		put([]byte("ssh-ed25519"))
		put(pub)
	default:
		t.Fatalf("jenis key tidak didukung: %T", pub)
	}
	return out
}
