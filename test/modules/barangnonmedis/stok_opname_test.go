package barangnonmedis_test

import (
	"api-simrs/internal/modules/barangnonmedis"
	"api-simrs/internal/modules/barangnonmedis/repository"
	"api-simrs/internal/providers"
	"api-simrs/internal/shared/auth"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

// fakeOpnameRepo data contoh buatan, bukan data SIMRS. Transaction meniru commit / rollback.
type fakeOpnameRepo struct {
	barang  map[string]repository.StokBarang
	lines   []repository.StokOpnameLine
	counted string // kode yang dianggap sudah diopname
	query   repository.StokKeluarQuery
	koreksi []repository.StokOpnameKoreksi
}

func (r *fakeOpnameRepo) Transaction(_ context.Context, fn func(repository.StokOpnameTx) error) error {
	barang, lines := maps.Clone(r.barang), len(r.lines)
	if err := fn(r); err != nil {
		r.barang, r.lines = barang, r.lines[:lines]
		return err
	}
	return nil
}

func (r *fakeOpnameRepo) LockBarang(_ context.Context, kode string) (repository.StokBarang, error) {
	b, ok := r.barang[kode]
	if !ok {
		return b, repository.ErrNotFound
	}
	return b, nil
}

func (r *fakeOpnameRepo) Create(_ context.Context, l repository.StokOpnameLine) error {
	if l.KodeBarang == r.counted {
		return repository.ErrSudahOpname
	}
	r.lines = append(r.lines, l)
	b := r.barang[l.KodeBarang]
	b.Stok = float64(l.Real)
	r.barang[l.KodeBarang] = b
	return nil
}

func (r *fakeOpnameRepo) Count(_ context.Context, q repository.StokKeluarQuery) (int, error) {
	r.query = q
	return len(r.lines), nil
}

func (r *fakeOpnameRepo) List(context.Context, repository.StokKeluarQuery) ([]repository.StokOpnameRow, error) {
	rows := make([]repository.StokOpnameRow, 0, len(r.lines))
	for _, l := range r.lines {
		rows = append(rows, repository.StokOpnameRow{StokOpnameLine: l, Nama: r.barang[l.KodeBarang].Nama})
	}
	return rows, nil
}

func (r *fakeOpnameRepo) find(kode string, tanggal time.Time) int {
	for i, l := range r.lines {
		if l.KodeBarang == kode && l.Tanggal.Equal(tanggal) {
			return i
		}
	}
	return -1
}

func (r *fakeOpnameRepo) LockOpname(_ context.Context, kode string, tanggal time.Time) (repository.StokOpnameLine, error) {
	if i := r.find(kode, tanggal); i >= 0 {
		return r.lines[i], nil
	}
	return repository.StokOpnameLine{}, repository.ErrNotFound
}

func (r *fakeOpnameRepo) HasNewer(_ context.Context, kode string, tanggal time.Time) (bool, error) {
	for _, l := range r.lines {
		if l.KodeBarang == kode && l.Tanggal.After(tanggal) {
			return true, nil
		}
	}
	return false, nil
}

func (r *fakeOpnameRepo) Update(_ context.Context, k repository.StokOpnameKoreksi) error {
	r.lines[r.find(k.KodeBarang, k.Tanggal)] = k.StokOpnameLine
	r.koreksi = append(r.koreksi, k)
	b := r.barang[k.KodeBarang]
	b.Stok = k.StokAkhir
	r.barang[k.KodeBarang] = b
	return nil
}

func (r *fakeOpnameRepo) Find(ctx context.Context, kode string, tanggal time.Time) (repository.StokOpnameInfo, error) {
	line, err := r.LockOpname(ctx, kode, tanggal)
	if err != nil {
		return repository.StokOpnameInfo{}, err
	}
	newer, _ := r.HasNewer(ctx, kode, tanggal)
	b := r.barang[kode]
	return repository.StokOpnameInfo{
		StokOpnameRow: repository.StokOpnameRow{StokOpnameLine: line, Nama: b.Nama}, StokSekarang: b.Stok, Aktif: b.Aktif, AdaSesudah: newer,
	}, nil
}

func newOpnameApp(readOnly bool, scopes ...string) (*fiber.App, *fakeOpnameRepo) {
	if scopes == nil {
		scopes = []string{barangnonmedis.ScopeStokOpnameWrite, barangnonmedis.ScopeStokOpnameRead}
	}
	repo := &fakeOpnameRepo{barang: newFakeStokRepo().barang}
	repo.barang["PECAHAN"] = repository.StokBarang{Kode: "PECAHAN", Stok: 2.5, Aktif: true}
	app := fiber.New(providers.FiberGlobalConfig(nil))
	protected := app.Group("/api/v1", func(c *fiber.Ctx) error {
		c.SetUserContext(auth.WithClient(c.UserContext(), &auth.CurrentClient{ClientID: "TICKET_APPS", Scopes: scopes}))
		return c.Next()
	})
	barangnonmedis.NewWithRepositories(newFakeRepo(), newFakeStokRepo(), repo, readOnly, pegawai).Register(protected)
	return app, repo
}

func opnameRequest(t *testing.T, app *fiber.App, method, target, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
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

const opnameURL = "/api/v1/stok-opname-nonmedis"

// B00001 stok 10 harga 50000 (kurang 3), B00002 stok 3 harga 20000 (lebih 2).
const validOpname = `{"nip":"198001","keterangan":" opname  gudang ","items":[
	{"kode_barang":"B00002","real":5,"stok_sistem":3},{"kode_barang":"B00001","real":7,"stok_sistem":10}]}`

func TestStokOpnameCreate(t *testing.T) {
	app, repo := newOpnameApp(false)
	status, body := opnameRequest(t, app, "POST", opnameURL, validOpname)
	if status != 201 {
		t.Fatalf("status %d: %v", status, body)
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	want := []repository.StokOpnameLine{
		{KodeBarang: "B00001", Tanggal: today, Harga: 50000, Stok: 10, Real: 7, Selisih: 3, NilaiHilang: 150000, Keterangan: "opname gudang", NIP: "198001"},
		{KodeBarang: "B00002", Tanggal: today, Harga: 20000, Stok: 3, Real: 5, Lebih: 2, NilaiLebih: 40000, Keterangan: "opname gudang", NIP: "198001"},
	}
	if len(repo.lines) != 2 || repo.lines[0] != want[0] || repo.lines[1] != want[1] {
		t.Fatalf("rincian %+v", repo.lines)
	}
	if repo.barang["B00001"].Stok != 7 || repo.barang["B00002"].Stok != 5 {
		t.Fatalf("stok %v", repo.barang)
	}

	status, body = opnameRequest(t, app, "GET", opnameURL+"?jenis=J01&dari=2026-12-01&per_page=10", "")
	data := body["data"].(map[string]any)
	if status != 200 || len(data["items"].([]any)) != 2 || repo.query.JenisPola != "J01" || repo.query.Limit != 10 {
		t.Fatalf("riwayat %d %v %+v", status, body, repo.query)
	}
}

func TestStokOpnameRefusals(t *testing.T) {
	item := func(items string) string { return `{"nip":"198001","keterangan":"x","items":[` + items + `]}` }
	cases := map[string]struct {
		body   string
		status int
		text   string
	}{
		"stok berubah":   {item(`{"kode_barang":"B00001","real":7,"stok_sistem":12}`), 409, "sudah berubah (sekarang 10)"},
		"stok pecahan":   {item(`{"kode_barang":"PECAHAN","real":2,"stok_sistem":2}`), 422, "tidak bulat"},
		"barang dihapus": {item(`{"kode_barang":"B00003","real":1,"stok_sistem":5}`), 422, "sudah dihapus"},
		"tak ada":        {item(`{"kode_barang":"B09999","real":1,"stok_sistem":5}`), 422, "tidak ditemukan"},
		"real negatif":   {item(`{"kode_barang":"B00001","real":-1,"stok_sistem":10}`), 400, "real"},
		"real pecahan":   {item(`{"kode_barang":"B00001","real":1.5,"stok_sistem":10}`), 400, "JSON"},
		"tanpa stok":     {item(`{"kode_barang":"B00001","real":1}`), 400, "stok_sistem"},
		"dobel":          {item(`{"kode_barang":"B00001","real":1,"stok_sistem":10},{"kode_barang":"b00001","real":1,"stok_sistem":10}`), 400, "lebih dari sekali"},
		"kosong":         {item(``), 400, "items"},
		"keterangan":     {`{"nip":"198001","keterangan":"` + strings.Repeat("a", 61) + `","items":[]}`, 400, "60"},
		"bukan petugas":  {`{"nip":"BUKAN","keterangan":"x","items":[{"kode_barang":"B00001","real":1,"stok_sistem":10}]}`, 422, "petugas"},
		"field asing":    {`{"nip":"198001","tanggal":"2020-01-01"}`, 400, "tidak dikenal"},
	}
	for name, c := range cases {
		app, repo := newOpnameApp(false)
		status, body := opnameRequest(t, app, "POST", opnameURL, c.body)
		message, _ := json.Marshal(body)
		if status != c.status || !strings.Contains(string(message), c.text) || len(repo.lines) != 0 {
			t.Errorf("%s: %d %s", name, status, message)
		}
	}
}

func TestStokOpnameSecondItemFailureRollsBack(t *testing.T) {
	app, repo := newOpnameApp(false)
	repo.counted = "B00002"
	status, body := opnameRequest(t, app, "POST", opnameURL, validOpname)
	if status != 409 || !strings.Contains(body["message"].(string), "sudah diopname") {
		t.Fatalf("%d %v", status, body)
	}
	if len(repo.lines) != 0 || repo.barang["B00001"].Stok != 10 {
		t.Fatalf("tidak batal: %+v %v", repo.lines, repo.barang["B00001"])
	}
}

func TestStokOpnameGuards(t *testing.T) {
	app, repo := newOpnameApp(true)
	if status, _ := opnameRequest(t, app, "POST", opnameURL, validOpname); status != 503 {
		t.Fatalf("read-only: %d", status)
	}
	app, repo = newOpnameApp(false, barangnonmedis.ScopeStokKeluarWrite)
	if status, _ := opnameRequest(t, app, "POST", opnameURL, validOpname); status != 403 {
		t.Fatalf("scope tulis: %d", status)
	}
	if status, _ := opnameRequest(t, app, "GET", opnameURL, ""); status != 403 {
		t.Fatalf("scope baca: %d", status)
	}
	if len(repo.lines) != 0 {
		t.Fatal("tidak boleh menyimpan")
	}
}

// Opname 1 Des: sistem 10, fisik 7. Sesudahnya 2 keluar, jadi stok sekarang 5.
func counted(repo *fakeOpnameRepo, dates ...int) {
	for _, d := range dates {
		repo.lines = append(repo.lines, repository.StokOpnameLine{
			KodeBarang: "B00001", Tanggal: time.Date(2026, 12, d, 0, 0, 0, 0, time.Local), Harga: 50000,
			Stok: 10, Real: 7, Selisih: 3, NilaiHilang: 150000, Keterangan: "awal", NIP: "198001",
		})
	}
	b := repo.barang["B00001"]
	b.Stok = 5
	repo.barang["B00001"] = b
}

const koreksiURL = opnameURL + "/B00001/2026-12-01"

func TestStokOpnameKoreksiShiftsStock(t *testing.T) {
	app, repo := newOpnameApp(false)
	counted(repo, 1)
	status, body := opnameRequest(t, app, "PUT", koreksiURL, `{"nip":"198001","keterangan":" salah  hitung ","real":12,"real_lama":7}`)
	if status != 200 {
		t.Fatalf("%d %v", status, body)
	}
	line := repo.lines[0]
	if line.Real != 12 || line.Selisih != 0 || line.NilaiHilang != 0 || line.Lebih != 2 || line.NilaiLebih != 100000 || line.Stok != 10 || line.Keterangan != "salah hitung" {
		t.Fatalf("opname %+v", line)
	}
	if k := repo.koreksi[0]; k.StokAwal != 5 || k.StokAkhir != 10 || repo.barang["B00001"].Stok != 10 {
		t.Fatalf("stok %+v", k)
	}
	data := body["data"].(map[string]any)
	if data["stok_sekarang"].(float64) != 10 || data["bisa_diubah"] != true {
		t.Fatalf("jawaban %v", data)
	}
}

func TestStokOpnameKoreksiRefusals(t *testing.T) {
	cases := map[string]struct {
		url, body string
		dates     []int
		status    int
		text      string
	}{
		"sudah diubah":     {koreksiURL, `{"nip":"198001","keterangan":"x","real":8,"real_lama":6}`, []int{1}, 409, "sudah diubah"},
		"ada yang baru":    {koreksiURL, `{"nip":"198001","keterangan":"x","real":8,"real_lama":7}`, []int{1, 2}, 409, "lebih baru"},
		"jadi minus":       {koreksiURL, `{"nip":"198001","keterangan":"x","real":1,"real_lama":7}`, []int{1}, 409, "minus"},
		"tak ada":          {opnameURL + "/B00001/2026-11-30", `{"nip":"198001","keterangan":"x","real":8,"real_lama":7}`, []int{1}, 404, "tidak ditemukan"},
		"tanggal salah":    {opnameURL + "/B00001/kemarin", `{"nip":"198001","keterangan":"x","real":8,"real_lama":7}`, []int{1}, 400, "YYYY-MM-DD"},
		"tanpa real_lama":  {koreksiURL, `{"nip":"198001","keterangan":"x","real":8}`, []int{1}, 400, "real_lama"},
		"bukan petugas":    {koreksiURL, `{"nip":"BUKAN","keterangan":"x","real":8,"real_lama":7}`, []int{1}, 422, "petugas"},
		"ubah stok sistem": {koreksiURL, `{"nip":"198001","keterangan":"x","real":8,"real_lama":7,"stok":1}`, []int{1}, 400, "tidak dikenal"},
	}
	for name, c := range cases {
		app, repo := newOpnameApp(false)
		counted(repo, c.dates...)
		status, body := opnameRequest(t, app, "PUT", c.url, c.body)
		message, _ := json.Marshal(body)
		if status != c.status || !strings.Contains(string(message), c.text) || len(repo.koreksi) != 0 {
			t.Errorf("%s: %d %s", name, status, message)
		}
	}
}

func TestStokOpnameKoreksiGuards(t *testing.T) {
	body := `{"nip":"198001","keterangan":"x","real":8,"real_lama":7}`
	app, repo := newOpnameApp(true)
	counted(repo, 1)
	if status, _ := opnameRequest(t, app, "PUT", koreksiURL, body); status != 503 {
		t.Fatalf("read-only: %d", status)
	}
	app, repo = newOpnameApp(false, barangnonmedis.ScopeStokOpnameRead)
	counted(repo, 1, 2)
	if status, _ := opnameRequest(t, app, "PUT", koreksiURL, body); status != 403 {
		t.Fatalf("scope tulis: %d", status)
	}
	status, out := opnameRequest(t, app, "GET", koreksiURL, "")
	if data := out["data"].(map[string]any); status != 200 || data["bisa_diubah"] != false || !strings.Contains(data["alasan"].(string), "lebih baru") {
		t.Fatalf("detail %d %v", status, out)
	}
}
