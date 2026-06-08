package planner

import (
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Evaluator assesses goal completion based on success criteria or consecutive
// LLM evaluations.
type Evaluator struct {
	cfg spec.LoopConfig
}

// NewEvaluator creates an Evaluator with the given loop configuration.
func NewEvaluator(cfg spec.LoopConfig) *Evaluator {
	return &Evaluator{cfg: cfg}
}

// Evaluate checks whether the session goal has been completed.
func (e *Evaluator) Evaluate(session *spec.Session, config *spec.Config) (bool, string) {
	if len(config.SuccessCriteria) == 0 {
		return e.evaluateWithoutCriteria(session)
	}

	return false, "in_progress"
}

func (e *Evaluator) evaluateWithoutCriteria(session *spec.Session) (bool, string) {
	if session.EvalYesCount >= 2 {
		return true, "Goal completed by LLM evaluation (2 consecutive YES)"
	}
	return false, ""
}

// EvaluateGoal is a convenience wrapper around evaluateWithoutCriteria.
func (e *Evaluator) EvaluateGoal(session *spec.Session) (bool, string) {
	return e.evaluateWithoutCriteria(session)
}
