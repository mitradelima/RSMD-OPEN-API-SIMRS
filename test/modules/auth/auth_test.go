package auth_test

import (
	"api-simrs/internal/modules/auth"
	"api-simrs/internal/modules/client/repository"
	"api-simrs/internal/providers"
	"api-simrs/internal/shared/middleware"
	"api-simrs/test/testutil"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

const rejectMessage = "tanda tangan request tidak valid"

type setup struct {
	app   *fiber.App
	audit *testutil.FakeAudit
	dir   string
	key   testutil.KeyPair
}

// newApp merakit route seperti modules.Register, ditambah route contoh ber-scope.
// specs kosong = satu client TICKET_APPS aktif dengan scope poli.read.
func newApp(t *testing.T, specs ...testutil.ClientSpec) setup {
	t.Helper()
	dir := t.TempDir()
	key := testutil.NewKeyPair(t, "rsa")
	if specs == nil {
		specs = []testutil.ClientSpec{ticket("poli.read")}
	}
	for i := range specs {
		if specs[i].PublicKey == "" {
			specs[i].PublicKey = key.Public
		}
	}
	repo := repository.NewFileClientRepository(testutil.WriteClients(t, dir, specs...))
	if _, err := repo.Load(); err != nil {
		t.Fatal(err)
	}
	audit := &testutil.FakeAudit{}
	module := auth.New(repo)

	app := fiber.New(providers.FiberGlobalConfig(nil))
	app.Use(middleware.RequestID())
	v1 := app.Group("/api/v1", middleware.Audit(audit))
	protected := v1.Group("", middleware.ClientAuth(module.Service))
	module.Register(protected)
	protected.Get("/contoh-poli", middleware.RequireScope("poli.read"), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})
	protected.Post("/contoh-poli", middleware.RequireScope("poli.read"), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})
	return setup{app: app, audit: audit, dir: dir, key: key}
}

func ticket(scopes ...string) testutil.ClientSpec {
	return testutil.ClientSpec{ClientID: "TICKET_APPS", Name: "Aplikasi Tiket", Scopes: scopes}
}

func send(t *testing.T, app *fiber.App, method, uri, body string, headers map[string]string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, uri, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

// signed request bertanda tangan key s.key atas nama TICKET_APPS.
func (s setup) signed(t *testing.T, method, uri, body string) (int, map[string]any) {
	t.Helper()
	return send(t, s.app, method, uri, body, s.key.SignedHeaders(t, "TICKET_APPS", method, uri, body, time.Now()))
}

func TestSignedRequestAccepted(t *testing.T) {
	for _, kind := range []string{"rsa", "ec", "ed25519"} {
		t.Run(kind, func(t *testing.T) {
			key := testutil.NewKeyPair(t, kind)
			spec := ticket("poli.read")
			spec.PublicKey = key.Public
			s := newApp(t, spec)
			s.key = key

			status, body := s.signed(t, http.MethodGet, "/api/v1/me", "")
			if status != http.StatusOK {
				t.Fatalf("/me = %d %v", status, body)
			}
			data := body["data"].(map[string]any)
			if data["client_id"] != "TICKET_APPS" || data["name"] != "Aplikasi Tiket" {
				t.Fatalf("/me salah: %v", data)
			}
			if status, _ := s.signed(t, http.MethodGet, "/api/v1/contoh-poli?kd=U0001&x=a%20b", ""); status != http.StatusOK {
				t.Fatalf("GET dengan query = %d", status)
			}
			if status, _ := s.signed(t, http.MethodPost, "/api/v1/contoh-poli", `{"a":1}`); status != http.StatusOK {
				t.Fatalf("POST dengan body = %d", status)
			}
		})
	}
}

func TestRejectedWithSameMessage(t *testing.T) {
	other := testutil.NewKeyPair(t, "rsa")

	cases := map[string]func(t *testing.T, s setup) map[string]string{
		"key lain": func(t *testing.T, s setup) map[string]string {
			return other.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", time.Now())
		},
		"client tidak ada": func(t *testing.T, s setup) map[string]string {
			return s.key.SignedHeaders(t, "TIDAK_ADA", "GET", "/api/v1/me", "", time.Now())
		},
		"path diubah": func(t *testing.T, s setup) map[string]string {
			return s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/contoh-poli", "", time.Now())
		},
		"method diubah": func(t *testing.T, s setup) map[string]string {
			return s.key.SignedHeaders(t, "TICKET_APPS", "POST", "/api/v1/me", "", time.Now())
		},
		"signature rusak": func(t *testing.T, s setup) map[string]string {
			h := s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", time.Now())
			h["X-Signature"] = "AAAA" + h["X-Signature"][4:]
			return h
		},
		"file key rusak": func(t *testing.T, s setup) map[string]string {
			testutil.WriteFile(t, filepath.Join(s.dir, "keys", "TICKET_APPS.pem"), "rusak")
			return s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", time.Now())
		},
	}
	for name, headers := range cases {
		t.Run(name, func(t *testing.T) {
			s := newApp(t)
			status, body := send(t, s.app, "GET", "/api/v1/me", "", headers(t, s))
			if status != http.StatusUnauthorized || body["message"] != rejectMessage {
				t.Fatalf("= %d %v", status, body)
			}
		})
	}

	t.Run("client nonaktif", func(t *testing.T) {
		spec := ticket()
		spec.Inactive = true
		s := newApp(t, spec)
		if status, body := s.signed(t, "GET", "/api/v1/me", ""); status != http.StatusUnauthorized || body["message"] != rejectMessage {
			t.Fatalf("= %d %v", status, body)
		}
	})
}

func TestBodyIsSigned(t *testing.T) {
	s := newApp(t)
	headers := s.key.SignedHeaders(t, "TICKET_APPS", "POST", "/api/v1/contoh-poli", `{"harga":1}`, time.Now())
	if status, _ := send(t, s.app, "POST", "/api/v1/contoh-poli", `{"harga":999}`, headers); status != http.StatusUnauthorized {
		t.Fatalf("body diubah = %d, mau 401", status)
	}
}

func TestReplayRejected(t *testing.T) {
	s := newApp(t)
	headers := s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", time.Now())
	if status, _ := send(t, s.app, "GET", "/api/v1/me", "", headers); status != http.StatusOK {
		t.Fatalf("pertama = %d", status)
	}
	if status, body := send(t, s.app, "GET", "/api/v1/me", "", headers); status != http.StatusUnauthorized || body["message"] != rejectMessage {
		t.Fatalf("dikirim ulang = %d %v, mau 401", status, body)
	}
}

func TestTimestampWindow(t *testing.T) {
	s := newApp(t)
	for name, at := range map[string]time.Time{
		"6 menit lalu":     time.Now().Add(-6 * time.Minute),
		"6 menit ke depan": time.Now().Add(6 * time.Minute),
	} {
		t.Run(name, func(t *testing.T) {
			headers := s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", at)
			if status, _ := send(t, s.app, "GET", "/api/v1/me", "", headers); status != http.StatusUnauthorized {
				t.Fatalf("= %d, mau 401", status)
			}
		})
	}
	headers := s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", time.Now().Add(-4*time.Minute))
	if status, _ := send(t, s.app, "GET", "/api/v1/me", "", headers); status != http.StatusOK {
		t.Fatalf("4 menit lalu masih boleh, = %d", status)
	}
}

func TestMissingHeaders(t *testing.T) {
	s := newApp(t)
	full := s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", time.Now())
	for _, missing := range []string{"X-Client-Id", "X-Timestamp", "X-Nonce", "X-Signature"} {
		t.Run(missing, func(t *testing.T) {
			headers := map[string]string{}
			for k, v := range full {
				if k != missing {
					headers[k] = v
				}
			}
			if status, _ := send(t, s.app, "GET", "/api/v1/me", "", headers); status != http.StatusUnauthorized {
				t.Fatalf("= %d, mau 401", status)
			}
		})
	}
	short := s.key.SignedHeaders(t, "TICKET_APPS", "GET", "/api/v1/me", "", time.Now())
	short["X-Nonce"] = "pendek"
	if status, _ := send(t, s.app, "GET", "/api/v1/me", "", short); status != http.StatusUnauthorized {
		t.Fatalf("nonce pendek = %d, mau 401", status)
	}
}

func TestScope(t *testing.T) {
	s := newApp(t, ticket())
	if status, _ := s.signed(t, "GET", "/api/v1/contoh-poli", ""); status != http.StatusForbidden {
		t.Fatalf("tanpa scope = %d, mau 403", status)
	}
}

// Admin mengedit clients.json / file key: langsung berlaku tanpa restart.
func TestFileEditsApplyImmediately(t *testing.T) {
	s := newApp(t)
	if status, _ := s.signed(t, "GET", "/api/v1/contoh-poli", ""); status != http.StatusOK {
		t.Fatalf("awal = %d", status)
	}

	testutil.WriteClients(t, s.dir, testutil.ClientSpec{ClientID: "TICKET_APPS", Name: "Aplikasi Tiket", PublicKey: s.key.Public})
	if status, _ := s.signed(t, "GET", "/api/v1/contoh-poli", ""); status != http.StatusForbidden {
		t.Fatalf("scope dicabut = %d, mau 403", status)
	}

	newKey := testutil.NewKeyPair(t, "ec")
	testutil.WriteFile(t, filepath.Join(s.dir, "keys", "TICKET_APPS.pem"), newKey.Public)
	if status, _ := s.signed(t, "GET", "/api/v1/me", ""); status != http.StatusUnauthorized {
		t.Fatalf("key lama setelah diganti = %d, mau 401", status)
	}
	s.key = newKey
	if status, _ := s.signed(t, "GET", "/api/v1/me", ""); status != http.StatusOK {
		t.Fatalf("key baru = %d, mau 200", status)
	}
}

func TestAuditRecordsClient(t *testing.T) {
	s := newApp(t)
	s.signed(t, "GET", "/api/v1/contoh-poli?kd=U0001", "")
	send(t, s.app, "GET", "/api/v1/me", "", nil)

	entries := s.audit.All()
	if len(entries) != 2 {
		t.Fatalf("audit = %d entri, mau 2", len(entries))
	}
	if e := entries[0]; e.ClientID != "TICKET_APPS" || e.Path != "/api/v1/contoh-poli" || e.Query != "kd=U0001" || e.Status != 200 {
		t.Fatalf("audit salah: %+v", e)
	}
	if e := entries[1]; e.ClientID != "" || e.Status != http.StatusUnauthorized {
		t.Fatalf("audit tanpa tanda tangan salah: %+v", e)
	}
}
