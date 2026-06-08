// Package fingerprint provides file fingerprinting for detecting external
// changes via SHA-256 hashing and metadata comparison.
package fingerprint

import (
	"crypto/sha256"
	"fmt"
	"os"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Store defines the persistence interface for fingerprints.
type Store interface {
	Upsert(path, hash string, size int64, modTime time.Time) error
	Get(path string) (*spec.Fingerprint, error)
	Delete(path string) error
	GetAll() ([]spec.Fingerprint, error)
}

// Manager provides file fingerprint computation and change detection.
type Manager struct {
	store Store
}

// NewManager creates a Manager backed by the given Store.
func NewManager(store Store) *Manager {
	return &Manager{store: store}
}

// Compute returns the SHA-256 hash, size, and modification time for a file.
func (m *Manager) Compute(path string) (string, int64, time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", 0, time.Time{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, time.Time{}, err
	}

	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	return hash, info.Size(), info.ModTime(), nil
}

// HasChanged checks whether a file's fingerprint differs from the stored value.
func (m *Manager) HasChanged(path string) (bool, error) {
	currentHash, currentSize, currentModTime, err := m.Compute(path)
	if err != nil {
		if os.IsNotExist(err) {
			m.store.Delete(path)
			return true, nil
		}
		return false, err
	}

	stored, err := m.store.Get(path)
	if err != nil {
		return true, nil
	}

	return stored.Hash != currentHash || stored.Size != currentSize ||
		!stored.ModTime.Equal(currentModTime), nil
}

// Update computes and stores the fingerprint for a file.
func (m *Manager) Update(path string) error {
	hash, size, modTime, err := m.Compute(path)
	if err != nil {
		if os.IsNotExist(err) {
			return m.store.Delete(path)
		}
		return err
	}

	return m.store.Upsert(path, hash, size, modTime)
}

// DetectExternalChanges returns a list of files that have changed since their
// last fingerprint was recorded.
func (m *Manager) DetectExternalChanges(files []string) []string {
	var changed []string
	for _, f := range files {
		hasChanged, err := m.HasChanged(f)
		if err == nil && hasChanged {
			changed = append(changed, f)
		}
	}
	return changed
}

// Sync computes and stores fingerprints for all given files.
func (m *Manager) Sync(files []string) error {
	for _, f := range files {
		if err := m.Update(f); err != nil {
			return err
		}
	}
	return nil
}
