package memory

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// MaxLearningsPerSession caps the number of stored learnings per session.
const MaxLearningsPerSession = 200

// LearningExtractor extracts structured learnings from CI failures and review
// comments, with deduplication.
type LearningExtractor struct {
	memory *Memory
}

// NewLearningExtractor creates a LearningExtractor backed by the given Memory.
func NewLearningExtractor(memory *Memory) *LearningExtractor {
	return &LearningExtractor{memory: memory}
}

// ExtractFromCIFailure saves a learning extracted from a CI failure log.
func (e *LearningExtractor) ExtractFromCIFailure(prNumber int, logs, diagnosis string) error {
	bodyHash := computeHash(fmt.Sprintf("ci_fail_%d_%s", prNumber, logs[:min(len(logs), 200)]))

	if e.memory.HasDuplicate(bodyHash) {
		return nil
	}

	count, _ := e.memory.GetLearnings("ci_failure", 1)
	if len(count) >= MaxLearningsPerSession {
		return nil
	}

	return e.memory.SaveLearning(
		"ci_failure",
		fmt.Sprintf("CI failure on PR #%d: %s", prNumber, diagnosis),
		bodyHash,
		extractKeywords(diagnosis),
		logs,
		prNumber,
	)
}

// ExtractFromReview saves a learning extracted from a PR review comment.
func (e *LearningExtractor) ExtractFromReview(prNumber int, comments string) error {
	bodyHash := computeHash(fmt.Sprintf("review_%d_%s", prNumber, comments[:min(len(comments), 200)]))

	if e.memory.HasDuplicate(bodyHash) {
		return nil
	}

	return e.memory.SaveLearning(
		"review",
		fmt.Sprintf("Review feedback on PR #%d: %s", prNumber, comments),
		bodyHash,
		extractKeywords(comments),
		comments,
		prNumber,
	)
}

// ExtractFromBuild saves a learning extracted from build output.
func (e *LearningExtractor) ExtractFromBuild(description, keywords string) error {
	bodyHash := computeHash(fmt.Sprintf("build_%s", description))

	if e.memory.HasDuplicate(bodyHash) {
		return nil
	}

	return e.memory.SaveLearning(
		"build",
		description,
		bodyHash,
		keywords,
		"",
		0,
	)
}

func computeHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h[:16])
}

func extractKeywords(text string) string {
	stopWords := map[string]bool{
		"the": true, "a": true, "an": true, "is": true, "are": true,
		"was": true, "were": true, "be": true, "been": true, "being": true,
		"have": true, "has": true, "had": true, "do": true, "does": true,
		"did": true, "will": true, "would": true, "could": true, "should": true,
		"may": true, "might": true, "can": true, "shall": true, "to": true,
		"of": true, "in": true, "for": true, "on": true, "with": true,
		"at": true, "by": true, "from": true, "as": true, "into": true,
		"through": true, "during": true, "before": true, "after": true,
		"above": true, "below": true, "between": true, "out": true,
		"off": true, "over": true, "under": true, "again": true,
		"further": true, "then": true, "once": true, "here": true,
		"there": true, "when": true, "where": true, "why": true, "how": true,
		"all": true, "each": true, "every": true, "both": true, "few": true,
		"more": true, "most": true, "other": true, "some": true, "such": true,
		"no": true, "nor": true, "not": true, "only": true, "own": true,
		"same": true, "so": true, "than": true, "too": true, "very": true,
		"this": true, "that": true, "these": true, "those": true,
	}

	words := strings.Fields(strings.ToLower(text))
	var keywords []string
	seen := make(map[string]bool)
	for _, w := range words {
		w = strings.Trim(w, ".,;:!?\"'()[]{}/\\")
		if len(w) < 4 || stopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		if len(keywords) < 10 {
			keywords = append(keywords, w)
		}
	}
	return strings.Join(keywords, ", ")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
