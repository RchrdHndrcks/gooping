// Package sandbox provides Docker-based and local verification of code changes
// through build, test, and lint commands in an isolated environment.
package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Sandbox runs verification commands in an isolated Docker container or
// directly on the host.
type Sandbox struct {
	cfg     spec.SandboxConfig
	workDir string
}

// New creates a Sandbox for the given configuration and working directory.
func New(cfg spec.SandboxConfig, workDir string) *Sandbox {
	return &Sandbox{cfg: cfg, workDir: workDir}
}

// Verify runs the verification pipeline (build, test, lint) either in Docker
// or locally depending on configuration.
func (s *Sandbox) Verify(verifyCfg spec.AutoVerifyConfig) error {
	if !s.cfg.Enabled {
		fmt.Println("WARNING: Sandbox disabled. Skipping verification.")
		return nil
	}

	return s.runDocker(verifyCfg)
}

func (s *Sandbox) runDocker(verifyCfg spec.AutoVerifyConfig) error {
	timeout, _ := time.ParseDuration(s.cfg.Timeout)

	args := []string{
		"run", "--rm",
	}

	if s.cfg.MountReadonly {
		args = append(args, "-v", fmt.Sprintf("%s:/workspace:ro", s.workDir))
	} else {
		args = append(args, "-v", fmt.Sprintf("%s:/workspace", s.workDir))
	}

	if s.cfg.NetworkRestrict {
		args = append(args, "--network", "none")
	} else if s.cfg.Network {
		args = append(args, "--network", "bridge")
	}

	if s.cfg.CacheDirs.GoCache != "" {
		args = append(args, "-e", fmt.Sprintf("GOCACHE=%s", s.cfg.CacheDirs.GoCache))
		args = append(args, "--tmpfs", fmt.Sprintf("%s:size=1G", s.cfg.CacheDirs.GoCache))
	}
	if s.cfg.CacheDirs.GoModCache != "" {
		args = append(args, "-e", fmt.Sprintf("GOMODCACHE=%s", s.cfg.CacheDirs.GoModCache))
		args = append(args, "--tmpfs", fmt.Sprintf("%s:size=1G", s.cfg.CacheDirs.GoModCache))
	}

	if s.cfg.MemoryLimit != "" {
		args = append(args, "--memory", s.cfg.MemoryLimit)
	}
	if s.cfg.CPULimit != "" {
		args = append(args, "--cpus", s.cfg.CPULimit)
	}

	args = append(args, "-w", "/workspace")
	args = append(args, s.cfg.Image)

	hasVendor := false
	if info, err := os.Stat(filepath.Join(s.workDir, "vendor")); err == nil && info.IsDir() {
		hasVendor = true
	}
	if hasVendor {
		args = append(args, "sh", "-c",
			fmt.Sprintf("go mod vendor 2>/dev/null; %s && %s && %s",
				verifyCfg.Build, verifyCfg.Test, verifyCfg.Lint))
	} else {
		args = append(args, "sh", "-c",
			fmt.Sprintf("%s && %s && %s",
				verifyCfg.Build, verifyCfg.Test, verifyCfg.Lint))
	}

	done := make(chan error, 1)
	go func() {
		cmd := exec.Command("docker", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			done <- fmt.Errorf("sandbox verify failed: %w\n%s", err, string(out))
			return
		}
		done <- nil
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return fmt.Errorf("sandbox verify timed out after %s", s.cfg.Timeout)
	}
}

// VerifyLocal runs the build, test, and lint commands directly on the host.
func (s *Sandbox) VerifyLocal(verifyCfg spec.AutoVerifyConfig) error {
	cmds := []struct {
		name string
		cmd  string
	}{
		{"build", verifyCfg.Build},
		{"test", verifyCfg.Test},
		{"lint", verifyCfg.Lint},
	}

	for _, c := range cmds {
		parts := splitCommand(c.cmd)
		cmd := exec.Command(parts[0], parts[1:]...)
		cmd.Dir = s.workDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s failed: %w\n%s", c.name, err, string(out))
		}
	}

	return nil
}

func splitCommand(cmd string) []string {
	var parts []string
	current := ""
	inQuote := false
	for _, c := range cmd {
		if c == '"' || c == '\'' {
			inQuote = !inQuote
			continue
		}
		if c == ' ' && !inQuote {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
			continue
		}
		current += string(c)
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}
