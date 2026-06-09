package spec

// Mode represents the operational mode of a Gooping session.
type Mode string

const (
	ModeFeature Mode = "feature"
	ModeBug     Mode = "bug"
	ModeQuality Mode = "quality"
)

// Autonomy represents the level of decision-making autonomy for the agent.
type Autonomy string

const (
	AutonomyLow    Autonomy = "low"
	AutonomyMedium Autonomy = "medium"
	AutonomyHigh   Autonomy = "high"
)

// SessionStatus represents the lifecycle state of a session.
type SessionStatus string

const (
	SessionActive          SessionStatus = "active"
	SessionPaused          SessionStatus = "paused"
	SessionPausedForReview SessionStatus = "paused_for_review"
	SessionCompleted       SessionStatus = "completed"
	SessionWindDown        SessionStatus = "wind_down"
	SessionFailed          SessionStatus = "failed"
	SessionBudgetExhausted SessionStatus = "budget_exhausted"
)

// ActionStatus represents the state-machine status of a single action.
type ActionStatus string

const (
	ActionPlanned   ActionStatus = "planned"
	ActionEditing   ActionStatus = "editing"
	ActionVerified  ActionStatus = "verified"
	ActionCommitted ActionStatus = "committed"
	ActionPushed    ActionStatus = "pushed"
	ActionPRCreated ActionStatus = "pr_created"
	ActionCompleted ActionStatus = "completed"
	ActionFailed    ActionStatus = "failed"
)

// CIStatus represents the CI pipeline state for a PR.
type CIStatus string

const (
	CIPending CIStatus = "pending"
	CIPassing CIStatus = "passing"
	CIFailing CIStatus = "failing"
	CIFixing  CIStatus = "fixing"
	CIUnknown CIStatus = "unknown"
)

// PRStatus represents the GitHub-level state of a pull request.
type PRStatus string

const (
	PROpen   PRStatus = "open"
	PRClosed PRStatus = "closed"
)

// FixStatus represents the lifecycle state of a CI fix.
type FixStatus string

const (
	FixPending FixStatus = "pending"
	FixApplied FixStatus = "applied"
	FixFailed  FixStatus = "failed"
)

// RebaseReason represents why a rebase was triggered.
type RebaseReason string

const (
	RebaseExternalChange RebaseReason = "external_change"
	RebaseStale          RebaseReason = "stale"
	RebaseReTarget       RebaseReason = "re_target"
)

// LoopAction represents the configured response when a plan loop is detected.
type LoopAction string

const (
	LoopSkip     LoopAction = "skip"
	LoopAbort    LoopAction = "abort"
	LoopEscalate LoopAction = "escalate"
	LoopReframe  LoopAction = "reframe"
)
