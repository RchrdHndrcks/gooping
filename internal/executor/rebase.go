package executor

import (
	"fmt"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
	"github.com/RchrdHndrcks/falopa/gooping/internal/llm"
)

// ConflictResolver resolves git merge conflicts by asking the LLM for
// resolutions, with retry logic and automatic rollback on failure.
type ConflictResolver struct {
	git        *git.Repo
	llm        *llm.Client
	maxRetries int
}

// NewConflictResolver creates a ConflictResolver with retry limit.
func NewConflictResolver(repo *git.Repo, llmClient *llm.Client, maxRetries int) *ConflictResolver {
	return &ConflictResolver{
		git:        repo,
		llm:        llmClient,
		maxRetries: maxRetries,
	}
}

// Resolve attempts to resolve conflicts up to maxRetries times. Each attempt
// asks the LLM for a resolution, applies it, and verifies with a rebase.
func (r *ConflictResolver) Resolve(branch, baseBranch, planDescription string) error {
	for attempt := 0; attempt < r.maxRetries; attempt++ {
		conflicts := r.git.GetConflicts()
		if conflicts == "" {
			return r.git.RebaseAndPush(branch, baseBranch)
		}

		resolution, err := r.resolveWithLLM(conflicts, planDescription)
		if err != nil {
			r.git.ResetHard("HEAD")
			continue
		}

		if err := r.applyResolution(resolution); err != nil {
			r.git.ResetHard("HEAD")
			continue
		}

		r.git.StageResolved()

		if err := r.git.RebaseAndPush(branch, baseBranch); err != nil {
			r.git.ResetHard("HEAD")
			continue
		}

		return nil
	}

	return fmt.Errorf("conflict resolution failed after %d retries", r.maxRetries)
}

func (r *ConflictResolver) resolveWithLLM(conflicts, planDescription string) (string, error) {
	prompt := fmt.Sprintf(`Resolve these git merge conflicts for the plan: %s

Conflicts:
%s

Output the resolved file content for each conflicted file.
`, planDescription, conflicts)

	resp, err := r.llm.Generate(r.llm.Model, `You are an expert at resolving git merge conflicts. Output the full resolved content for each conflicted file.`, prompt)
	if err != nil {
		return "", err
	}

	return resp.Text, nil
}

func (r *ConflictResolver) applyResolution(resolution string) error {
	return fmt.Errorf("resolution application not implemented: %s", resolution[:min(len(resolution), 100)])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
