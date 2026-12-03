package repository

import (
	"api-simrs/internal/modules/client/model"
	"api-simrs/internal/shared/utils"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ErrNotFound client tidak ada di clients.json.
var ErrNotFound = errors.New("client tidak ditemukan")

var (
	clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,63}$`)
	// scopePattern format scope `<sumber>.<aksi>`, mis. barang_nonmedis.read.
	scopePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
)

// ClientRepository daftar aplikasi klien (hanya dibaca).
type ClientRepository interface {
	FindByClientID(ctx context.Context, clientID string) (model.Client, error)
}

// FileClientRepository membaca clients.json dan file public key yang ditulis manual oleh admin.
//
// File dibaca ulang otomatis bila berubah (dicek lewat waktu modifikasi), jadi menambah client,
// menonaktifkan, mengganti scope, atau mengganti key langsung berlaku tanpa restart. Bila
// clients.json yang baru salah tulis, versi terakhir yang benar tetap dipakai dan
// kesalahannya dicatat di log.
type FileClientRepository struct {
	path string

	mu      sync.Mutex
	loaded  bool
	clients []model.Client
	stamps  map[string]stamp // clients.json + semua file key
	lastErr string
}

type stamp struct {
	modTime time.Time
	size    int64
	exists  bool
}

var _ ClientRepository = (*FileClientRepository)(nil)

func NewFileClientRepository(path string) *FileClientRepository {
	return &FileClientRepository{path: path}
}

// Load membaca dan memvalidasi file sekarang juga. Dipakai saat start dan oleh CLI client:check.
func (r *FileClientRepository) Load() ([]model.Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	clients, stamps, err := r.read()
	if err != nil {
		return nil, err
	}
	r.clients, r.stamps, r.loaded = clients, stamps, true
	return append([]model.Client{}, clients...), nil
}

func (r *FileClientRepository) FindByClientID(_ context.Context, clientID string) (model.Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refresh(); err != nil {
		return model.Client{}, err
	}
	for _, client := range r.clients {
		if client.ClientID == clientID {
			return client, nil
		}
	}
	return model.Client{}, ErrNotFound
}

// refresh baca ulang bila clients.json atau salah satu file key berubah.
func (r *FileClientRepository) refresh() error {
	if r.loaded && !r.changed() {
		return nil
	}
	clients, stamps, err := r.read()
	if err != nil {
		if !r.loaded {
			return err
		}
		if msg := err.Error(); msg != r.lastErr {
			slog.Error("clients.json tidak dipakai, versi sebelumnya tetap berlaku", "file", r.path, "error", err)
			r.lastErr = msg
		}
		r.stamps = stamps // jangan coba baca ulang sampai file berubah lagi
		return nil
	}
	if r.loaded {
		slog.Info("daftar client dibaca ulang", "file", r.path, "jumlah", len(clients))
	}
	r.clients, r.stamps, r.loaded, r.lastErr = clients, stamps, true, ""
	return nil
}

func (r *FileClientRepository) changed() bool {
	for path, old := range r.stamps {
		if statOf(path) != old {
			return true
		}
	}
	return false
}

func statOf(path string) stamp {
	info, err := os.Stat(path)
	if err != nil {
		return stamp{}
	}
	return stamp{modTime: info.ModTime(), size: info.Size(), exists: true}
}

func (r *FileClientRepository) read() ([]model.Client, map[string]stamp, error) {
	stamps := map[string]stamp{r.path: statOf(r.path)}

	raw, err := os.ReadFile(r.path)
	if err != nil {
		return nil, stamps, fmt.Errorf("gagal membaca %s: %w", r.path, err)
	}
	var file model.File
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields() // salah ketik nama field (mis. "scope") langsung ketahuan
	if err := dec.Decode(&file); err != nil {
		return nil, stamps, fmt.Errorf("isi %s bukan JSON yang valid: %w", r.path, err)
	}

	dir := filepath.Dir(r.path)
	seen := map[string]bool{}
	clients := make([]model.Client, 0, len(file.Clients))
	for i, entry := range file.Clients {
		label := fmt.Sprintf("clients[%d]", i)
		if entry.ClientID != "" {
			label = fmt.Sprintf("client %q", entry.ClientID)
		}
		client, err := validate(entry, dir)
		if err != nil {
			return nil, stamps, fmt.Errorf("%s: %w", label, err)
		}
		if seen[client.ClientID] {
			return nil, stamps, fmt.Errorf("%s: client_id dipakai lebih dari sekali", label)
		}
		seen[client.ClientID] = true

		stamps[client.KeyFile] = statOf(client.KeyFile)
		client.Key, client.KeyErr = readKey(client.KeyFile)
		if client.KeyErr != nil {
			slog.Error("public key client tidak bisa dipakai", "client_id", client.ClientID, "error", client.KeyErr)
		}
		clients = append(clients, client)
	}
	return clients, stamps, nil
}

func validate(entry model.Entry, dir string) (model.Client, error) {
	if !clientIDPattern.MatchString(entry.ClientID) {
		return model.Client{}, errors.New("client_id wajib, 2-64 karakter huruf/angka/_/- tanpa spasi (mis. TICKET_APPS)")
	}
	if strings.TrimSpace(entry.Name) == "" {
		return model.Client{}, errors.New("name wajib diisi")
	}
	keyFile, err := keyPath(dir, entry.PublicKeyFile)
	if err != nil {
		return model.Client{}, err
	}
	for _, scope := range entry.Scopes {
		if !scopePattern.MatchString(scope) {
			return model.Client{}, fmt.Errorf("scope %q tidak valid, format: <sumber>.<aksi>, mis. barang_nonmedis.read", scope)
		}
	}
	scopes := entry.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return model.Client{
		ClientID: entry.ClientID,
		Name:     strings.TrimSpace(entry.Name),
		KeyFile:  keyFile,
		Scopes:   scopes,
		Active:   entry.Active == nil || *entry.Active,
	}, nil
}

// keyPath file key harus di dalam folder clients.json (tidak boleh keluar lewat ../ atau path absolut).
func keyPath(dir, file string) (string, error) {
	if strings.TrimSpace(file) == "" {
		return "", errors.New("public_key_file wajib diisi, mis. keys/ticket.pem")
	}
	if filepath.IsAbs(file) || strings.HasPrefix(file, "/") || strings.HasPrefix(file, `\`) {
		return "", errors.New("public_key_file harus relatif terhadap folder clients.json, mis. keys/ticket.pem")
	}
	full := filepath.Join(dir, file)
	rel, err := filepath.Rel(dir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("public_key_file harus berada di dalam folder clients.json")
	}
	return full, nil
}

func readKey(path string) (utils.PublicKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return utils.PublicKey{}, fmt.Errorf("gagal membaca %s: %w", path, err)
	}
	text := string(raw)
	if strings.Contains(text, "PRIVATE KEY") {
		return utils.PublicKey{}, fmt.Errorf("%s berisi PRIVATE key; yang disimpan di sini hanya PUBLIC key", path)
	}
	return utils.ParsePublicKey(text)
}
