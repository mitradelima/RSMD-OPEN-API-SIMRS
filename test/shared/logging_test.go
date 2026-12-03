package shared_test

import (
	"api-simrs/internal/shared/utils"
	"strings"
	"testing"
)

func TestSQLLogNeverContainsParameters(t *testing.T) {
	got := utils.FormatQuery("-- name: GetPasien :one\nSELECT * FROM pasien WHERE no_ktp = ?")
	if got != "GetPasien: SELECT * FROM pasien WHERE no_ktp = ..." {
		t.Fatalf("FormatQuery = %q", got)
	}
}

func TestRedactSecrets(t *testing.T) {
	got := utils.RedactJSON([]byte(`{"user":"cli_1","password":"rahasia","api_secret":"rahasia"}`))
	if strings.Contains(got, "rahasia") || !strings.Contains(got, "cli_1") {
		t.Fatalf("redact salah: %s", got)
	}
}
