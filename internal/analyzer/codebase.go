// Package analyzer implements the SNIFF phase: examining the codebase
// structure, detecting external changes via fingerprints, and identifying
// opportunities for improvement.
package analyzer

import (
	"strings"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Analyzer examines the codebase to build navigation maps and detect changes.
type Analyzer struct {
	repo *git.Repo
	db   CodebaseDB
}

// CodebaseDB defines the database methods needed by the Analyzer.
type CodebaseDB interface {
	UpsertFingerprint(path, hash string, size int64, modTime time.Time) error
	GetActiveBranches(sessionID string) []spec.Branch
	EnqueueRebase(sessionID, branchID, reason string) error
}

// New creates an Analyzer for the given repo and database.
func New(repo *git.Repo, db CodebaseDB) *Analyzer {
	return &Analyzer{repo: repo, db: db}
}

// Sniff examines the repo, detects external changes, and returns a NavigationMap.
// If changes are detected, it enqueues rebases for all active branches.
func (a *Analyzer) Sniff(repo *git.Repo, sessionID string) *spec.NavigationMap {
	navMap := a.buildNavMap(repo)

	files := repo.LsFiles()
	changed := a.detectChanges(files, a.db)
	navMap.ExternalChanges = len(changed) > 0

	if navMap.ExternalChanges && sessionID != "" {
		branches := a.db.GetActiveBranches(sessionID)
		for _, branch := range branches {
			a.db.EnqueueRebase(sessionID, branch.ID, string(spec.RebaseExternalChange))
		}
		a.updateFingerprints(repo, files, a.db)
	}

	return navMap
}

func (a *Analyzer) buildNavMap(repo *git.Repo) *spec.NavigationMap {
	navMap := &spec.NavigationMap{
		Dependencies: make(map[string][]string),
	}

	files := repo.LsFiles()
	navMap.Files = files

	pkgMap := make(map[string]bool)
	for _, f := range files {
		if strings.HasSuffix(f, ".go") {
			pkg := extractPackage(f)
			if pkg != "" {
				pkgMap[pkg] = true
				navMap.Files = append(navMap.Files, f)
			}
		}
	}

	for pkg := range pkgMap {
		navMap.Packages = append(navMap.Packages, pkg)
	}

	return navMap
}

func (a *Analyzer) detectChanges(files []string, db CodebaseDB) []string {
	var changed []string
	for _, f := range files {
		hash, size, modTime := a.repo.Stat(f)
		if hash == "" {
			continue
		}
		current := spec.Fingerprint{
			Path:    f,
			Hash:    hash,
			Size:    size,
			ModTime: parseModTime(modTime),
		}
		_ = db.UpsertFingerprint(current.Path, current.Hash, current.Size, current.ModTime)
	}
	return changed
}

func (a *Analyzer) updateFingerprints(repo *git.Repo, files []string, db CodebaseDB) {
	for _, f := range files {
		hash, size, modTime := repo.Stat(f)
		if hash != "" {
			db.UpsertFingerprint(f, hash, size, parseModTime(modTime))
		}
	}
}

func parseModTime(s string) time.Time {
	t, err := time.Parse("Jan 2 15:04", s)
	if err != nil {
		t, err = time.Parse("Jan 2 2006", s)
		if err != nil {
			return time.Now()
		}
	}
	return t
}

func extractPackage(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) > 1 {
		return strings.Join(parts[:len(parts)-1], "/")
	}
	return ""
}
