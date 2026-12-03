package utils

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// Mask pengganti nilai sensitif di log (termasuk password plaintext dan semua parameter SQL).
const Mask = "..."

// Nama field/header/query yang nilainya selalu disamarkan (tidak peka huruf besar/kecil).
var sensitiveKeys = map[string]bool{
	"password": true, "access_token": true, "refresh_token": true, "token": true, "secret": true,
	"signature": true, "authorization": true, "cookie": true, "set-cookie": true,
}

// Field yang namanya mengandung kata ini juga sensitif, mis. `new_password`, `api_secret`.
var sensitiveParts = []string{"password", "token", "secret", "private"}

func IsSensitive(key string) bool {
	lower := strings.ToLower(key)
	if sensitiveKeys[lower] {
		return true
	}
	for _, part := range sensitiveParts {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

// Redact samarkan nilai field sensitif, termasuk di object/array bersarang.
func Redact(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if IsSensitive(key) {
				out[key] = Mask
			} else {
				out[key] = Redact(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = Redact(item)
		}
		return out
	default:
		return v
	}
}

// RedactJSON sama seperti Redact, untuk teks JSON. Teks yang bukan JSON dikembalikan apa adanya.
func RedactJSON(text []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return string(text)
	}
	out, err := json.Marshal(Redact(value))
	if err != nil {
		return string(text)
	}
	return string(out)
}

// RedactHeaders samarkan header sensitif (Authorization, Cookie, Set-Cookie, ...).
func RedactHeaders(headers map[string]string) map[string]string {
	out := make(map[string]string, len(headers))
	for name, value := range headers {
		if IsSensitive(name) {
			value = Mask
		}
		out[name] = value
	}
	return out
}

// RedactQuery ubah query string jadi `a=1&signature=...`, urut nama parameter.
func RedactQuery(query map[string][]string) string {
	names := make([]string, 0, len(query))
	for name := range query {
		names = append(names, name)
	}
	sort.Strings(names)

	var parts []string
	for _, name := range names {
		for _, value := range query[name] {
			if IsSensitive(name) {
				value = Mask
			}
			parts = append(parts, name+"="+value)
		}
	}
	return strings.Join(parts, "&")
}
