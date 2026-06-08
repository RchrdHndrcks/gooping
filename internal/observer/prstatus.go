// Package observer implements background watchers that monitor CI status and
// PR lifecycle (merged/closed) asynchronously from the main agent loop.
package observer

import (
	"context"
	"log"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/githubapi"
	"github.com/RchrdHndrcks/falopa/gooping/internal/notifier"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// PRStatusWatcher polls GitHub for PR status changes (merged/closed) and
// handles re-targeting of stacked branches when a base PR is merged.
type PRStatusWatcher struct {
	PollInterval time.Duration
	GitHub       *githubapi.Client
	DB           PRStore
	Notifier     *notifier.Notifier
	Config       PRWatcherConfig
}

// PRWatcherConfig holds configuration for the PR status watcher.
type PRWatcherConfig struct {
	BaseBranch string
}

// PRStore defines the database methods needed by PRStatusWatcher.
type PRStore interface {
	GetOpenPRs(sessionID string) []spec.PR
	MarkPRMerged(pr spec.PR) error
	MarkPRClosed(pr spec.PR) error
	EndBranch(branchID string) error
	GetBranchesByBase(baseBranch string) []spec.Branch
	ReTargetBranch(branchID, newBase string) error
	MarkBranchStale(branchID string) error
	GetPRByBranchID(branchID string) *spec.PR
	EnqueueRebase(sessionID, branchID, reason string) error
}

// NewPRStatusWatcher creates a PRStatusWatcher with the given dependencies.
func NewPRStatusWatcher(pollInterval time.Duration, github *githubapi.Client, db PRStore, notifier *notifier.Notifier, cfg PRWatcherConfig) *PRStatusWatcher {
	return &PRStatusWatcher{
		PollInterval: pollInterval,
		GitHub:       github,
		DB:           db,
		Notifier:     notifier,
		Config:       cfg,
	}
}

// Run starts the polling loop, checking each open PR for status changes.
func (w *PRStatusWatcher) Run(ctx context.Context, sessionID string) {
	ticker := time.NewTicker(w.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			prs := w.DB.GetOpenPRs(sessionID)
			for _, pr := range prs {
				ghPR, err := w.GitHub.GetPR(pr.Number)
				if err != nil {
					continue
				}

				switch {
				case ghPR.Merged:
					w.handleMerged(pr)
				case ghPR.State == "closed":
					w.handleClosed(pr)
				}
			}
		}
	}
}

func (w *PRStatusWatcher) handleMerged(pr spec.PR) {
	w.DB.MarkPRMerged(pr)
	w.DB.EndBranch(pr.BranchID)

	stacked := w.DB.GetBranchesByBase(pr.Title)
	for _, branch := range stacked {
		if branchPR := w.DB.GetPRByBranchID(branch.ID); branchPR != nil {
			if err := w.GitHub.ChangePRBase(branchPR.Number, w.Config.BaseBranch); err != nil {
				log.Printf("Failed to re-target PR #%d: %v", branchPR.Number, err)
			}
		}

		w.DB.ReTargetBranch(branch.ID, w.Config.BaseBranch)
		w.DB.MarkBranchStale(branch.ID)
	}

	w.Notifier.PRMerged(pr.Number, len(stacked))
}

func (w *PRStatusWatcher) handleClosed(pr spec.PR) {
	w.DB.MarkPRClosed(pr)
	w.DB.EndBranch(pr.BranchID)
	w.Notifier.PRClosed(pr.Number)
}
