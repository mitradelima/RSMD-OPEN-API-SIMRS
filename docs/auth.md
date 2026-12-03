# Auth: tanda tangan request dengan key pair (openssl)

Tanpa JWT, tanpa token, tanpa endpoint login. Setiap aplikasi punya key pair:

- **private key**: tetap di server aplikasi itu, tidak pernah dikirim ke mana pun;
- **public key**: didaftarkan admin di folder client API.

Setiap request ditandatangani dengan private key; API memeriksanya dengan public key.

## 1. Aplikasi membuat key pair

```
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out private.pem
openssl pkey -in private.pem -pubout -out public.pem
```

EC P-256 juga didukung (`openssl ecparam -name prime256v1 -genkey -noout -out private.pem`),
begitu juga Ed25519. RSA di bawah 2048 bit ditolak.

### Dengan PuTTYgen (cara yang dipakai di RS)

1. Type of key **RSA**, bits **2048** (atau lebih), klik **Generate**. Key passphrase **dikosongkan**.
2. **Save public key** → file `---- BEGIN SSH2 PUBLIC KEY ----`, untuk API (`storage/clients/keys/`).
3. **Conversions → Export OpenSSH key** → file `-----BEGIN RSA PRIVATE KEY-----`, untuk aplikasi klien.

Jangan pakai `.ppk` (*Save private key*), *Export OpenSSH key (force new file format)*
(`BEGIN OPENSSH PRIVATE KEY`), atau EdDSA: PHP/openssl tidak bisa memakainya untuk menandatangani.

Format public key yang diterima langsung, tanpa konversi:

- PEM `-----BEGIN PUBLIC KEY-----` (hasil openssl di atas);
- SSH2 `---- BEGIN SSH2 PUBLIC KEY ----` (mis. dari PuTTYgen);
- OpenSSH satu baris `ssh-rsa AAAA... komentar` / `ecdsa-sha2-nistp256 ...` / `ssh-ed25519 ...`.

## 2. Admin mendaftarkan public key (manual)

```
storage/clients/
├── clients.json
└── keys/
    └── ticket.pem      ← public key aplikasi tiket
```

`clients.json`:

```json
{
  "clients": [
    {
      "client_id": "TICKET_APPS",
      "name": "Aplikasi Tiket IT",
      "public_key_file": "keys/ticket.pem",
      "scopes": ["barang_nonmedis.read"],
      "active": true
    }
  ]
}
```

| field | keterangan |
|---|---|
| `client_id` | wajib, unik, 2-64 karakter huruf/angka/`_`/`-` tanpa spasi |
| `name` | wajib, nama aplikasi |
| `public_key_file` | wajib, path relatif terhadap folder `clients.json` (tidak boleh keluar folder) |
| `scopes` | daftar akses, format `<sumber>.<aksi>`, mis. `barang_nonmedis.read`, `barang_nonmedis.write` |
| `active` | `false` = dinonaktifkan. Tidak ditulis = aktif |

- Perubahan **langsung berlaku tanpa restart**: tambah client, cabut scope, nonaktifkan, ganti file key.
- Saat start, `clients.json` yang salah tulis membuat server tidak mau jalan. Saat sudah jalan,
  salah tulis diabaikan (versi terakhir yang benar tetap dipakai, kesalahan dicatat di log).
- Periksa setelah mengedit: `./api client:check` (Docker: `docker exec <container> ./api client:check`).
- Jangan menaruh private key di folder ini; file berisi `PRIVATE KEY` ditolak.

## 3. Menandatangani request

Teks yang ditandatangani, 5 baris dipisah `\n` (tanpa `\n` di akhir):

```
GET
/api/v1/barang-nonmedis?jenis=J01&per_page=20
1764572400
3f9a1c0d7b2e4a61c0ffee0123456789
e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
```

1. method (huruf besar)
2. path + query **persis seperti yang dikirim**
3. waktu sekarang, detik Unix (sama dengan header `X-Timestamp`)
4. teks acak 16-128 karakter, baru setiap request (sama dengan header `X-Nonce`)
5. SHA-256 hex dari body (body kosong: `e3b0c442...b855`)

Tanda tangan: RSA PKCS#1 v1.5 SHA-256 (atau ECDSA SHA-256 format DER), di-base64.

Header yang dikirim:

```
X-Client-Id: TICKET_APPS
X-Timestamp: 1764572400
X-Nonce: 3f9a1c0d7b2e4a61c0ffee0123456789
X-Signature: <base64>
```

Ditolak (401) bila: header kurang, tanda tangan salah, waktu selisih lebih dari 5 menit
dengan server (pakai NTP), nonce sudah pernah dipakai, atau client nonaktif. Scope kurang: 403.

### PHP (Laravel)

ReminderApp memakai `App\Support\SimrsApi`. Intinya:

```php
$timestamp = (string) time();
$nonce = Str::random(32);
$uri = '/api/v1/barang-nonmedis?'.http_build_query($query, '', '&', PHP_QUERY_RFC3986);
$message = implode("\n", ['GET', $uri, $timestamp, $nonce, hash('sha256', '')]);
openssl_sign($message, $signature, openssl_pkey_get_private(file_get_contents($keyPath)), OPENSSL_ALGO_SHA256);

Http::withHeaders([
    'X-Client-Id' => 'TICKET_APPS',
    'X-Timestamp' => $timestamp,
    'X-Nonce' => $nonce,
    'X-Signature' => base64_encode($signature),
])->get($baseUrl.$uri);
```

### bash + openssl (untuk mengetes)

```bash
#!/usr/bin/env bash
# pakai: ./simrs-get.sh private.pem "/api/v1/me"
set -euo pipefail
KEY=$1; URI=$2; CLIENT_ID=TICKET_APPS; BASE=http://127.0.0.1:5000
ts=$(date +%s); nonce=$(openssl rand -hex 16)
body_hash=$(printf '' | openssl dgst -sha256 -r | cut -d' ' -f1)
sig=$(printf 'GET\n%s\n%s\n%s\n%s' "$URI" "$ts" "$nonce" "$body_hash" | openssl dgst -sha256 -sign "$KEY" | openssl base64 -A)
curl -s "$BASE$URI" -H "X-Client-Id: $CLIENT_ID" -H "X-Timestamp: $ts" -H "X-Nonce: $nonce" -H "X-Signature: $sig"
```

Tes koneksi: `GET /api/v1/me` mengembalikan `client_id`, `name`, dan `scopes` yang dikenali API.
