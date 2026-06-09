// Package engine implements the core orchestration layer for Gooping. It
// initializes all subsystems (DB, agent, sandbox, observers) and runs the
// main SNIFF → THINK → ACT loop with background CI and PR status watchers.
package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/agent"
	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
	"github.com/RchrdHndrcks/falopa/gooping/internal/githubapi"
	"github.com/RchrdHndrcks/falopa/gooping/internal/memory"
	"github.com/RchrdHndrcks/falopa/gooping/internal/notifier"
	"github.com/RchrdHndrcks/falopa/gooping/internal/observer"
	"github.com/RchrdHndrcks/falopa/gooping/internal/planner"
	"github.com/RchrdHndrcks/falopa/gooping/internal/queue"
	"github.com/RchrdHndrcks/falopa/gooping/internal/sandbox"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Engine is the top-level coordinator that wires together all subsystems and
// runs the main agent loop.
type Engine struct {
	DB      *DB
	Agent   *agent.Agent
	Config  *spec.Config
	Sandbox *sandbox.Sandbox
}

// New initializes all engine subsystems (DB, git, GitHub client, notifier,
// memory, planner, observers, sandbox) and returns a ready-to-run Engine.
func New(cfg *spec.Config, dbPath string) (*Engine, error) {
	db, err := NewDB(dbPath)
	if err != nil {
		return nil, fmt.Errorf("init db: %w", err)
	}

	if err := db.RunMigrations(memory.Schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	repo := git.NewRepo(".")
	githubClient := githubapi.NewClient(cfg.GitHub.Token, "", "")
	notif := notifier.New(cfg.Notifications, githubClient)
	mem := memory.New(db.GetDB(), "")
	p := planner.New(cfg.Loop)

	ciWatcher := observer.NewCIWatcher(
		parseDuration(cfg.Loop.CIPollInterval, 30*time.Second),
		githubClient, db, nil, notif,
	)

	prWatcher := observer.NewPRStatusWatcher(
		5*time.Minute, githubClient, db, notif,
		observer.PRWatcherConfig{BaseBranch: cfg.Git.DefaultBranch},
	)

	ag := agent.New(db, repo, mem, notif, ciWatcher, prWatcher, p, cfg)
	sb := sandbox.New(cfg.Sandbox, ".")

	return &Engine{
		DB:      db,
		Agent:   ag,
		Config:  cfg,
		Sandbox: sb,
	}, nil
}

// Run starts the main agent loop: recovery, background watchers, and the
// SNIFF → THINK → ACT cycle with rebase, fix, and evaluation checks.
func (e *Engine) Run(ctx context.Context) error {
	session := e.Agent.Recover()
	if session == nil {
		session = e.Agent.NewSession()
		if session == nil {
			return fmt.Errorf("failed to create session")
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go e.Agent.CIWatcher.Run(ctx, session.ID)
	go e.Agent.PRStatusWatcher.Run(ctx, session.ID)
	go e.Agent.RebaseScheduler().Run(ctx, session.ID)

	q := queue.New(e.DB.GetDB())

	minInterval := parseDuration(e.Config.Loop.MinInterval, 5*time.Minute)
	maxInterval := parseDuration(e.Config.Loop.MaxInterval, 1*time.Hour)

	backoff := minInterval

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if rebase := q.NextRebase(); rebase != nil {
			e.Agent.HandleRebase(rebase)
			backoff = minInterval
			continue
		}

		if fix := q.NextFix(); fix != nil {
			e.Agent.HandleFix(fix)
			backoff = minInterval
			continue
		}

		currentBranch := e.getCurrentBranch(session)
		if currentBranch != nil && currentBranch.DiffLines > e.Config.Git.MaxPRSize {
			e.Agent.Pause("pr_size_limit", "Branch %s exceeded %d lines",
				currentBranch.Name, e.Config.Git.MaxPRSize)
			backoff = minInterval
			continue
		}

		lastAction := e.DB.GetLastAction(session.ID)
		if lastAction != nil {
			e.DB.RecordPlanLoop(session.ID, lastAction.Hash)
			if e.DB.GetLoopCount(session.ID, lastAction.Hash) > e.Config.Loop.MaxLoopRetries {
				e.Agent.HandleLoopDetection(session, lastAction.Hash)
				backoff = minInterval
				continue
			}
		}

		if session.Iteration >= e.Config.Loop.MaxIterationsPerSession {
			e.Agent.Complete(session, "max_iterations_reached")
			return nil
		}

		if session.Iteration > 0 && session.Iteration%e.Config.EvaluateEveryN == 0 {
			evaluator := planner.NewEvaluator(e.Config.Loop)
			done, reason := evaluator.EvaluateGoal(session)
			if done {
				e.Agent.Complete(session, reason)
				return nil
			}
		}

		if err := e.DB.BudgetCheck(session.ID, 0.01); err != nil {
			e.Agent.HandleBudgetExceeded(err)
			return nil
		}

		e.Agent.Memory.ReinjectLearnings(session)

		navMap := e.sniff(session)

		if session.Mode == spec.ModeFeature && e.Config.Feature.GenerateSpecs {
			gen := spec.NewSpecGenerator(e.DB)
			gen.ProcessPending(session.ID)
		}

		if session.Mode == spec.ModeBug {
			if issue := e.DB.GetNextUnplannedIssue(session.ID); issue != nil {
				e.Agent.HandleBugIssue(session, issue)
				continue
			}
		}

		plan := e.Agent.Planner.Think(navMap, session)
		if plan == nil {
			if !sleepWithContext(ctx, backoff) {
				return ctx.Err()
			}
			backoff = time.Duration(float64(backoff) * 1.5)
			if backoff > maxInterval {
				backoff = maxInterval
			}
			continue
		}

		backoff = minInterval
		session.Iteration++
		e.DB.UpdateSession(session)

		if !sleepWithContext(ctx, minInterval) {
			return ctx.Err()
		}
	}
}

func (e *Engine) sniff(session *spec.Session) *spec.NavigationMap {
	navMap := &spec.NavigationMap{
		Dependencies: make(map[string][]string),
	}

	files := e.Agent.Git.LsFiles()
	navMap.Files = files

	return navMap
}

func (e *Engine) getCurrentBranch(session *spec.Session) *spec.Branch {
	branches := e.DB.GetActiveBranches(session.ID)
	if len(branches) == 0 {
		return nil
	}
	return &branches[len(branches)-1]
}

// Status returns the current engine status string.
func (e *Engine) Status() string {
	return "running"
}

// Close shuts down the engine and its database connection.
func (e *Engine) Close() error {
	return e.DB.Close()
}

// sleepWithContext sleeps for the given duration or until the context is
// cancelled, returning false if the context was cancelled.
func sleepWithContext(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func parseDuration(s string, defaultDur time.Duration) time.Duration {
	if s == "" {
		return defaultDur
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return defaultDur
	}
	return d
}
