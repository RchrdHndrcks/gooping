package spec

import "time"

type Mode string

const (
	ModeFeature Mode = "feature"
	ModeBug     Mode = "bug"
	ModeQuality Mode = "quality"
)

type Autonomy string

const (
	AutonomyLow    Autonomy = "low"
	AutonomyMedium Autonomy = "medium"
	AutonomyHigh   Autonomy = "high"
)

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

type ActionStatus string

const (
	ActionPlanned    ActionStatus = "planned"
	ActionEditing    ActionStatus = "editing"
	ActionVerified   ActionStatus = "verified"
	ActionCommitted  ActionStatus = "committed"
	ActionPushed     ActionStatus = "pushed"
	ActionPRCreated  ActionStatus = "pr_created"
	ActionCompleted  ActionStatus = "completed"
	ActionFailed     ActionStatus = "failed"
)

type CIStatus string

const (
	CIPending  CIStatus = "pending"
	CIPassing  CIStatus = "passing"
	CIFailing  CIStatus = "failing"
	CIFixing   CIStatus = "fixing"
	CIUnknown  CIStatus = "unknown"
)

type PRStatus string

const (
	PROpen   PRStatus = "open"
	PRClosed PRStatus = "closed"
)

type FixStatus string

const (
	FixPending FixStatus = "pending"
	FixApplied FixStatus = "applied"
	FixFailed  FixStatus = "failed"
)

type RebaseReason string

const (
	RebaseExternalChange RebaseReason = "external_change"
	RebaseStale          RebaseReason = "stale"
	RebaseReTarget       RebaseReason = "re_target"
)

type LoopAction string

const (
	LoopSkip     LoopAction = "skip"
	LoopAbort    LoopAction = "abort"
	LoopEscalate LoopAction = "escalate"
	LoopReframe  LoopAction = "reframe"
)

type Session struct {
	ID           string        `json:"id"`
	Goal         string        `json:"goal"`
	Mode         Mode          `json:"mode"`
	Status       SessionStatus `json:"status"`
	Iteration    int           `json:"iteration"`
	Autonomy     Autonomy      `json:"autonomy"`
	BudgetUsed   float64       `json:"budget_used"`
	ErrorState   string        `json:"error_state,omitempty"`
	EvalYesCount int           `json:"eval_yes_count"`
	StartedAt    time.Time     `json:"started_at"`
	CrashedAt    *time.Time    `json:"crashed_at,omitempty"`
	CompletedAt  *time.Time    `json:"completed_at,omitempty"`
}

type Branch struct {
	ID            string     `json:"id"`
	SessionID     string     `json:"session_id"`
	Name          string     `json:"name"`
	BaseBranch    string     `json:"base_branch"`
	BaseIsGooping bool       `json:"base_is_gooping"`
	LastRebase    *time.Time `json:"last_rebase,omitempty"`
	IsStale       bool       `json:"is_stale"`
	IsActive      bool       `json:"is_active"`
	DiffLines     int        `json:"diff_lines"`
	CreatedAt     time.Time  `json:"created_at"`
}

type PR struct {
	Number      int       `json:"number"`
	Repo        string    `json:"repo"`
	SessionID   string    `json:"session_id"`
	BranchID    string    `json:"branch_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      PRStatus  `json:"status"`
	CIStatus    CIStatus  `json:"ci_status,omitempty"`
	Draft       bool      `json:"draft"`
	Retries     int       `json:"retries"`
	MaxRetries  int       `json:"max_retries"`
	MergedAt    *time.Time `json:"merged_at,omitempty"`
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type Action struct {
	ID          string       `json:"id"`
	SessionID   string       `json:"session_id"`
	Iteration   int          `json:"iteration"`
	Hash        string       `json:"hash"`
	Attempt     int          `json:"attempt"`
	ActionType  string       `json:"action_type"`
	Description string       `json:"description"`
	Files       string       `json:"files"`
	BranchID    string       `json:"branch_id,omitempty"`
	Status      ActionStatus `json:"status"`
	LLMCost     float64      `json:"llm_cost,omitempty"`
	Outcome     string       `json:"outcome,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
}

type Fix struct {
	ID        string     `json:"id"`
	SessionID string     `json:"session_id"`
	PRNumber  int        `json:"pr_number"`
	PRRepo    string     `json:"pr_repo"`
	Logs      string     `json:"logs"`
	Diagnosis string     `json:"diagnosis"`
	Summary   string     `json:"summary"`
	Status    FixStatus  `json:"status"`
	AppliedAt *time.Time `json:"applied_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type Issue struct {
	Number    int       `json:"number"`
	Repo      string    `json:"repo"`
	SessionID string    `json:"session_id"`
	Title     string    `json:"title"`
	BodyHash  string    `json:"body_hash"`
	Severity  string    `json:"severity,omitempty"`
	Status    string    `json:"status"`
	FixPR     int       `json:"fix_pr,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type LLMCall struct {
	ID               string    `json:"id"`
	SessionID        string    `json:"session_id"`
	Model            string    `json:"model"`
	Phase            string    `json:"phase"`
	Goroutine        string    `json:"goroutine"`
	PromptTokens     int       `json:"prompt_tokens"`
	CompletionTokens int       `json:"completion_tokens"`
	Cost             float64   `json:"cost"`
	Estimated        bool      `json:"estimated"`
	DurationMs       int       `json:"duration_ms,omitempty"`
	Success          bool      `json:"success"`
	CreatedAt        time.Time `json:"created_at"`
}

type Learning struct {
	ID          string     `json:"id"`
	SessionID   string     `json:"session_id"`
	Category    string     `json:"category"`
	Description string     `json:"description"`
	BodyHash    string     `json:"body_hash"`
	Keywords    string     `json:"keywords,omitempty"`
	Context     string     `json:"context,omitempty"`
	Applied     bool       `json:"applied"`
	SourcePR    int        `json:"source_pr,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	AppliedAt   *time.Time `json:"applied_at,omitempty"`
}

type SpecDoc struct {
	ID            string    `json:"id"`
	SessionID     string    `json:"session_id"`
	Name          string    `json:"name"`
	Goal          string    `json:"goal"`
	Context       string    `json:"context,omitempty"`
	Design        string    `json:"design,omitempty"`
	APIInterface  string    `json:"api_interface,omitempty"`
	Implementation string   `json:"implementation,omitempty"`
	Acceptance    string    `json:"acceptance,omitempty"`
	Status        string    `json:"status"`
	AutoApproved  bool      `json:"auto_approved"`
	PRNumber      int       `json:"pr_number,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type RebaseQueueItem struct {
	ID        string        `json:"id"`
	SessionID string        `json:"session_id"`
	BranchID  string        `json:"branch_id"`
	Reason    RebaseReason  `json:"reason"`
	Status    string        `json:"status"`
	CreatedAt time.Time     `json:"created_at"`
}

type LoopDetection struct {
	ID          string    `json:"id"`
	SessionID   string    `json:"session_id"`
	PlanHash    string    `json:"plan_hash"`
	PlanType    string    `json:"plan_type"`
	Description string    `json:"description"`
	Count       int       `json:"count"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
}

type Fingerprint struct {
	Path      string    `json:"path"`
	Hash      string    `json:"hash"`
	Size      int64     `json:"size"`
	ModTime   time.Time `json:"mod_time"`
	UpdatedAt time.Time `json:"updated_at"`
}

type NavigationMap struct {
	ExternalChanges      bool
	Packages             []string
	Files                []string
	Dependencies         map[string][]string
	Opportunities        []Opportunity
	Branches             []Branch
	OpenPRs              []PR
}

type Opportunity struct {
	Type        string
	Description string
	Files       []string
	Priority    int
}

type ActionPlan struct {
	Action      *Action
	Description string
	Files       []string
	Strategy    string
}

type EditOperation struct {
	Path    string
	Search  string
	Replace string
	Mode    string
}

type Config struct {
	Version         string          `yaml:"version"`
	Goal            string          `yaml:"goal"`
	Mode            Mode            `yaml:"mode"`
	SuccessCriteria []string        `yaml:"success_criteria"`
	Autonomy        Autonomy        `yaml:"autonomy"`
	EvaluateEveryN  int             `yaml:"evaluate_every_n"`
	LLM             LLMConfig       `yaml:"llm"`
	Memory          MemoryConfig    `yaml:"memory"`
	Git             GitConfig       `yaml:"git"`
	GitHub          GitHubConfig    `yaml:"github"`
	Loop            LoopConfig      `yaml:"loop"`
	Sandbox         SandboxConfig   `yaml:"sandbox"`
	AutoVerify      AutoVerifyConfig `yaml:"autoverify"`
	Scope           ScopeConfig     `yaml:"scope"`
	Feature         FeatureConfig   `yaml:"feature"`
	Bug             BugConfig       `yaml:"bug"`
	Quality         QualityConfig   `yaml:"quality"`
	Notifications   NotificationsConfig `yaml:"notifications"`
}

type LLMConfig struct {
	Provider    string       `yaml:"provider"`
	Model       string       `yaml:"model"`
	CheapModel  string       `yaml:"cheap_model"`
	Temperature float64      `yaml:"temperature"`
	MaxTokens   int          `yaml:"max_tokens"`
	Budget      BudgetConfig `yaml:"budget"`
}

type BudgetConfig struct {
	DailyUSD   float64 `yaml:"daily_usd"`
	MaxPerRun  float64 `yaml:"max_per_run"`
}

type MemoryConfig struct {
	Backend                   string `yaml:"backend"`
	Path                      string `yaml:"path"`
	MaxActions                int    `yaml:"max_actions"`
	MaxLearnings              int    `yaml:"max_learnings"`
	MaxIterationsPerSession   int    `yaml:"max_iterations_per_session"`
	PruneInterval             string `yaml:"prune_interval"`
}

type GitConfig struct {
	BranchPrefix     string `yaml:"branch_prefix"`
	DefaultBranch    string `yaml:"default_branch"`
	RebaseStaleAfter string `yaml:"rebase_stale_after"`
	MaxPRSize        int    `yaml:"max_pr_size"`
}

type GitHubConfig struct {
	Token           string   `yaml:"token"`
	AutoCreateIssues bool    `yaml:"auto_create_issues"`
	IssueLabels     []string `yaml:"issue_labels"`
}

type LoopConfig struct {
	MinInterval          string            `yaml:"min_interval"`
	MaxInterval          string            `yaml:"max_interval"`
	CIPollInterval       string            `yaml:"ci_poll_interval"`
	MaxRetries           int               `yaml:"max_retries"`
	MaxIterationsPerSession int            `yaml:"max_iterations_per_session"`
	MaxLoopRetries       int               `yaml:"max_loop_retries"`
	MaxConflictRetries   int               `yaml:"max_conflict_retries"`
	OnLoopDetection      string            `yaml:"on_loop_detection"`
	WindDownTimeout      string            `yaml:"wind_down_timeout"`
	Exploration          ExplorationConfig `yaml:"exploration"`
}

type ExplorationConfig struct {
	MaxFilesPerRound int `yaml:"max_files_per_round"`
	MaxRounds        int `yaml:"max_rounds"`
}

type SandboxConfig struct {
	Enabled         bool     `yaml:"enabled"`
	Image           string   `yaml:"image"`
	Network         bool     `yaml:"network"`
	NetworkRestrict bool     `yaml:"network_restrict"`
	MountReadonly   bool     `yaml:"mount_readonly"`
	VendorRequired  bool     `yaml:"vendor_required"`
	MemoryLimit     string   `yaml:"memory_limit"`
	CPULimit        string   `yaml:"cpu_limit"`
	Timeout         string   `yaml:"timeout"`
	CacheDirs       CacheDirsConfig `yaml:"cache_dirs"`
}

type CacheDirsConfig struct {
	GoCache     string `yaml:"gocache"`
	GoModCache  string `yaml:"gomodcache"`
}

type AutoVerifyConfig struct {
	Build string `yaml:"build"`
	Test  string `yaml:"test"`
	Lint  string `yaml:"lint"`
}

type ScopeConfig struct {
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
	Protect []string `yaml:"protect"`
}

type FeatureConfig struct {
	GenerateSpecs bool `yaml:"generate_specs"`
}

type BugConfig struct {
	Fuzzing      bool `yaml:"fuzzing"`
	RaceDetector bool `yaml:"race_detector"`
}

type QualityConfig struct {
	CoverageThreshold int `yaml:"coverage_threshold"`
}

type NotificationsConfig struct {
	Channel    string `yaml:"channel"`
	OnFailure  bool   `yaml:"on_failure"`
	OnPRReady  bool   `yaml:"on_pr_ready"`
	OnPause    bool   `yaml:"on_pause"`
}
