package executor

import (
	"fmt"
	"strings"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// BranchManager handles branch naming, creation, and allocation for the
// stacking strategy.
type BranchManager struct {
	git   *git.Repo
	cfg   spec.GitConfig
}

// NewBranchManager creates a BranchManager with the given Repo and config.
func NewBranchManager(repo *git.Repo, cfg spec.GitConfig) *BranchManager {
	return &BranchManager{git: repo, cfg: cfg}
}

// BranchName generates a branch name following the gooping/<mode>/<slug>[-<seq>] convention.
func (m *BranchManager) BranchName(mode spec.Mode, slug string, seq int) string {
	name := fmt.Sprintf("%s/%s/%s", m.cfg.BranchPrefix, string(mode), slug)
	if seq > 0 {
		name = fmt.Sprintf("%s-%d", name, seq)
	}
	return name
}

// CreateBranch checks out an existing branch or creates a new one from baseBranch.
func (m *BranchManager) CreateBranch(name, baseBranch string) error {
	if m.git.BranchExists(name) {
		return m.git.Checkout(name)
	}

	if err := m.git.Checkout(baseBranch); err != nil {
		return fmt.Errorf("checkout base %s: %w", baseBranch, err)
	}

	if err := m.git.CheckoutNewBranch(name); err != nil {
		return fmt.Errorf("create branch %s: %w", name, err)
	}

	return nil
}

// AllocateBranch allocates a new branch for the given session, slug, and mode,
// implementing the stacking strategy by branching from the last active branch.
func (m *BranchManager) AllocateBranch(sessionID, slug string, branches []spec.Branch, mode spec.Mode, baseBranch string) *spec.Branch {
	seq := 0
	for _, b := range branches {
		if strings.Contains(b.Name, slug) {
			seq++
		}
	}

	name := m.BranchName(mode, slug, seq)

	id := fmt.Sprintf("br_%s_%s_%d", sessionID[:8], slug, time.Now().UnixNano())

	baseIsGooping := false
	effectiveBase := baseBranch

	if len(branches) > 0 {
		lastBranch := branches[len(branches)-1]
		effectiveBase = lastBranch.Name
		baseIsGooping = true
	}

	return &spec.Branch{
		ID:            id,
		SessionID:     sessionID,
		Name:          name,
		BaseBranch:    effectiveBase,
		BaseIsGooping: baseIsGooping,
		IsActive:      true,
		DiffLines:     0,
		CreatedAt:     time.Now(),
	}
}

// RebaseHandler handles rebasing branches with fetch support.
type RebaseHandler struct {
	git        *git.Repo
	maxRetries int
}

// NewRebaseHandler creates a RebaseHandler with the given retry limit.
func NewRebaseHandler(repo *git.Repo, maxRetries int) *RebaseHandler {
	return &RebaseHandler{git: repo, maxRetries: maxRetries}
}

// RebaseBranch checks out the branch, fetches, and rebases onto baseBranch.
func (h *RebaseHandler) RebaseBranch(branch, baseBranch string) error {
	if err := h.git.Checkout(branch); err != nil {
		return fmt.Errorf("checkout %s: %w", branch, err)
	}

	if err := h.git.Fetch(); err != nil {
		return fmt.Errorf("fetch: %w", err)
	}

	if err := h.git.Rebase(branch, baseBranch); err != nil {
		return fmt.Errorf("rebase %s onto %s: %w", branch, baseBranch, err)
	}

	return nil
}

// UpdateDiffStats computes the diff line count between a branch and its base.
func (m *BranchManager) UpdateDiffStats(branchName, baseBranch string) (int, error) {
	lines, err := m.git.DiffStat(baseBranch)
	if err != nil {
		return 0, err
	}
	return lines, nil
}

// GetSlugFromPath derives a branch slug from a list of file paths.
func (m *BranchManager) GetSlugFromPath(paths []string) string {
	if len(paths) == 0 {
		return "work"
	}

	dir := paths[0]
	parts := strings.Split(dir, "/")
	if len(parts) > 2 {
		return strings.Join(parts[:2], "-")
	}
	return strings.ReplaceAll(dir, "/", "-")
}
