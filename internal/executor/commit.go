package executor

import (
	"fmt"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
)

// CommitManager provides convenience methods for creating git commits with
// automatic staging.
type CommitManager struct {
	git *git.Repo
}

// NewCommitManager creates a CommitManager backed by the given Repo.
func NewCommitManager(repo *git.Repo) *CommitManager {
	return &CommitManager{git: repo}
}

// Commit adds all changes and creates a commit with the given message.
func (m *CommitManager) Commit(msg string) error {
	if err := m.git.AddAll(); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	if err := m.git.Commit(msg); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}

	return nil
}

// CommitWithBody adds all changes and creates a commit with separate subject
// and body.
func (m *CommitManager) CommitWithBody(msg, body string) error {
	if err := m.git.AddAll(); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	return m.git.CommitWithBody(msg, body)
}

// IsClean returns true if there are no uncommitted changes or untracked files.
func (m *CommitManager) IsClean() bool {
	return !m.git.HasUncommittedChanges() && !m.git.HasUntrackedFiles()
}
