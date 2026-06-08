// Package planner implements the THINK phase: converting NavigationMap data
// into ActionPlans and evaluating goal completion.
package planner

import (
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Planner converts navigation maps into action plans based on session mode.
type Planner struct {
	cfg spec.LoopConfig
}

// New creates a Planner with the given loop configuration.
func New(cfg spec.LoopConfig) *Planner {
	return &Planner{cfg: cfg}
}

// Think generates an ActionPlan from the navigation map and session state.
// Returns nil if no plan can be produced.
func (p *Planner) Think(navMap *spec.NavigationMap, session *spec.Session) *spec.ActionPlan {
	if navMap == nil {
		return nil
	}

	description := p.buildPlanDescription(navMap, session)
	if description == "" {
		return nil
	}

	files := navMap.Files
	if len(files) > p.cfg.Exploration.MaxFilesPerRound {
		files = files[:p.cfg.Exploration.MaxFilesPerRound]
	}

	action := &spec.Action{
		ID:          generateID(session.ID),
		SessionID:   session.ID,
		Iteration:   session.Iteration + 1,
		Hash:        "",
		Attempt:     1,
		ActionType:  string(session.Mode),
		Description: description,
		Files:       joinFiles(files),
		Status:      spec.ActionPlanned,
		CreatedAt:   time.Now(),
	}

	return &spec.ActionPlan{
		Action:      action,
		Description: description,
		Files:       files,
		Strategy:    determineStrategy(session.Mode, navMap),
	}
}

func (p *Planner) buildPlanDescription(navMap *spec.NavigationMap, session *spec.Session) string {
	switch session.Mode {
	case spec.ModeFeature:
		return p.buildFeaturePlan(navMap, session)
	case spec.ModeBug:
		return p.buildBugPlan(navMap, session)
	case spec.ModeQuality:
		return p.buildQualityPlan(navMap, session)
	default:
		return p.buildFeaturePlan(navMap, session)
	}
}

func (p *Planner) buildFeaturePlan(navMap *spec.NavigationMap, session *spec.Session) string {
	if session.Goal != "" {
		return session.Goal
	}
	return "Explore and implement features in the codebase"
}

func (p *Planner) buildBugPlan(navMap *spec.NavigationMap, session *spec.Session) string {
	return "Identify and fix bugs in the codebase"
}

func (p *Planner) buildQualityPlan(navMap *spec.NavigationMap, session *spec.Session) string {
	return "Improve code quality, add tests, and refactor"
}

func determineStrategy(mode spec.Mode, navMap *spec.NavigationMap) string {
	if len(navMap.Opportunities) > 0 && navMap.Opportunities[0].Priority > 3 {
		return "opportunity"
	}
	return string(mode)
}

func generateID(sessionID string) string {
	shortID := sessionID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	return shortID + "_" + time.Now().Format("150405")
}

func joinFiles(files []string) string {
	result := ""
	for i, f := range files {
		if i > 0 {
			result += ","
		}
		result += f
	}
	return result
}
