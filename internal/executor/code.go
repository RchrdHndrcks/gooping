// Package executor implements the ACT phase: code generation from LLM prompts,
// safety checking, edit application, sandbox verification, git commit/push, and
// branch/PR management.
package executor

import (
	"crypto/sha256"
	"fmt"

	"github.com/RchrdHndrcks/falopa/gooping/internal/edit"
	"github.com/RchrdHndrcks/falopa/gooping/internal/git"
	"github.com/RchrdHndrcks/falopa/gooping/internal/llm"
	"github.com/RchrdHndrcks/falopa/gooping/internal/sandbox"
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// CodeGenerator produces code edits from LLM-generated plans, with
// truncation-aware retries and safety checks.
type CodeGenerator struct {
	llm        *llm.Client
	editParser *edit.Parser
	safety     *edit.Safety
}

// NewCodeGenerator creates a CodeGenerator with the given LLM client, safety
// checker, and edit parser.
func NewCodeGenerator(llmClient *llm.Client, safety *edit.Safety) *CodeGenerator {
	return &CodeGenerator{
		llm:        llmClient,
		editParser: edit.NewParser(),
		safety:     safety,
	}
}

// Generate sends the plan to the LLM, parses the response into EditOperations,
// and runs safety checks. Retries up to 3 times on truncation.
func (g *CodeGenerator) Generate(plan *spec.ActionPlan, session *spec.Session) ([]spec.EditOperation, error) {
	filesList := ""
	for _, f := range plan.Files {
		filesList += fmt.Sprintf("- %s\n", f)
	}

	prompt := fmt.Sprintf(`Implement the following plan:

%s

Files to modify:
%s

Output your changes using <gooping:edit> tags with the format:
<gooping:edit path="file.go" mode="search_replace">
---SEARCH---
<existing code>
---REPLACE---
<new code>
</gooping:edit>

For new files:
<gooping:edit path="newfile.go" mode="create">
---REPLACE---
<full file content>
</gooping:edit>`, plan.Description, filesList)

	for attempt := 0; attempt < 3; attempt++ {
		system := `You are an expert software engineer. Generate precise code changes.
Use <gooping:edit> tags for all modifications.
NEVER include explanations outside the edit tags.`

		cfg := llm.CallConfig{
			Model:       g.llm.Model,
			MaxTokens:   4096,
			Temperature: 0.3,
			System:      system,
			Messages: []llm.Message{
				{Role: llm.RoleUser, Content: prompt},
			},
		}

		if attempt > 0 {
			cfg.MaxTokens = 8192
		}

		resp, err := g.llm.Ask(prompt, cfg)
		if err != nil {
			if llm.IsTruncation(err) {
				continue
			}
			return nil, fmt.Errorf("code generation: %w", err)
		}

		edits, err := g.editParser.Parse(resp.Text)
		if err != nil {
			return nil, fmt.Errorf("parse edits: %w", err)
		}

		if len(edits) == 0 {
			return nil, fmt.Errorf("no edits generated")
		}

		if err := g.safety.Check(edits); err != nil {
			return nil, fmt.Errorf("safety check: %w", err)
		}

		return edits, nil
	}

	return nil, fmt.Errorf("code generation failed after 3 truncation retries")
}

// ComputeActionHash generates a deterministic hash for an action to detect
// duplicate or looped actions.
func ComputeActionHash(iteration int, description string, files []string, planHash string) string {
	all := fmt.Sprintf("%d%s%v%s", iteration, description, files, planHash)
	h := sha256.Sum256([]byte(all))
	return fmt.Sprintf("%x", h)
}

// Executor orchestrates the full ACT pipeline: code generation, sandbox
// verification, commit, and push.
type Executor struct {
	Git        *git.Repo
	GitState   *GitState
	Sandbox    *sandbox.Sandbox
	LLM        *llm.Client
	CodeGen    *CodeGenerator
	Applier    *edit.Applier
	AutoVerify spec.AutoVerifyConfig
}

// NewExecutor creates an Executor with all its subsystems.
func NewExecutor(repo *git.Repo, llmClient *llm.Client, sandboxCfg spec.SandboxConfig, autoVerifyCfg spec.AutoVerifyConfig, workDir string, protectedPaths []string) *Executor {
	safety := edit.NewSafety(protectedPaths)

	return &Executor{
		Git:      repo,
		GitState: NewGitState(repo),
		LLM:      llmClient,
		CodeGen:  NewCodeGenerator(llmClient, safety),
		Applier:  edit.NewApplier(workDir),
		AutoVerify: autoVerifyCfg,
	}
}

// ExecuteAction runs the full pipeline: generate code, safety check, apply,
// sandbox verify, commit, and push.
func (e *Executor) ExecuteAction(action *spec.Action, session *spec.Session, plan *spec.ActionPlan) error {
	action.Status = spec.ActionEditing
	e.GitState.EnterPhase("act", action.BranchID)

	edits, err := e.CodeGen.Generate(plan, session)
	if err != nil {
		e.GitState.ExitPhase(false, "act", "")
		return fmt.Errorf("generate code: %w", err)
	}

	if err := e.safetyCheck(edits); err != nil {
		e.GitState.ExitPhase(false, "act", "")
		return fmt.Errorf("safety check: %w", err)
	}

	if err := e.apply(edits); err != nil {
		e.GitState.ExitPhase(false, "act", "")
		return fmt.Errorf("apply: %w", err)
	}

	if err := e.Sandbox.Verify(e.AutoVerify); err != nil {
		e.GitState.ExitPhase(false, "act", "")
		return fmt.Errorf("sandbox verify: %w", err)
	}

	action.Status = spec.ActionVerified

	e.Git.AddAll()
	msg := e.commitMsg(action)
	if err := e.Git.Commit(msg); err != nil {
		e.GitState.ExitPhase(false, "act", "")
		return fmt.Errorf("commit: %w", err)
	}

	action.Status = spec.ActionCommitted

	if err := e.Git.PushWithUpstream(action.BranchID); err != nil {
		if err2 := e.Git.RebaseAndPush(action.BranchID, session.Goal); err2 != nil {
			e.GitState.ExitPhase(false, "act", "")
			return fmt.Errorf("push: %w", err2)
		}
	}

	action.Status = spec.ActionPushed

	e.GitState.ExitPhase(true, "act", "")
	return nil
}

func (e *Executor) safetyCheck(edits []spec.EditOperation) error {
	return e.CodeGen.safety.Check(edits)
}

func (e *Executor) apply(edits []spec.EditOperation) error {
	return e.Applier.Apply(edits)
}

func (e *Executor) commitMsg(action *spec.Action) string {
	return fmt.Sprintf("[gooping] %s", action.Description)
}
