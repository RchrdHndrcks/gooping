package fingerprint

import (
	"crypto/sha256"
	"fmt"
	"os"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

type Store interface {
	Upsert(path, hash string, size int64, modTime time.Time) error
	Get(path string) (*spec.Fingerprint, error)
	Delete(path string) error
	GetAll() ([]spec.Fingerprint, error)
}

type Manager struct {
	store Store
}

func NewManager(store Store) *Manager {
	return &Manager{store: store}
}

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

func (m *Manager) Sync(files []string) error {
	for _, f := range files {
		if err := m.Update(f); err != nil {
			return err
		}
	}
	return nil
}
