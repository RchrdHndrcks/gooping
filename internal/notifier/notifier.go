// Package notifier provides structured event notification for the Gooping
// agent, supporting both stdout and GitHub PR comment channels.
package notifier

import (
	"fmt"
	"log"

	"github.com/RchrdHndrcks/falopa/gooping/internal/githubapi"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Event represents a notification event with a type, message, and optional
// PR number.
type Event struct {
	Type    string
	Message string
	PR      *int
}

// Notifier dispatches events to the configured channel (stdout or
// github_comment).
type Notifier struct {
	cfg    spec.NotificationsConfig
	github *githubapi.Client
}

// New creates a Notifier with the given config and GitHub client.
func New(cfg spec.NotificationsConfig, github *githubapi.Client) *Notifier {
	return &Notifier{cfg: cfg, github: github}
}

// Send dispatches an event through the configured channel. Falls back to
// stdout if github_comment is configured but no PR is associated.
func (n *Notifier) Send(event Event) {
	channel := n.cfg.Channel

	if event.PR == nil && channel == "github_comment" {
		channel = "stdout"
	}

	switch channel {
	case "stdout":
		n.stdout(event)
	case "github_comment":
		n.githubComment(event)
	default:
		n.stdout(event)
	}
}

func (n *Notifier) stdout(event Event) {
	msg := fmt.Sprintf("[gooping] %s", event.Message)
	log.Println(msg)
}

func (n *Notifier) githubComment(event Event) {
	if event.PR == nil {
		n.stdout(event)
		return
	}

	msg := fmt.Sprintf("<!-- gooping -->\n**Gooping** %s", event.Message)
	if err := n.github.CreateComment(*event.PR, msg); err != nil {
		log.Printf("Failed to comment on PR #%d: %v", *event.PR, err)
		n.stdout(event)
	}
}

// PRCreated notifies that a PR was created.
func (n *Notifier) PRCreated(prNumber int) {
	n.Send(Event{
		Type:    "pr_created",
		Message: fmt.Sprintf("PR #%d created.", prNumber),
		PR:      &prNumber,
	})
}

// CIFailed notifies that a CI run failed on a PR.
func (n *Notifier) CIFailed(prNumber int) {
	if !n.cfg.OnFailure {
		return
	}
	n.Send(Event{
		Type:    "ci_failed",
		Message: fmt.Sprintf("CI failed on #%d. Diagnosing...", prNumber),
		PR:      &prNumber,
	})
}

// CIPassed notifies that a CI run passed on a PR.
func (n *Notifier) CIPassed(prNumber int) {
	if !n.cfg.OnPRReady {
		return
	}
	n.Send(Event{
		Type:    "ci_passed",
		Message: fmt.Sprintf("CI passed on #%d.", prNumber),
		PR:      &prNumber,
	})
}

// PRMerged notifies that a PR was merged and stacked branches were re-targeted.
func (n *Notifier) PRMerged(prNumber int, stackedCount int) {
	n.Send(Event{
		Type:    "pr_merged",
		Message: fmt.Sprintf("PR #%d merged. Re-targeted %d stacked branch(es).", prNumber, stackedCount),
	})
}

// PRClosed notifies that a PR was closed without merging.
func (n *Notifier) PRClosed(prNumber int) {
	n.Send(Event{
		Type:    "pr_closed",
		Message: fmt.Sprintf("PR #%d closed without merge.", prNumber),
	})
}

// GoalCompleted notifies that the session goal was reached.
func (n *Notifier) GoalCompleted(reason string, prCount int, budgetUsed float64) {
	n.Send(Event{
		Type:    "goal_completed",
		Message: fmt.Sprintf("Goal complete: %s. %d PRs, $%.2f spent.", reason, prCount, budgetUsed),
	})
}

// Paused notifies that the agent paused (e.g. for PR size limit).
func (n *Notifier) Paused(reason string, prNumber int) {
	if !n.cfg.OnPause {
		return
	}
	n.Send(Event{
		Type:    "paused",
		Message: fmt.Sprintf("PR #%d exceeded limit. Review and merge.", prNumber),
		PR:      &prNumber,
	})
}

// BudgetExceeded notifies that the daily budget was exceeded.
func (n *Notifier) BudgetExceeded(dailyUSD float64) {
	n.Send(Event{
		Type:    "budget_exceeded",
		Message: fmt.Sprintf("Daily budget exceeded ($%.2f). Resume tomorrow.", dailyUSD),
	})
}

// SpecReady notifies that a spec document has been generated.
func (n *Notifier) SpecReady(name string) {
	n.Send(Event{
		Type:    "spec_ready",
		Message: fmt.Sprintf("Spec generated: %s.", name),
	})
}

// Notify sends a generic informational message.
func (n *Notifier) Notify(msg string) {
	n.Send(Event{
		Type:    "info",
		Message: msg,
	})
}
