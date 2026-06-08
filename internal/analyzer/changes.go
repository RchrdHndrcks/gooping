package analyzer

import (
	"crypto/sha256"
	"fmt"
	"time"
)

type ExternalChanges struct {
	Files        []string
	SessionID    string
	DetectedAt   time.Time
}

func (a *Analyzer) DetectExternalChanges(files []string) *ExternalChanges {
	if len(files) == 0 {
		return nil
	}

	changed := a.detectChanges(files, a.db)
	if len(changed) == 0 {
		return nil
	}

	return &ExternalChanges{
		Files:      changed,
		DetectedAt: time.Now(),
	}
}

func computeFileHash(data []byte) string {
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h)
}
