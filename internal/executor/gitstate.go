package executor

import (
	"fmt"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
)

type GitState struct {
	Git *git.Repo
}

func NewGitState(repo *git.Repo) *GitState {
	return &GitState{Git: repo}
}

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
