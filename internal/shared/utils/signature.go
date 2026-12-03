package utils

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"sync"
	"time"
)

// Tanda tangan request (tanpa JWT, tanpa token).
//
// Klien menandatangani teks berikut dengan private key-nya, baris dipisah "\n":
//
//	METHOD            mis. GET
//	PATH+QUERY        persis seperti dikirim, mis. /api/v1/barang-nonmedis?jenis=J01
//	X-Timestamp       detik Unix
//	X-Nonce           teks acak unik per request
//	SHA256(body)      hex huruf kecil; body kosong = hash string kosong
//
// lalu mengirim header X-Client-Id, X-Timestamp, X-Nonce, X-Signature (base64).
// RSA: RSASSA-PKCS1-v1_5 SHA-256 (openssl dgst -sha256 -sign / PHP openssl_sign).
// EC P-256: ECDSA SHA-256 format DER. Ed25519: tanda tangan langsung atas teksnya.

// SignatureMaxSkew selisih maksimal X-Timestamp dengan jam server.
const SignatureMaxSkew = 5 * time.Minute

const minRSABits = 2048

// ErrInvalidSignature tanda tangan tidak cocok dengan public key.
var ErrInvalidSignature = errors.New("tanda tangan tidak cocok")

// PublicKey public key client yang sudah diparse.
type PublicKey struct {
	Key         crypto.PublicKey
	Alg         string // RSA-SHA256, ECDSA-SHA256, Ed25519
	Fingerprint string // 16 hex pertama SHA-256 dari DER, untuk dicocokkan admin
}

// ParsePublicKey membaca public key dalam salah satu format:
//   - PEM "PUBLIC KEY" (PKIX, hasil openssl) atau "RSA PUBLIC KEY" (PKCS#1);
//   - SSH2 / RFC 4716 ("---- BEGIN SSH2 PUBLIC KEY ----", mis. dari PuTTYgen);
//   - OpenSSH satu baris ("ssh-rsa AAAA... komentar").
func ParsePublicKey(text string) (PublicKey, error) {
	text = strings.TrimSpace(text)
	var key crypto.PublicKey
	var err error
	switch {
	case strings.HasPrefix(text, "---- BEGIN SSH2 PUBLIC KEY ----"):
		key, err = parseSSH2PublicKey(text)
	case strings.HasPrefix(text, "ssh-") || strings.HasPrefix(text, "ecdsa-"):
		key, err = parseOpenSSHPublicKey(text)
	default:
		key, err = parsePEMPublicKey(text)
	}
	if err != nil {
		return PublicKey{}, err
	}
	return describePublicKey(key)
}

func parsePEMPublicKey(text string) (crypto.PublicKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("bukan public key PEM/SSH2/OpenSSH; buat dengan: openssl pkey -in private.pem -pubout -out public.pem")
	}

	var key crypto.PublicKey
	var err error
	switch block.Type {
	case "PUBLIC KEY":
		key, err = x509.ParsePKIXPublicKey(block.Bytes)
	case "RSA PUBLIC KEY":
		key, err = x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return nil, errors.New("PEM berjenis " + block.Type + ", yang diterima hanya PUBLIC KEY")
	}
	if err != nil {
		return nil, errors.New("public key rusak: " + err.Error())
	}
	return key, nil
}

// parseSSH2PublicKey format RFC 4716: baris header "Nama: nilai" (boleh bersambung dengan "\"
// di akhir baris), lalu isi base64 berformat wire SSH.
func parseSSH2PublicKey(text string) (crypto.PublicKey, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var body strings.Builder
	continued, ended := false, false
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		switch {
		case line == "---- END SSH2 PUBLIC KEY ----":
			ended = true
		case continued:
			continued = strings.HasSuffix(line, "\\")
		case strings.Contains(line, ":"):
			continued = strings.HasSuffix(line, "\\")
		default:
			body.WriteString(line)
		}
		if ended {
			break
		}
	}
	if !ended {
		return nil, errors.New("SSH2 public key tidak punya baris ---- END SSH2 PUBLIC KEY ----")
	}
	blob, err := base64.StdEncoding.DecodeString(body.String())
	if err != nil {
		return nil, errors.New("isi SSH2 public key bukan base64 yang valid")
	}
	return parseSSHWireKey(blob)
}

// parseOpenSSHPublicKey format satu baris: "<jenis> <base64> [komentar]".
func parseOpenSSHPublicKey(text string) (crypto.PublicKey, error) {
	fields := strings.Fields(text)
	if len(fields) < 2 {
		return nil, errors.New("OpenSSH public key tidak lengkap")
	}
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return nil, errors.New("isi OpenSSH public key bukan base64 yang valid")
	}
	key, err := parseSSHWireKey(blob)
	if err != nil {
		return nil, err
	}
	return key, nil
}

// parseSSHWireKey isi key format wire SSH (RFC 4253 6.6, RFC 5656, RFC 8709).
func parseSSHWireKey(blob []byte) (crypto.PublicKey, error) {
	r := sshReader{data: blob}
	kind := string(r.next())
	switch kind {
	case "ssh-rsa":
		e, n := r.next(), r.next()
		if r.failed || len(e) == 0 || len(e) > 4 {
			return nil, errors.New("SSH RSA public key rusak")
		}
		exponent := new(big.Int).SetBytes(e)
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exponent.Int64())}, nil
	case "ecdsa-sha2-nistp256":
		curve, point := r.next(), r.next()
		if r.failed || string(curve) != "nistp256" {
			return nil, errors.New("SSH ECDSA public key rusak")
		}
		key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
		if err != nil {
			return nil, errors.New("SSH ECDSA public key rusak: " + err.Error())
		}
		return key, nil
	case "ssh-ed25519":
		raw := r.next()
		if r.failed || len(raw) != ed25519.PublicKeySize {
			return nil, errors.New("SSH Ed25519 public key rusak")
		}
		return ed25519.PublicKey(raw), nil
	case "":
		return nil, errors.New("SSH public key rusak")
	default:
		return nil, errors.New("jenis SSH key " + kind + " tidak didukung, pakai ssh-rsa, ecdsa-sha2-nistp256, atau ssh-ed25519")
	}
}

// sshReader membaca field "string" format wire SSH: panjang uint32 big-endian lalu isinya.
type sshReader struct {
	data   []byte
	failed bool
}

func (r *sshReader) next() []byte {
	if r.failed || len(r.data) < 4 {
		r.failed = true
		return nil
	}
	n := binary.BigEndian.Uint32(r.data)
	if uint64(n) > uint64(len(r.data)-4) {
		r.failed = true
		return nil
	}
	out := r.data[4 : 4+n]
	r.data = r.data[4+n:]
	return out
}

func describePublicKey(key crypto.PublicKey) (PublicKey, error) {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return PublicKey{}, err
	}
	sum := sha256.Sum256(der)
	out := PublicKey{Key: key, Fingerprint: hex.EncodeToString(sum[:8])}

	switch k := key.(type) {
	case *rsa.PublicKey:
		if k.N.BitLen() < minRSABits {
			return PublicKey{}, errors.New("RSA minimal 2048 bit")
		}
		out.Alg = "RSA-SHA256"
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() {
			return PublicKey{}, errors.New("EC hanya kurva P-256 (prime256v1)")
		}
		out.Alg = "ECDSA-SHA256"
	case ed25519.PublicKey:
		out.Alg = "Ed25519"
	default:
		return PublicKey{}, errors.New("jenis key tidak didukung, pakai RSA, EC P-256, atau Ed25519")
	}
	return out, nil
}

// SigningString teks yang ditandatangani klien.
func SigningString(method, uri, timestamp, nonce string, body []byte) string {
	sum := sha256.Sum256(body)
	return strings.Join([]string{strings.ToUpper(method), uri, timestamp, nonce, hex.EncodeToString(sum[:])}, "\n")
}

// VerifySignature memeriksa tanda tangan atas message.
func VerifySignature(key PublicKey, message string, signature []byte) error {
	digest := sha256.Sum256([]byte(message))
	ok := false
	switch k := key.Key.(type) {
	case *rsa.PublicKey:
		ok = rsa.VerifyPKCS1v15(k, crypto.SHA256, digest[:], signature) == nil
	case *ecdsa.PublicKey:
		ok = ecdsa.VerifyASN1(k, digest[:], signature)
	case ed25519.PublicKey:
		ok = ed25519.Verify(k, []byte(message), signature)
	}
	if !ok {
		return ErrInvalidSignature
	}
	return nil
}

// NonceGuard mencatat nonce yang sudah dipakai sampai kedaluwarsa, supaya request yang
// disadap tidak bisa dikirim ulang. Disimpan di memori: cukup untuk satu instance API.
type NonceGuard struct {
	mu    sync.Mutex
	seen  map[string]time.Time
	calls int
}

func NewNonceGuard() *NonceGuard {
	return &NonceGuard{seen: map[string]time.Time{}}
}

// Use false bila key sudah pernah dipakai dan belum kedaluwarsa.
func (g *NonceGuard) Use(key string, expiresAt time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now()
	if g.calls++; g.calls%1000 == 0 {
		for k, exp := range g.seen {
			if now.After(exp) {
				delete(g.seen, k)
			}
		}
	}
	if exp, ok := g.seen[key]; ok && now.Before(exp) {
		return false
	}
	g.seen[key] = expiresAt
	return true
}
