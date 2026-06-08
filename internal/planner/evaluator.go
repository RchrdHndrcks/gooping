package planner

import (
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

type Evaluator struct {
	cfg spec.LoopConfig
}

func NewEvaluator(cfg spec.LoopConfig) *Evaluator {
	return &Evaluator{cfg: cfg}
}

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

func (e *Evaluator) EvaluateGoal(session *spec.Session) (bool, string) {
	return e.evaluateWithoutCriteria(session)
}
