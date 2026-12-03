package barangnonmedis_test

import (
	"api-simrs/internal/modules/barangnonmedis"
	"api-simrs/internal/modules/barangnonmedis/repository"
	pegawaiclient "api-simrs/internal/modules/pegawai/client"
	"api-simrs/internal/providers"
	"api-simrs/internal/shared/auth"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

// fakeStokRepo data contoh buatan, bukan data SIMRS. Transaction meniru commit / rollback.
type fakeStokRepo struct {
	barang  map[string]repository.StokBarang
	headers []repository.StokKeluarHeader
	lines   []repository.StokKeluarLine
	last    int64
	pattern string
	locked  []string
	calls   int
	query   repository.StokKeluarQuery
	// failures error yang dikembalikan CreateHeader, satu per percobaan.
	failures []error
	lineErr  string // CreateLine gagal untuk kode ini
}

func newFakeStokRepo() *fakeStokRepo {
	return &fakeStokRepo{barang: map[string]repository.StokBarang{
		"B00001": {Kode: "B00001", Nama: "Kertas A4", KodeSatuan: "RIM", Stok: 10, Harga: 50000, Aktif: true},
		"B00002": {Kode: "B00002", Nama: "Tinta", KodeSatuan: "BTL", Stok: 3, Harga: 20000, Aktif: true},
		"B00003": {Kode: "B00003", Nama: "Lama", KodeSatuan: "BTL", Stok: 5, Harga: 1, Aktif: false},
	}}
}

type fakeStokTx struct{ f *fakeStokRepo }

func (r *fakeStokRepo) Transaction(_ context.Context, fn func(repository.StokKeluarTx) error) error {
	r.calls++
	r.locked = nil
	barang, headers, lines := maps.Clone(r.barang), len(r.headers), len(r.lines)
	if err := fn(fakeStokTx{r}); err != nil {
		r.barang, r.headers, r.lines = barang, r.headers[:headers], r.lines[:lines]
		return err
	}
	return nil
}

// fakePegawai modul stok keluar hanya mengenal kontrak pegawai/client.
type fakePegawai map[string]pegawaiclient.Pegawai

func (f fakePegawai) FindByNIP(_ context.Context, nip string) (pegawaiclient.Pegawai, bool, error) {
	p, ok := f[nip]
	return p, ok, nil
}

func (f fakePegawai) Names(_ context.Context, nips []string) (map[string]string, error) {
	out := map[string]string{}
	for _, nip := range nips {
		if p, ok := f[nip]; ok {
			out[nip] = p.Nama
		}
	}
	return out, nil
}

var pegawai = fakePegawai{
	"198001": {NIP: "198001", Nama: "Petugas Uji", Aktif: true, Petugas: true},
	"KELUAR": {NIP: "KELUAR", Nama: "Mantan", Petugas: true},
	"BUKAN":  {NIP: "BUKAN", Nama: "Pegawai Biasa", Aktif: true},
}

func (r *fakeStokRepo) Count(_ context.Context, q repository.StokKeluarQuery) (int, error) {
	r.query = q
	return len(r.headers), nil
}

func (r *fakeStokRepo) List(context.Context, repository.StokKeluarQuery) ([]repository.StokKeluarHeader, error) {
	return r.headers, nil
}

func (r *fakeStokRepo) Details(_ context.Context, noKeluar []string, _ string) ([]repository.StokKeluarDetail, error) {
	var out []repository.StokKeluarDetail
	for _, l := range r.lines {
		if slices.Contains(noKeluar, l.NoKeluar) {
			out = append(out, repository.StokKeluarDetail{NoKeluar: l.NoKeluar, KodeBarang: l.KodeBarang, Jumlah: l.Jumlah, Harga: l.Harga, Total: l.Total})
		}
	}
	return out, nil
}

func (t fakeStokTx) LockBarang(_ context.Context, kode string) (repository.StokBarang, error) {
	t.f.locked = append(t.f.locked, kode)
	b, ok := t.f.barang[kode]
	if !ok {
		return b, repository.ErrNotFound
	}
	return b, nil
}

func (t fakeStokTx) LastNumber(_ context.Context, pattern string) (int64, error) {
	t.f.pattern = pattern
	return t.f.last, nil
}

func (t fakeStokTx) CreateHeader(_ context.Context, h repository.StokKeluarHeader) error {
	if len(t.f.failures) > 0 {
		err := t.f.failures[0]
		t.f.failures = t.f.failures[1:]
		t.f.last++
		return err
	}
	t.f.headers = append(t.f.headers, h)
	return nil
}

func (t fakeStokTx) CreateLine(_ context.Context, l repository.StokKeluarLine) error {
	if l.KodeBarang == t.f.lineErr {
		return errors.New("disk penuh: rahasia")
	}
	t.f.lines = append(t.f.lines, l)
	b := t.f.barang[l.KodeBarang]
	b.Stok = l.StokAkhir
	t.f.barang[l.KodeBarang] = b
	return nil
}

func newStokApp(readOnly bool, scopes ...string) (*fiber.App, *fakeStokRepo) {
	if scopes == nil {
		scopes = []string{barangnonmedis.ScopeStokKeluarWrite}
	}
	repo := newFakeStokRepo()
	app := fiber.New(providers.FiberGlobalConfig(nil))
	protected := app.Group("/api/v1", func(c *fiber.Ctx) error {
		c.SetUserContext(auth.WithClient(c.UserContext(), &auth.CurrentClient{ClientID: "TICKET_APPS", Scopes: scopes}))
		return c.Next()
	})
	barangnonmedis.NewWithRepositories(newFakeRepo(), repo, nil, readOnly, pegawai).Register(protected)
	return app, repo
}

func postStok(t *testing.T, app *fiber.App, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/v1/stok-keluar-nonmedis", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

const validStokKeluar = `{"nip":"198001","tanggal":"2024-09-30","keterangan":"  untuk   poli  ",
	"items":[{"kode_barang":"B00002","jumlah":1},{"kode_barang":"B00001","jumlah":2.5}]}`

func TestStokKeluarCreate(t *testing.T) {
	app, repo := newStokApp(false)
	status, body := postStok(t, app, validStokKeluar)
	if status != 201 {
		t.Fatalf("status %d: %v", status, body)
	}
	data := body["data"].(map[string]any)
	if data["no_keluar"] != "SKNM240930001" || repo.pattern != "SKNM240930___" {
		t.Fatalf("nomor %v, pola %q", data["no_keluar"], repo.pattern)
	}
	if data["total"] != 145000.0 || data["keterangan"] != "untuk poli" {
		t.Fatalf("data %v", data)
	}
	if !slices.Equal(repo.locked, []string{"B00001", "B00002"}) {
		t.Fatalf("urutan kunci %v", repo.locked)
	}
	if repo.barang["B00001"].Stok != 7.5 || repo.barang["B00002"].Stok != 2 {
		t.Fatalf("stok %v", repo.barang)
	}
	want := repository.StokKeluarLine{NoKeluar: "SKNM240930001", KodeBarang: "B00001", KodeSatuan: "RIM", NIP: "198001",
		Jumlah: 2.5, Harga: 50000, Total: 125000, StokAwal: 10, StokAkhir: 7.5}
	if len(repo.lines) != 2 || repo.lines[0] != want {
		t.Fatalf("rincian %+v", repo.lines)
	}
}

func TestStokKeluarNumberContinuesAndDefaultsToToday(t *testing.T) {
	app, repo := newStokApp(false)
	repo.last = 41
	status, body := postStok(t, app, `{"nip":"198001","keterangan":"x","items":[{"kode_barang":"B00001","jumlah":10}]}`)
	want := "SKNM" + time.Now().Format("060102") + "042"
	if status != 201 || body["data"].(map[string]any)["no_keluar"] != want {
		t.Fatalf("%d %v, mau %s", status, body, want)
	}
	if repo.barang["B00001"].Stok != 0 {
		t.Fatal("stok boleh habis tepat")
	}
}

func TestStokKeluarRejected(t *testing.T) {
	item := func(items string) string { return `{"nip":"198001","keterangan":"x","items":` + items + `}` }
	one := `[{"kode_barang":"B00001","jumlah":1}]`
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	cases := map[string]struct {
		body   string
		status int
		text   string
	}{
		"stok kurang":      {item(`[{"kode_barang":"B00001","jumlah":1},{"kode_barang":"B00002","jumlah":4}]`), 409, "tidak cukup"},
		"barang tak ada":   {item(`[{"kode_barang":"B99999","jumlah":1}]`), 422, "tidak ditemukan"},
		"barang dihapus":   {item(`[{"kode_barang":"B00003","jumlah":1}]`), 422, "sudah dihapus"},
		"petugas salah":    {`{"nip":"000","keterangan":"x","items":` + one + `}`, 422, "tidak ditemukan"},
		"pegawai keluar":   {`{"nip":"KELUAR","keterangan":"x","items":` + one + `}`, 422, "sudah keluar"},
		"bukan petugas":    {`{"nip":"BUKAN","keterangan":"x","items":` + one + `}`, 422, "petugas aktif"},
		"tanpa nip":        {`{"keterangan":"x","items":` + one + `}`, 400, "nip"},
		"tanpa keterangan": {`{"nip":"198001","items":` + one + `}`, 400, "keterangan"},
		"non latin1":       {`{"nip":"198001","keterangan":"ok 😀","items":` + one + `}`, 400, "karakter"},
		"tanpa items":      {item(`[]`), 400, "items"},
		"jumlah nol":       {item(`[{"kode_barang":"B00001","jumlah":0}]`), 400, "jumlah"},
		"jumlah minus":     {item(`[{"kode_barang":"B00001","jumlah":-1}]`), 400, "jumlah"},
		"tanpa jumlah":     {item(`[{"kode_barang":"B00001"}]`), 400, "jumlah"},
		"barang ganda":     {item(`[{"kode_barang":"B00001","jumlah":6},{"kode_barang":"b00001","jumlah":6}]`), 400, "lebih dari sekali"},
		"harga dikirim":    {item(`[{"kode_barang":"B00001","jumlah":1,"harga":1}]`), 400, "tidak dikenal"},
		"tanggal salah":    {`{"nip":"198001","tanggal":"30-09-2024","keterangan":"x","items":` + one + `}`, 400, "YYYY-MM-DD"},
		"tanggal besok":    {`{"nip":"198001","tanggal":"` + tomorrow + `","keterangan":"x","items":` + one + `}`, 400, "hari ini"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			app, repo := newStokApp(false)
			status, body := postStok(t, app, tc.body)
			if status != tc.status || !strings.Contains(body["message"].(string), tc.text) {
				t.Fatalf("%d %v", status, body["message"])
			}
			if len(repo.headers)+len(repo.lines) != 0 || repo.barang["B00001"].Stok != 10 {
				t.Fatal("tidak boleh ada tulisan")
			}
		})
	}
}

func TestStokKeluarFailureRollsBackAndHidesCause(t *testing.T) {
	app, repo := newStokApp(false)
	repo.lineErr = "B00002"
	status, body := postStok(t, app, validStokKeluar)
	if status != 500 || strings.Contains(body["message"].(string), "rahasia") {
		t.Fatalf("%d %v", status, body)
	}
	if len(repo.headers)+len(repo.lines) != 0 || repo.barang["B00001"].Stok != 10 {
		t.Fatal("barang pertama harus ikut dibatalkan")
	}
}

func TestStokKeluarRetry(t *testing.T) {
	app, repo := newStokApp(false)
	repo.failures = []error{repository.ErrDuplicateNumber, repository.ErrBusy}
	status, body := postStok(t, app, validStokKeluar)
	if status != 201 || repo.calls != 3 || body["data"].(map[string]any)["no_keluar"] != "SKNM240930003" {
		t.Fatalf("%d calls=%d %v", status, repo.calls, body)
	}
	if len(repo.headers) != 1 || repo.barang["B00001"].Stok != 7.5 {
		t.Fatal("stok hanya boleh berkurang sekali")
	}

	app, repo = newStokApp(false)
	repo.failures = []error{repository.ErrDuplicateNumber, repository.ErrDuplicateNumber, repository.ErrDuplicateNumber}
	if status, _ := postStok(t, app, validStokKeluar); status != 409 || repo.calls != 3 {
		t.Fatalf("%d calls=%d", status, repo.calls)
	}
}

func TestStokKeluarNumberExhausted(t *testing.T) {
	app, repo := newStokApp(false)
	repo.last = 999
	if status, _ := postStok(t, app, validStokKeluar); status != 409 || len(repo.headers) != 0 {
		t.Fatalf("status %d", status)
	}
}

func TestStokKeluarHistory(t *testing.T) {
	app, repo := newStokApp(false, barangnonmedis.ScopeStokKeluarRead, barangnonmedis.ScopeStokKeluarWrite)
	postStok(t, app, validStokKeluar)

	req := httptest.NewRequest("GET", "/api/v1/stok-keluar-nonmedis?jenis=J_1&dari=2024-09-01", nil)
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	for _, want := range []string{`"no_keluar":"SKNM240930001"`, `"petugas":"Petugas Uji"`, `"total":145000`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%d tanpa %s: %s", res.StatusCode, want, raw)
		}
	}
	if strings.Contains(string(raw), "stok_akhir") || repo.query.JenisPola != `J\_1` || repo.query.Dari.Format("2006-01-02") != "2024-09-01" {
		t.Fatalf("%+v %s", repo.query, raw)
	}

	bad, err := app.Test(httptest.NewRequest("GET", "/api/v1/stok-keluar-nonmedis?sampai=besok", nil), -1)
	if err != nil || bad.StatusCode != 400 {
		t.Fatalf("tanggal salah: %v %v", bad.StatusCode, err)
	}
	writeOnly, _ := newStokApp(false)
	denied, err := writeOnly.Test(httptest.NewRequest("GET", "/api/v1/stok-keluar-nonmedis", nil), -1)
	if err != nil || denied.StatusCode != 403 {
		t.Fatalf("tanpa scope read: %v %v", denied.StatusCode, err)
	}
}

func TestStokKeluarAccess(t *testing.T) {
	app, repo := newStokApp(false, "barang_nonmedis.write")
	if status, _ := postStok(t, app, validStokKeluar); status != 403 {
		t.Fatalf("tanpa scope = %d", status)
	}
	readOnly, repo2 := newStokApp(true)
	if status, _ := postStok(t, readOnly, validStokKeluar); status != 503 {
		t.Fatalf("read only = %d", status)
	}
	if repo.calls+repo2.calls != 0 {
		t.Fatal("database tidak boleh disentuh")
	}
}
