package executor

import (
	"fmt"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
)

// GitState manages the working tree state machine for entering and exiting
// phases with automatic stashing, checkout, and rollback.
type GitState struct {
	Git *git.Repo
}

// NewGitState creates a GitState wrapping the given Repo.
func NewGitState(repo *git.Repo) *GitState {
	return &GitState{Git: repo}
}

// EnterPhase stashes any uncommitted changes, checks out the expected branch,
// and fetches if the local branch is behind its upstream. Returns a stash ref
// that must be passed to ExitPhase.
func (g *GitState) EnterPhase(phaseName string, expectedBranch string) (stashRef string, err error) {
	if g.Git.HasUncommittedChanges() || g.Git.HasUntrackedFiles() {
		stashRef, err = g.Git.StashWithUntracked("gooping: " + phaseName)
		if err != nil {
			return "", fmt.Errorf("stash: %w", err)
		}
	}

	current := g.Git.CurrentBranch()
	if current != expectedBranch {
		if err := g.Git.Checkout(expectedBranch); err != nil {
			return stashRef, fmt.Errorf("checkout %s: %w", expectedBranch, err)
		}
	}

	if g.Git.IsBehind(expectedBranch) {
		if err := g.Git.Fetch(); err != nil {
			return stashRef, fmt.Errorf("fetch: %w", err)
		}
	}

	return stashRef, nil
}

// ExitPhase either drops the stash on success or resets + pops the stash on
// failure, restoring the original working tree state.
func (g *GitState) ExitPhase(success bool, phaseName string, stashRef string) {
	if success {
		if stashRef != "" {
			g.Git.StashDrop(stashRef)
		}
		return
	}

	g.Git.ResetHard("HEAD")
	g.Git.CleanFd()
	if stashRef != "" {
		g.Git.StashPop(stashRef)
	}
}
