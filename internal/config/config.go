// Package config handles loading, validating, and producing default
// configuration for the Gooping agent from YAML files.
package config

import (
	"fmt"
	"os"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
	"gopkg.in/yaml.v3"
)

// Load reads a YAML config file, parses it, and validates the result.
func Load(path string) (*spec.Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg := &spec.Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if errs := Validate(cfg); len(errs) > 0 {
		return nil, fmt.Errorf("config validation failed: %v", errs)
	}

	return cfg, nil
}

// Validate checks config invariants and returns a list of validation errors.
func Validate(cfg *spec.Config) []error {
	var errs []error

	if cfg.EvaluateEveryN <= 0 {
		errs = append(errs, fmt.Errorf("evaluate_every_n > 0"))
	}

	minInterval, _ := time.ParseDuration(cfg.Loop.MinInterval)
	maxInterval, _ := time.ParseDuration(cfg.Loop.MaxInterval)
	if minInterval <= 0 || minInterval > maxInterval {
		errs = append(errs, fmt.Errorf("invalid loop intervals"))
	}

	if cfg.Git.MaxPRSize <= 0 {
		errs = append(errs, fmt.Errorf("max_pr_size > 0"))
	}

	if cfg.LLM.Budget.DailyUSD <= 0 || cfg.LLM.Budget.MaxPerRun <= 0 {
		errs = append(errs, fmt.Errorf("budget limits must be > 0"))
	}

	if cfg.Loop.Exploration.MaxFilesPerRound < 1 || cfg.Loop.Exploration.MaxRounds < 1 {
		errs = append(errs, fmt.Errorf("exploration limits must be >= 1"))
	}

	ciPollInterval, _ := time.ParseDuration(cfg.Loop.CIPollInterval)
	if ciPollInterval < 30*time.Second {
		errs = append(errs, fmt.Errorf("ci_poll_interval minimum: 30s"))
	}

	if cfg.Sandbox.Enabled && cfg.Sandbox.VendorRequired {
		if _, err := os.Stat("vendor"); os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("sandbox requires vendor/"))
		}
	}

	return errs
}

// DefaultConfig returns a configuration with sensible defaults for all fields.
func DefaultConfig() *spec.Config {
	return &spec.Config{
		Version:        "1",
		Mode:           spec.ModeFeature,
		Autonomy:       spec.AutonomyMedium,
		EvaluateEveryN: 5,
		LLM: spec.LLMConfig{
			Provider:    "openai",
			Model:       "gpt-4o",
			CheapModel:  "gpt-4o-mini",
			Temperature: 0.3,
			MaxTokens:   16384,
			Budget: spec.BudgetConfig{
				DailyUSD:  5.00,
				MaxPerRun: 50.00,
			},
		},
		Memory: spec.MemoryConfig{
			Backend:                 "sqlite",
			Path:                    ".gooping/memory.db",
			MaxActions:              1000,
			MaxLearnings:            200,
			MaxIterationsPerSession: 100,
			PruneInterval:           "24h",
		},
		Git: spec.GitConfig{
			BranchPrefix:     "gooping",
			DefaultBranch:    "auto",
			RebaseStaleAfter: "4h",
			MaxPRSize:        500,
		},
		GitHub: spec.GitHubConfig{
			AutoCreateIssues: true,
			IssueLabels:      []string{"gooping", "automated"},
		},
		Loop: spec.LoopConfig{
			MinInterval:             "5m",
			MaxInterval:             "1h",
			CIPollInterval:          "30s",
			MaxRetries:              3,
			MaxIterationsPerSession: 100,
			MaxLoopRetries:          3,
			MaxConflictRetries:      3,
			OnLoopDetection:         string(spec.LoopSkip),
			WindDownTimeout:         "72h",
			Exploration: spec.ExplorationConfig{
				MaxFilesPerRound: 5,
				MaxRounds:        1,
			},
		},
		Sandbox: spec.SandboxConfig{
			Enabled:         true,
			Image:           "golang:1.26-alpine",
			Network:         true,
			NetworkRestrict: true,
			MountReadonly:   true,
			VendorRequired:  true,
			MemoryLimit:     "2g",
			CPULimit:        "0.5",
			Timeout:         "5m",
			CacheDirs: spec.CacheDirsConfig{
				GoCache:    "/tmp/gocache",
				GoModCache: "/tmp/gomodcache",
			},
		},
		AutoVerify: spec.AutoVerifyConfig{
			Build: "go build ./...",
			Test:  "go test -race -count=1 ./...",
			Lint:  "go vet ./...",
		},
		Scope: spec.ScopeConfig{
			Include: []string{"**/*.go", "**/*.md"},
			Exclude: []string{"vendor/**", "*.pb.go", "node_modules/**"},
			Protect: []string{"docker-compose.yml", "Dockerfile", ".github/workflows/**", "gooping.yaml"},
		},
		Feature: spec.FeatureConfig{
			GenerateSpecs: true,
		},
		Bug: spec.BugConfig{
			Fuzzing:      true,
			RaceDetector: true,
		},
		Quality: spec.QualityConfig{
			CoverageThreshold: 80,
		},
		Notifications: spec.NotificationsConfig{
			Channel:   "stdout",
			OnFailure: true,
			OnPRReady: true,
			OnPause:   true,
		},
	}
}
