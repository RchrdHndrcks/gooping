package observer

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/githubapi"
	"github.com/RchrdHndrcks/falopa/gooping/internal/llm"
	"github.com/RchrdHndrcks/falopa/gooping/internal/notifier"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// CIWatcher polls GitHub for CI check status on pending PRs and handles
// pass/fail results according to the configured autonomy level.
type CIWatcher struct {
	PollInterval time.Duration
	GitHub       *githubapi.Client
	DB           CIStore
	LLM          *llm.Client
	Notifier     *notifier.Notifier
}

// CIStore defines the database methods needed by CIWatcher.
type CIStore interface {
	GetPRsByCIStatus(status spec.CIStatus) []spec.PR
	SetCIStatus(pr spec.PR, status spec.CIStatus) error
	SetStatus(pr spec.PR, status spec.CIStatus) error
	IncrementRetries(pr spec.PR) error
	SaveFix(fix *spec.Fix) error
	GetSession(sessionID string) *spec.Session
}

// NewCIWatcher creates a CIWatcher with the given dependencies.
func NewCIWatcher(pollInterval time.Duration, github *githubapi.Client, db CIStore, llmClient *llm.Client, notifier *notifier.Notifier) *CIWatcher {
	return &CIWatcher{
		PollInterval: pollInterval,
		GitHub:       github,
		DB:           db,
		LLM:          llmClient,
		Notifier:     notifier,
	}
}

// Run starts the CI polling loop, checking pending PRs at each tick.
func (w *CIWatcher) Run(ctx context.Context, sessionID string) {
	ticker := time.NewTicker(w.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			prs := w.DB.GetPRsByCIStatus(spec.CIPending)
			for _, pr := range prs {
				if w.GitHub.RateLimitExceeded() {
					time.Sleep(30 * time.Second)
					continue
				}

				status, err := w.GitHub.GetCheckStatus(pr.Number)
				if err != nil {
					continue
				}

				switch string(status) {
				case "success":
					w.handlePass(sessionID, pr)
				case "failure":
					w.handleFail(sessionID, pr)
				}
			}
		}
	}
}

func (w *CIWatcher) handlePass(sessionID string, pr spec.PR) {
	w.DB.SetCIStatus(pr, spec.CIPassing)
	w.Notifier.CIPassed(pr.Number)

	session := w.DB.GetSession(sessionID)
	if session == nil {
		return
	}

	switch session.Autonomy {
	case spec.AutonomyLow:
		w.Notifier.Notify(fmt.Sprintf("CI passed for PR #%d. Ready for review.", pr.Number))
	case spec.AutonomyMedium:
		if err := w.GitHub.MarkReadyForReview(pr.Number); err != nil {
			log.Printf("Failed to mark PR #%d ready: %v", pr.Number, err)
		}
		w.Notifier.Notify(fmt.Sprintf("PR #%d: CI passed. Marked ready for review.", pr.Number))
	case spec.AutonomyHigh:
		if err := w.GitHub.MarkReadyForReview(pr.Number); err != nil {
			log.Printf("Failed to mark PR #%d ready: %v", pr.Number, err)
		}
		if err := w.GitHub.EnableAutoMerge(pr.Number, "merge"); err != nil {
			log.Printf("Failed to enable auto-merge for PR #%d: %v", pr.Number, err)
		}
		w.Notifier.Notify(fmt.Sprintf("PR #%d: CI passed. Auto-merge enabled.", pr.Number))
	}
}

func (w *CIWatcher) handleFail(sessionID string, pr spec.PR) {
	if pr.Retries >= pr.MaxRetries {
		w.DB.SetStatus(pr, spec.CIFailing)
		w.Notifier.Notify(fmt.Sprintf("CI failed after max retries for PR #%d", pr.Number))
		return
	}

	w.DB.SetStatus(pr, spec.CIFixing)
	w.DB.IncrementRetries(pr)
	w.Notifier.CIFailed(pr.Number)

	logs, err := w.GitHub.GetFailedLogs(pr.Number)
	if err != nil {
		log.Printf("Failed to get logs for PR #%d: %v", pr.Number, err)
		return
	}

	diagnosis := fmt.Sprintf("CI failure diagnosed for PR #%d", pr.Number)

	fix := spec.Fix{
		ID:        fmt.Sprintf("fix_%s_%d_%d", sessionID[:8], pr.Number, time.Now().UnixNano()),
		SessionID: sessionID,
		PRNumber:  pr.Number,
		PRRepo:    pr.Repo,
		Logs:      logs,
		Diagnosis: diagnosis,
		Summary:   diagnosis,
		Status:    spec.FixPending,
		CreatedAt: time.Now(),
	}

	w.DB.SaveFix(&fix)
}
