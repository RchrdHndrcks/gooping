package spec

// Config is the top-level configuration structure loaded from gooping.yaml.
type Config struct {
	Version         string            `yaml:"version"`
	Goal            string            `yaml:"goal"`
	Mode            Mode              `yaml:"mode"`
	SuccessCriteria []string          `yaml:"success_criteria"`
	Autonomy        Autonomy          `yaml:"autonomy"`
	EvaluateEveryN  int               `yaml:"evaluate_every_n"`
	LLM             LLMConfig         `yaml:"llm"`
	Memory          MemoryConfig      `yaml:"memory"`
	Git             GitConfig         `yaml:"git"`
	GitHub          GitHubConfig      `yaml:"github"`
	Loop            LoopConfig        `yaml:"loop"`
	Sandbox         SandboxConfig     `yaml:"sandbox"`
	AutoVerify      AutoVerifyConfig  `yaml:"autoverify"`
	Scope           ScopeConfig       `yaml:"scope"`
	Feature         FeatureConfig     `yaml:"feature"`
	Bug             BugConfig         `yaml:"bug"`
	Quality         QualityConfig     `yaml:"quality"`
	Notifications   NotificationsConfig `yaml:"notifications"`
}

// LLMConfig configures the LLM provider, model selection, and budget limits.
type LLMConfig struct {
	Provider    string       `yaml:"provider"`
	Model       string       `yaml:"model"`
	CheapModel  string       `yaml:"cheap_model"`
	Temperature float64      `yaml:"temperature"`
	MaxTokens   int          `yaml:"max_tokens"`
	Budget      BudgetConfig `yaml:"budget"`
}

// BudgetConfig defines daily and per-run budget limits in USD.
type BudgetConfig struct {
	DailyUSD  float64 `yaml:"daily_usd"`
	MaxPerRun float64 `yaml:"max_per_run"`
}

// MemoryConfig configures the persistent memory backend.
type MemoryConfig struct {
	Backend                 string `yaml:"backend"`
	Path                    string `yaml:"path"`
	MaxActions              int    `yaml:"max_actions"`
	MaxLearnings            int    `yaml:"max_learnings"`
	MaxIterationsPerSession int    `yaml:"max_iterations_per_session"`
	PruneInterval           string `yaml:"prune_interval"`
}

// GitConfig configures git branch naming, rebase, and PR size limits.
type GitConfig struct {
	BranchPrefix     string `yaml:"branch_prefix"`
	DefaultBranch    string `yaml:"default_branch"`
	RebaseStaleAfter string `yaml:"rebase_stale_after"`
	MaxPRSize        int    `yaml:"max_pr_size"`
}

// GitHubConfig configures GitHub API access and issue management.
type GitHubConfig struct {
	Token            string   `yaml:"token"`
	AutoCreateIssues bool     `yaml:"auto_create_issues"`
	IssueLabels      []string `yaml:"issue_labels"`
}

// LoopConfig configures the main agent loop timing, retries, and limits.
type LoopConfig struct {
	MinInterval             string             `yaml:"min_interval"`
	MaxInterval             string             `yaml:"max_interval"`
	CIPollInterval          string             `yaml:"ci_poll_interval"`
	MaxRetries              int                `yaml:"max_retries"`
	MaxIterationsPerSession int                `yaml:"max_iterations_per_session"`
	MaxLoopRetries          int                `yaml:"max_loop_retries"`
	MaxConflictRetries      int                `yaml:"max_conflict_retries"`
	OnLoopDetection         string             `yaml:"on_loop_detection"`
	WindDownTimeout         string             `yaml:"wind_down_timeout"`
	Exploration             ExplorationConfig  `yaml:"exploration"`
}

// ExplorationConfig limits the exploration phase scope.
type ExplorationConfig struct {
	MaxFilesPerRound int `yaml:"max_files_per_round"`
	MaxRounds        int `yaml:"max_rounds"`
}

// SandboxConfig configures the Docker sandbox for code verification.
type SandboxConfig struct {
	Enabled         bool             `yaml:"enabled"`
	Image           string           `yaml:"image"`
	Network         bool             `yaml:"network"`
	NetworkRestrict bool             `yaml:"network_restrict"`
	MountReadonly   bool             `yaml:"mount_readonly"`
	VendorRequired  bool             `yaml:"vendor_required"`
	MemoryLimit     string           `yaml:"memory_limit"`
	CPULimit        string           `yaml:"cpu_limit"`
	Timeout         string           `yaml:"timeout"`
	CacheDirs       CacheDirsConfig  `yaml:"cache_dirs"`
}

// CacheDirsConfig configures Go build cache directories inside the sandbox.
type CacheDirsConfig struct {
	GoCache    string `yaml:"gocache"`
	GoModCache string `yaml:"gomodcache"`
}

// AutoVerifyConfig specifies the commands used for automatic verification.
type AutoVerifyConfig struct {
	Build string `yaml:"build"`
	Test  string `yaml:"test"`
	Lint  string `yaml:"lint"`
}

// ScopeConfig defines file inclusion, exclusion, and protection patterns.
type ScopeConfig struct {
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
	Protect []string `yaml:"protect"`
}

// FeatureConfig configures feature-mode behavior.
type FeatureConfig struct {
	GenerateSpecs bool `yaml:"generate_specs"`
}

// BugConfig configures bug-mode behavior.
type BugConfig struct {
	Fuzzing      bool `yaml:"fuzzing"`
	RaceDetector bool `yaml:"race_detector"`
}

// QualityConfig configures quality-mode behavior.
type QualityConfig struct {
	CoverageThreshold int `yaml:"coverage_threshold"`
}

// NotificationsConfig configures notification channels and events.
type NotificationsConfig struct {
	Channel   string `yaml:"channel"`
	OnFailure bool   `yaml:"on_failure"`
	OnPRReady bool   `yaml:"on_pr_ready"`
	OnPause   bool   `yaml:"on_pause"`
}
