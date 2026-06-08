package analyzer

import (
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

type OpportunityDetector struct {
	analyzer *Analyzer
}

func NewOpportunityDetector(a *Analyzer) *OpportunityDetector {
	return &OpportunityDetector{analyzer: a}
}

func (d *OpportunityDetector) Detect(navMap *spec.NavigationMap) []spec.Opportunity {
	var opportunities []spec.Opportunity

	if len(navMap.Packages) == 0 {
		opportunities = append(opportunities, spec.Opportunity{
			Type:        "initial_setup",
			Description: "No packages found. Project may need initialization.",
			Priority:    1,
		})
	}

	opportunities = append(opportunities, spec.Opportunity{
		Type:        "exploration",
		Description: "Explore codebase structure and identify areas for improvement",
		Files:       navMap.Files,
		Priority:    5,
	})

	return opportunities
}
