package pegawai_test

import (
	"api-simrs/internal/modules/pegawai"
	"api-simrs/internal/modules/pegawai/model"
	"api-simrs/internal/modules/pegawai/repository"
	"api-simrs/internal/providers"
	"api-simrs/internal/shared/auth"
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// fakeRepo data contoh buatan, bukan data SIMRS.
type fakeRepo struct{ query repository.Query }

var contoh = model.Pegawai{NIP: "01.02 A", Nama: "Pegawai Contoh", Status: "AKTIF", Aktif: true, Petugas: true}

func (f *fakeRepo) List(_ context.Context, q repository.Query) ([]model.Pegawai, error) {
	f.query = q
	return []model.Pegawai{contoh}, nil
}

func (f *fakeRepo) Count(_ context.Context, q repository.Query) (int, error) {
	f.query = q
	return 1, nil
}

func (f *fakeRepo) Get(_ context.Context, nip string) (model.Pegawai, error) {
	if nip != contoh.NIP {
		return model.Pegawai{}, repository.ErrNotFound
	}
	return contoh, nil
}

func (f *fakeRepo) Names(context.Context, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func get(t *testing.T, path string, scopes ...string) (int, string, *fakeRepo) {
	t.Helper()
	repo := &fakeRepo{}
	app := fiber.New(providers.FiberGlobalConfig(nil))
	protected := app.Group("/api/v1", func(c *fiber.Ctx) error {
		c.SetUserContext(auth.WithClient(c.UserContext(), &auth.CurrentClient{ClientID: "TICKET_APPS", Scopes: scopes}))
		return c.Next()
	})
	pegawai.NewWithRepository(repo).Register(protected)
	res, err := app.Test(httptest.NewRequest("GET", path, nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw), repo
}

func TestGet(t *testing.T) {
	if status, body, _ := get(t, "/api/v1/pegawai/01.02%20A", pegawai.ScopeRead); status != 200 || !strings.Contains(body, `"petugas":true`) {
		t.Fatalf("%d %s", status, body)
	}
	if status, _, _ := get(t, "/api/v1/pegawai/999", pegawai.ScopeRead); status != 404 {
		t.Fatalf("tidak ada = %d", status)
	}
	if status, _, _ := get(t, "/api/v1/pegawai/"+strings.Repeat("9", 21), pegawai.ScopeRead); status != 400 {
		t.Fatalf("kepanjangan = %d", status)
	}
}

func TestList(t *testing.T) {
	status, _, repo := get(t, "/api/v1/pegawai?cari=50%25&per_page=5&page=1", pegawai.ScopeRead)
	if status != 200 || repo.query.NamaPola != `%50\%%` || repo.query.Semua || repo.query.Limit != 5 {
		t.Fatalf("%d %+v", status, repo.query)
	}
	if status, _, _ := get(t, "/api/v1/pegawai?status=hapus", pegawai.ScopeRead); status != 400 {
		t.Fatalf("status salah = %d", status)
	}
}

func TestScope(t *testing.T) {
	for _, path := range []string{"/api/v1/pegawai", "/api/v1/pegawai/1"} {
		if status, _, _ := get(t, path, "barang_nonmedis.read"); status != 403 {
			t.Fatalf("%s tanpa scope = %d", path, status)
		}
	}
}
