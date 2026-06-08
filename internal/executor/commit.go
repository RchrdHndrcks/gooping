package executor

import (
	"fmt"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
)

type CommitManager struct {
	git *git.Repo
}

func NewCommitManager(repo *git.Repo) *CommitManager {
	return &CommitManager{git: repo}
}

func (m *CommitManager) Commit(msg string) error {
	if err := m.git.AddAll(); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	if err := m.git.Commit(msg); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}

	return nil
}

func (m *CommitManager) CommitWithBody(msg, body string) error {
	if err := m.git.AddAll(); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	return m.git.CommitWithBody(msg, body)
}

func (m *CommitManager) IsClean() bool {
	return !m.git.HasUncommittedChanges() && !m.git.HasUntrackedFiles()
}
