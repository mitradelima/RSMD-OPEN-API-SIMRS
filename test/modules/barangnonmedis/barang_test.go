package barangnonmedis_test

import (
	"api-simrs/internal/modules/barangnonmedis"
	"api-simrs/internal/modules/barangnonmedis/model"
	"api-simrs/internal/modules/barangnonmedis/repository"
	"api-simrs/internal/providers"
	"api-simrs/internal/shared/auth"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// fakeRepo data contoh buatan, bukan data SIMRS.
type fakeRepo struct {
	barang    map[string]model.Barang
	satuan    map[string]string
	jenis     map[string]string
	lastQuery repository.Query
	writes    int
	// duplicateOnce simulasi aplikasi Khanza menyimpan kode yang sama di saat bersamaan.
	duplicateOnce bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		barang: map[string]model.Barang{
			"B00001": {Kode: "B00001", Nama: "Kertas A4", Stok: 10, Harga: 50000, Aktif: true,
				Satuan: model.Satuan{Kode: "RIM", Nama: "Rim"}, Jenis: &model.Jenis{Kode: "J01", Nama: "ATK"}},
			"B00002": {Kode: "B00002", Nama: "Tinta Lama", Aktif: false, Satuan: model.Satuan{Kode: "BTL", Nama: "Botol"}},
		},
		satuan: map[string]string{"RIM": "Rim", "BTL": "Botol"},
		jenis:  map[string]string{"J01": "ATK"},
	}
}

func (f *fakeRepo) List(_ context.Context, q repository.Query) ([]model.Barang, error) {
	f.lastQuery = q
	return []model.Barang{f.barang["B00001"]}, nil
}

func (f *fakeRepo) Count(_ context.Context, q repository.Query) (int, error) {
	f.lastQuery = q
	return 1, nil
}

func (f *fakeRepo) Get(_ context.Context, kode string) (model.Barang, error) {
	b, ok := f.barang[kode]
	if !ok {
		return model.Barang{}, repository.ErrNotFound
	}
	return b, nil
}

func (f *fakeRepo) ListJenis(context.Context) ([]model.JenisRingkas, error) {
	return []model.JenisRingkas{{Kode: "J01", Nama: "ATK", JumlahBarang: 1}}, nil
}

func (f *fakeRepo) ListSatuan(context.Context) ([]model.Satuan, error) {
	return []model.Satuan{{Kode: "RIM", Nama: "Rim"}}, nil
}

func (f *fakeRepo) SatuanExists(_ context.Context, kode string) (bool, error) {
	_, ok := f.satuan[kode]
	return ok, nil
}

func (f *fakeRepo) JenisExists(_ context.Context, kode string) (bool, error) {
	_, ok := f.jenis[kode]
	return ok, nil
}

func (f *fakeRepo) GetJenis(_ context.Context, kode string) (model.Jenis, error) {
	nama, ok := f.jenis[kode]
	if !ok {
		return model.Jenis{}, repository.ErrNotFound
	}
	return model.Jenis{Kode: kode, Nama: nama}, nil
}

func (f *fakeRepo) put(w repository.Write, active bool) {
	b := model.Barang{Kode: w.Kode, Nama: w.Nama, Harga: w.Harga, Stok: w.Stok, Aktif: active,
		Satuan: model.Satuan{Kode: w.KodeSatuan, Nama: f.satuan[w.KodeSatuan]}}
	if w.KodeJenis != "" {
		b.Jenis = &model.Jenis{Kode: w.KodeJenis, Nama: f.jenis[w.KodeJenis]}
	}
	f.barang[w.Kode] = b
	f.writes++
}

func (f *fakeRepo) LastKodeNumber(context.Context) (int64, error) {
	var last int64
	for kode := range f.barang {
		if n, err := strconv.ParseInt(strings.TrimPrefix(kode, "B"), 10, 64); err == nil && strings.HasPrefix(kode, "B") && n > last {
			last = n
		}
	}
	return last, nil
}

func (f *fakeRepo) Create(_ context.Context, w repository.Write) error {
	if f.duplicateOnce {
		f.duplicateOnce = false
		f.barang[w.Kode] = model.Barang{Kode: w.Kode, Nama: "disimpan dari Khanza", Aktif: true}
		return repository.ErrDuplicate
	}
	if _, ok := f.barang[w.Kode]; ok {
		return repository.ErrDuplicate
	}
	f.put(w, true)
	return nil
}

func (f *fakeRepo) Update(_ context.Context, w repository.Write) error {
	old := f.barang[w.Kode]
	f.put(w, old.Aktif)
	return nil
}

func (f *fakeRepo) SetActive(_ context.Context, kode string, active bool) error {
	b := f.barang[kode]
	b.Aktif = active
	f.barang[kode] = b
	f.writes++
	return nil
}

// newApp client yang sudah terverifikasi dengan scopes (tanda tangan dites di test auth).
// Tanpa scopes = read + write.
func newApp(t *testing.T, readOnly bool, scopes ...string) (*fiber.App, *fakeRepo) {
	t.Helper()
	if scopes == nil {
		scopes = []string{barangnonmedis.ScopeRead, barangnonmedis.ScopeWrite}
	}
	repo := newFakeRepo()
	app := fiber.New(providers.FiberGlobalConfig(nil))
	protected := app.Group("/api/v1", func(c *fiber.Ctx) error {
		c.SetUserContext(auth.WithClient(c.UserContext(), &auth.CurrentClient{ClientID: "TICKET_APPS", Scopes: scopes}))
		return c.Next()
	})
	barangnonmedis.NewWithRepositories(repo, nil, nil, readOnly, nil).Register(protected)
	return app, repo
}

func TestScopes(t *testing.T) {
	app, repo := newApp(t, false, barangnonmedis.ScopeRead)
	if status, _ := call(t, app, "GET", "/api/v1/barang-nonmedis/B00001", ""); status != 200 {
		t.Fatalf("read = %d", status)
	}
	writes := map[string]string{
		"POST /api/v1/barang-nonmedis":                `{"nama":"X","kode_satuan":"RIM","harga":1,"stok":5}`,
		"PUT /api/v1/barang-nonmedis/B00001":          `{"nama":"X","kode_satuan":"RIM","harga":1,"stok":5}`,
		"DELETE /api/v1/barang-nonmedis/B00001":       "",
		"POST /api/v1/barang-nonmedis/B00002/restore": "",
	}
	for route, body := range writes {
		parts := strings.SplitN(route, " ", 2)
		if status, _ := call(t, app, parts[0], parts[1], body); status != 403 {
			t.Fatalf("%s tanpa scope write = %d, mau 403", route, status)
		}
	}
	if repo.writes != 0 {
		t.Fatal("tidak boleh ada tulisan")
	}

	app, _ = newApp(t, false, barangnonmedis.ScopeWrite)
	if status, _ := call(t, app, "GET", "/api/v1/barang-nonmedis", ""); status != 403 {
		t.Fatalf("scope write saja tidak boleh membaca, = %d", status)
	}
}

func call(t *testing.T, app *fiber.App, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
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

func data(body map[string]any) map[string]any {
	d, _ := body["data"].(map[string]any)
	return d
}

func TestReadOnlyBlocksWrites(t *testing.T) {
	app, repo := newApp(t, true)
	if status, _ := call(t, app, "DELETE", "/api/v1/barang-nonmedis/B00001", ""); status != 503 || repo.writes != 0 {
		t.Fatalf("= %d, writes %d; mau 503 tanpa tulisan", status, repo.writes)
	}
	if status, _ := call(t, app, "GET", "/api/v1/barang-nonmedis", ""); status != 200 {
		t.Fatalf("baca tetap boleh, = %d", status)
	}
}

func TestListFilters(t *testing.T) {
	app, repo := newApp(t, false)

	status, body := call(t, app, "GET", "/api/v1/barang-nonmedis", "")
	if status != 200 {
		t.Fatalf("= %d %v", status, body)
	}
	if q := repo.lastQuery; q.StatusPola != "1" || q.JenisPola != "%" || q.NamaPola != "%%" || q.Limit != 20 {
		t.Fatalf("default salah: %+v", q)
	}
	item := data(body)["items"].([]any)[0].(map[string]any)
	if item["satuan"].(map[string]any)["nama"] != "Rim" || item["jenis"].(map[string]any)["nama"] != "ATK" {
		t.Fatalf("relasi tidak ikut: %v", item)
	}

	call(t, app, "GET", "/api/v1/barang-nonmedis?cari=50%25_a&status=semua&page=3&per_page=10", "")
	if q := repo.lastQuery; q.NamaPola != `%50\%\_a%` || q.Kode != "50%_a" || q.StatusPola != "%" || q.Offset != 20 {
		t.Fatalf("filter salah: %+v", q)
	}

	for _, query := range []string{"status=hapus", "per_page=101", "jenis=J01%25"} {
		if status, _ := call(t, app, "GET", "/api/v1/barang-nonmedis?"+query, ""); status != 400 {
			t.Fatalf("%s = %d, mau 400", query, status)
		}
	}
}

func TestListByJenis(t *testing.T) {
	app, repo := newApp(t, false)

	status, body := call(t, app, "GET", "/api/v1/barang-nonmedis/jenis/J01?cari=kertas", "")
	if status != 200 || data(body)["jenis"].(map[string]any)["nama"] != "ATK" || len(data(body)["items"].([]any)) != 1 {
		t.Fatalf("= %d %v", status, body)
	}
	if q := repo.lastQuery; q.JenisPola != "J01" || q.NamaPola != "%kertas%" {
		t.Fatalf("filter salah: %+v", q)
	}
	if status, _ := call(t, app, "GET", "/api/v1/barang-nonmedis/jenis/J99", ""); status != 404 {
		t.Fatalf("jenis tidak ada = %d, mau 404", status)
	}
	if status, body := call(t, app, "GET", "/api/v1/barang-nonmedis/jenis", ""); status != 200 || len(body["data"].([]any)) != 1 {
		t.Fatalf("daftar jenis = %d %v", status, body)
	}
}

func TestCreate(t *testing.T) {
	app, repo := newApp(t, false)
	repo.barang["X-LAMA"] = model.Barang{Kode: "X-LAMA"} // kode di luar format B<angka> diabaikan

	status, body := call(t, app, "POST", "/api/v1/barang-nonmedis", `{"nama":"  Map   Plastik ","kode_satuan":"RIM","kode_jenis":"J01","harga":2500,"stok":12.5}`)
	if status != 201 || data(body)["kode"] != "B00003" {
		t.Fatalf("= %d %v, mau kode B00003", status, body)
	}
	if b := repo.barang["B00003"]; b.Nama != "Map Plastik" || b.Stok != 12.5 || !b.Aktif || b.Jenis.Kode != "J01" {
		t.Fatalf("tersimpan salah: %+v", b)
	}

	// Bentrok dengan simpanan bersamaan: nomor dihitung ulang.
	repo.duplicateOnce = true
	status, body = call(t, app, "POST", "/api/v1/barang-nonmedis", `{"nama":"Amplop","kode_satuan":"RIM","harga":100,"stok":5}`)
	if status != 201 || data(body)["kode"] != "B00005" {
		t.Fatalf("= %d %v, mau kode B00005 setelah B00004 bentrok", status, body)
	}

	cases := map[string]struct {
		body string
		want int
	}{
		"kode dikirim":     {`{"kode":"B00100","nama":"X","kode_satuan":"RIM","harga":1,"stok":5}`, 400},
		"tanpa stok":       {`{"nama":"X","kode_satuan":"RIM","harga":1}`, 400},
		"stok minus":       {`{"nama":"X","kode_satuan":"RIM","harga":1,"stok":-1}`, 400},
		"field asing":      {`{"nama":"X","kode_satuan":"RIM","harga":1,"stok":1,"diskon":5}`, 400},
		"tanpa harga":      {`{"nama":"X","kode_satuan":"RIM"}`, 400},
		"harga minus":      {`{"nama":"X","kode_satuan":"RIM","harga":-1,"stok":5}`, 400},
		"nama kosong":      {`{"nama":" ","kode_satuan":"RIM","harga":1,"stok":5}`, 400},
		"nama non-latin1":  {`{"nama":"Kertas 📄","kode_satuan":"RIM","harga":1,"stok":5}`, 400},
		"satuan tidak ada": {`{"nama":"X","kode_satuan":"ZZZ","harga":1,"stok":5}`, 422},
		"jenis tidak ada":  {`{"nama":"X","kode_satuan":"RIM","kode_jenis":"J99","harga":1,"stok":5}`, 422},
		"bukan JSON":       {`nama=X`, 400},
		"dua objek JSON":   {`{"nama":"X","kode_satuan":"RIM","harga":1,"stok":5}{}`, 400},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			before := repo.writes
			if status, body := call(t, app, "POST", "/api/v1/barang-nonmedis", tc.body); status != tc.want || repo.writes != before {
				t.Fatalf("= %d %v, mau %d tanpa tulisan", status, body, tc.want)
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	app, repo := newApp(t, false)

	status, body := call(t, app, "PUT", "/api/v1/barang-nonmedis/B00001", `{"nama":"Kertas F4","kode_satuan":"RIM","kode_jenis":null,"harga":60000,"stok":7}`)
	if status != 200 {
		t.Fatalf("= %d %v", status, body)
	}
	if b := repo.barang["B00001"]; b.Nama != "Kertas F4" || b.Harga != 60000 || b.Jenis != nil || b.Stok != 7 {
		t.Fatalf("tersimpan salah: %+v", b)
	}

	for path, want := range map[string]int{
		"/api/v1/barang-nonmedis/B00002": 409, // sudah dihapus
		"/api/v1/barang-nonmedis/B99999": 404,
	} {
		if status, _ := call(t, app, "PUT", path, `{"nama":"X","kode_satuan":"RIM","harga":1,"stok":5}`); status != want {
			t.Fatalf("%s = %d, mau %d", path, status, want)
		}
	}
	if status, _ := call(t, app, "PUT", "/api/v1/barang-nonmedis/B00001", `{"kode":"B777","nama":"X","kode_satuan":"RIM","harga":1,"stok":5}`); status != 400 {
		t.Fatalf("ganti kode = %d, mau 400", status)
	}
}

func TestSoftDeleteAndRestore(t *testing.T) {
	app, repo := newApp(t, false)

	status, body := call(t, app, "DELETE", "/api/v1/barang-nonmedis/B00001", "")
	if status != 200 || data(body)["aktif"] != false {
		t.Fatalf("hapus = %d %v", status, body)
	}
	if _, ok := repo.barang["B00001"]; !ok {
		t.Fatal("soft delete tidak boleh menghapus baris")
	}
	if status, _ := call(t, app, "DELETE", "/api/v1/barang-nonmedis/B00001", ""); status != 409 {
		t.Fatalf("hapus dua kali = %d, mau 409", status)
	}

	status, body = call(t, app, "POST", "/api/v1/barang-nonmedis/B00001/restore", "")
	if status != 200 || data(body)["aktif"] != true {
		t.Fatalf("pulihkan = %d %v", status, body)
	}
	if status, _ := call(t, app, "POST", "/api/v1/barang-nonmedis/B00001/restore", ""); status != 409 {
		t.Fatalf("pulihkan barang aktif = %d, mau 409", status)
	}
	if status, _ := call(t, app, "DELETE", "/api/v1/barang-nonmedis/B99999", ""); status != 404 {
		t.Fatalf("hapus tidak ada = %d, mau 404", status)
	}
}
