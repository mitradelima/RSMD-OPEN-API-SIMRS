// Package testutil fake dependensi untuk test.
package testutil

import (
	"api-simrs/internal/shared/middleware"
	"sync"
)

// FakeAudit AuditRecorder yang menyimpan entri di memori.
type FakeAudit struct {
	mu      sync.Mutex
	Entries []middleware.AuditEntry
}

func (f *FakeAudit) Record(entry middleware.AuditEntry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Entries = append(f.Entries, entry)
}

func (f *FakeAudit) All() []middleware.AuditEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]middleware.AuditEntry{}, f.Entries...)
}
