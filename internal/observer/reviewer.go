package observer

import (
	"fmt"
	"log"

	"github.com/RchrdHndrcks/falopa/gooping/internal/githubapi"
	"github.com/RchrdHndrcks/falopa/gooping/internal/llm"
	"github.com/RchrdHndrcks/falopa/gooping/internal/memory"
)

// Reviewer monitors PR review comments and extracts learnings from human
// feedback.
type Reviewer struct {
	github             *githubapi.Client
	llm                *llm.Client
	learningExtractor  *memory.LearningExtractor
}

// NewReviewer creates a Reviewer with the given dependencies.
func NewReviewer(github *githubapi.Client, llmClient *llm.Client, learningExtractor *memory.LearningExtractor) *Reviewer {
	return &Reviewer{
		github:             github,
		llm:                llmClient,
		learningExtractor: learningExtractor,
	}
}

// CheckForReviewComments fetches comments on a PR and extracts learnings
// from non-gooping comments.
func (r *Reviewer) CheckForReviewComments(prNumber int) error {
	comments, err := r.github.GetComments(prNumber)
	if err != nil {
		return fmt.Errorf("get comments: %w", err)
	}

	for _, comment := range comments {
		if r.isGoopingComment(comment.Body) {
			continue
		}

		r.learningExtractor.ExtractFromReview(prNumber, comment.Body)
	}

	return nil
}

func (r *Reviewer) isGoopingComment(body string) bool {
	return len(body) > 10 && body[:11] == "<!-- gooping -->"
}

// AnalyzeReviewComments fetches and logs review comments, filtering out
// gooping's own comments.
func (r *Reviewer) AnalyzeReviewComments(prNumber int) error {
	comments, err := r.github.GetComments(prNumber)
	if err != nil {
		return err
	}

	var reviewComments string
	for _, c := range comments {
		if !r.isGoopingComment(c.Body) {
			reviewComments += fmt.Sprintf("User %s: %s\n", c.User.Login, c.Body)
		}
	}

	if reviewComments == "" {
		return nil
	}

	log.Printf("Review comments on PR #%d:\n%s", prNumber, reviewComments)
	return nil
}
