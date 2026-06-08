// Package agent implements the core Agent type that coordinates session
// lifecycle, recovery, goal completion, loop detection, and background tasks
// like rebase scheduling.
package agent

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
	"github.com/RchrdHndrcks/falopa/gooping/internal/memory"
	"github.com/RchrdHndrcks/falopa/gooping/internal/notifier"
	"github.com/RchrdHndrcks/falopa/gooping/internal/observer"
	"github.com/RchrdHndrcks/falopa/gooping/internal/planner"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// AgentDB defines the database interface required by the Agent.
type AgentDB interface {
	GetLastActiveSession() *spec.Session
	GetLastAction(sessionID string) *spec.Action
	CreateSession(session *spec.Session) error
	UpdateSession(session *spec.Session) error
	DeleteAction(id string) error
	UpdateAction(action *spec.Action) error
	CreateAction(action *spec.Action) error
	GetActionByHash(sessionID, hash string) *spec.Action
	CreateBranch(branch *spec.Branch) error
	EndBranch(branchID string) error
	ReTargetBranch(branchID, newBase string) error
	MarkBranchStale(branchID string) error
	GetBranchesByBase(baseBranch string) []spec.Branch
	GetActiveBranches(sessionID string) []spec.Branch
	GetBranchByID(branchID string) *spec.Branch
	CreatePR(pr *spec.PR) error
	UpdatePR(pr *spec.PR) error
	SetCIStatus(pr spec.PR, status spec.CIStatus) error
	SetStatus(pr spec.PR, status spec.CIStatus) error
	IncrementRetries(pr spec.PR) error
	MarkPRMerged(pr spec.PR) error
	MarkPRClosed(pr spec.PR) error
	LinkPR(branchID string, prNumber int, repo string, ciStatus spec.CIStatus) error
	GetPRByBranchID(branchID string) *spec.PR
	GetPRsByCIStatus(ciStatus spec.CIStatus) []spec.PR
	GetOpenPRs(sessionID string) []spec.PR
	SaveFix(fix *spec.Fix) error
	GetNextUnplannedIssue(sessionID string) *spec.Issue
	RecordPlanLoop(sessionID, planHash string) error
	GetLoopCount(sessionID, planHash string) int
	UpsertFingerprint(path, hash string, size int64, modTime time.Time) error
	DeleteFingerprint(path string) error
	EnqueueRebase(sessionID, branchID, reason string) error
	MarkCIPending(pr spec.PR) error
	CleanupEstimatedCalls() error
	GetSession(sessionID string) *spec.Session
	SaveLearning(l *spec.Learning) error
	GetUnappliedLearnings(sessionID string) ([]spec.Learning, error)
	BudgetCheck(sessionID string, estimatedCost float64) error
	MarkSessionFailed(sessionID, reason string) error
}

// Agent ties together all subsystems and manages session lifecycle.
type Agent struct {
	DB              AgentDB
	Git             *git.Repo
	Memory          *memory.Memory
	Notifier        *notifier.Notifier
	CIWatcher       *observer.CIWatcher
	PRStatusWatcher *observer.PRStatusWatcher
	Planner         *planner.Planner
	Config          *spec.Config
	Logger          *log.Logger
}

// New creates a new Agent with the given subsystems.
func New(db AgentDB, repo *git.Repo, mem *memory.Memory, notifier *notifier.Notifier,
	ciWatcher *observer.CIWatcher, prWatcher *observer.PRStatusWatcher,
	plannerInst *planner.Planner, cfg *spec.Config) *Agent {

	return &Agent{
		DB:              db,
		Git:             repo,
		Memory:          mem,
		Notifier:        notifier,
		CIWatcher:       ciWatcher,
		PRStatusWatcher: prWatcher,
		Planner:         plannerInst,
		Config:          cfg,
		Logger:          log.Default(),
	}
}

// NewSession creates and persists a new session from the agent configuration.
func (a *Agent) NewSession() *spec.Session {
	id := fmt.Sprintf("ses_%s_%d", a.Config.Goal[:min(len(a.Config.Goal), 8)], time.Now().UnixNano())

	session := &spec.Session{
		ID:        id,
		Goal:      a.Config.Goal,
		Mode:      a.Config.Mode,
		Status:    spec.SessionActive,
		Iteration: 0,
		Autonomy:  a.Config.Autonomy,
		StartedAt: time.Now(),
	}

	if err := a.DB.CreateSession(session); err != nil {
		log.Printf("Failed to create session: %v", err)
		return nil
	}

	log.Printf("Created new session: %s (goal: %s)", id, a.Config.Goal)
	return session
}

// Recover attempts to recover the last active session. If the last action was
// interrupted, it tries to resume from the last persisted state.
func (a *Agent) Recover() *spec.Session {
	session := a.DB.GetLastActiveSession()
	if session == nil {
		return nil
	}

	log.Printf("Recovering session: %s (status: %s, iteration: %d)",
		session.ID, session.Status, session.Iteration)

	lastAction := a.DB.GetLastAction(session.ID)
	if lastAction == nil || lastAction.Status == spec.ActionCompleted || lastAction.Status == spec.ActionFailed {
		return session
	}

	if err := a.recoverAction(session, lastAction); err != nil {
		log.Printf("Recovery failed: %v", err)
		now := time.Now()
		session.CrashedAt = &now
		a.DB.UpdateSession(session)
	}

	return session
}

func (a *Agent) recoverAction(session *spec.Session, action *spec.Action) error {
	switch action.Status {
	case spec.ActionPlanned:
		a.DB.DeleteAction(action.ID)
		return nil

	case spec.ActionEditing:
		if !a.Git.HasUncommittedChanges() && !a.Git.HasUntrackedFiles() {
			a.DB.UpdateAction(&spec.Action{
				ID:     action.ID,
				Status: spec.ActionFailed,
			})
			return fmt.Errorf("recovery: editing state but no changes on disk")
		}
		action.Status = spec.ActionVerified
		return nil

	case spec.ActionVerified:
		a.Git.AddAll()
		if err := a.Git.Commit(fmt.Sprintf("[gooping] recovery %s", session.ID[:8])); err != nil {
			return fmt.Errorf("recovery commit: %w", err)
		}
		action.Status = spec.ActionCommitted
		return nil

	case spec.ActionCommitted:
		if err := a.Git.PushWithUpstream(action.BranchID); err != nil {
			if err2 := a.Git.RebaseAndPush(action.BranchID, session.Goal); err2 != nil {
				return fmt.Errorf("recovery push: %w", err2)
			}
		}
		action.Status = spec.ActionPushed
		return nil

	case spec.ActionPushed, spec.ActionPRCreated:
		return nil
	}

	return nil
}

// Complete marks the session as completed and enters wind-down if there are
// open PRs waiting to be merged.
func (a *Agent) Complete(session *spec.Session, reason string) {
	session.Status = spec.SessionCompleted
	now := time.Now()
	session.CompletedAt = &now
	a.DB.UpdateSession(session)

	if a.hasOpenPRs(session.ID) {
		session.Status = spec.SessionWindDown
		a.DB.UpdateSession(session)
		a.waitForPRsToMerge(session)
	}

	a.Notifier.GoalCompleted(reason, 0, session.BudgetUsed)
	log.Printf("Session %s completed: %s", session.ID, reason)
}

func (a *Agent) hasOpenPRs(sessionID string) bool {
	prs := a.DB.GetOpenPRs(sessionID)
	return len(prs) > 0
}

func (a *Agent) waitForPRsToMerge(session *spec.Session) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	timeoutCh := time.After(72 * time.Hour)

	for {
		select {
		case <-timeoutCh:
			prs := a.DB.GetOpenPRs(session.ID)
			log.Printf("Wind-down timeout. %d PR(s) still open. Forcing shutdown.", len(prs))
			return
		case <-ticker.C:
			prs := a.DB.GetOpenPRs(session.ID)
			if len(prs) == 0 {
				log.Println("All PRs merged. Shutting down.")
				return
			}
			log.Printf("Waiting for %d PR(s) to merge before shutdown.", len(prs))
		}
	}
}

// Pause logs a pause event with a formatted reason.
func (a *Agent) Pause(reason, format string, args ...interface{}) {
	a.Notifier.Notify(fmt.Sprintf("Paused: "+reason+": "+format, args...))
}

// HandleBudgetExceeded logs and notifies when the budget is exceeded.
func (a *Agent) HandleBudgetExceeded(err error) {
	log.Printf("Budget exceeded: %v", err)
	a.Notifier.BudgetExceeded(a.Config.LLM.Budget.DailyUSD)
}

// HandleLoopDetection handles repeated plan detection according to the
// configured loop action (skip, abort, escalate, or reframe).
func (a *Agent) HandleLoopDetection(session *spec.Session, planHash string) {
	action := spec.LoopAction(a.Config.Loop.OnLoopDetection)

	switch action {
	case spec.LoopSkip:
		session.Iteration++
		a.DB.UpdateSession(session)
	case spec.LoopAbort:
		a.DB.MarkSessionFailed(session.ID, "loop_detected")
	case spec.LoopEscalate:
		a.Notifier.Notify(fmt.Sprintf("Loop detected in plan %s. Intervention needed.", planHash))
		a.Pause("loop_detected", "Repeated plan: %s", planHash)
	case spec.LoopReframe:
		session.Mode = nextMode(session.Mode)
		a.Notifier.Notify(fmt.Sprintf("Loop detected. Switching mode to %s.", session.Mode))
	default:
		session.Iteration++
		a.DB.UpdateSession(session)
	}
}

func nextMode(m spec.Mode) spec.Mode {
	switch m {
	case spec.ModeFeature:
		return spec.ModeBug
	case spec.ModeBug:
		return spec.ModeQuality
	default:
		return spec.ModeFeature
	}
}

// HandleBugIssue handles a detected bug issue.
func (a *Agent) HandleBugIssue(session *spec.Session, issue *spec.Issue) {
	log.Printf("Handling bug issue #%d: %s", issue.Number, issue.Title)
}

// HandleFix handles a fix queued from a CI failure.
func (a *Agent) HandleFix(fix *spec.Fix) {
	log.Printf("Handling fix for PR #%d", fix.PRNumber)
}

// HandleRebase handles a rebase queued from external changes or stale branches.
func (a *Agent) HandleRebase(rebase *spec.RebaseQueueItem) {
	log.Printf("Handling rebase for branch %s (reason: %s)", rebase.BranchID, rebase.Reason)
}

// RebaseScheduler creates a new RebaseScheduler for periodic stale-branch checking.
func (a *Agent) RebaseScheduler() *RebaseScheduler {
	return &RebaseScheduler{
		db:     a.DB,
		git:    a.Git,
		config: a.Config.Git,
	}
}

// RebaseSchedulerDB is the subset of database methods needed by RebaseScheduler.
type RebaseSchedulerDB interface {
	GetActiveBranches(sessionID string) []spec.Branch
	EnqueueRebase(sessionID, branchID, reason string) error
}

// RebaseScheduler periodically checks for stale branches and enqueues rebases.
type RebaseScheduler struct {
	db     RebaseSchedulerDB
	git    *git.Repo
	config spec.GitConfig
}

// Run starts the stale-branch check loop.
func (s *RebaseScheduler) Run(ctx context.Context, sessionID string) {
	staleAfter, _ := time.ParseDuration(s.config.RebaseStaleAfter)
	if staleAfter == 0 {
		staleAfter = 4 * time.Hour
	}

	ticker := time.NewTicker(staleAfter / 2)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			branches := s.db.GetActiveBranches(sessionID)
			for _, branch := range branches {
				if branch.IsStale {
					s.db.EnqueueRebase(sessionID, branch.ID, string(spec.RebaseStale))
				}
			}
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
