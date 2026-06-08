package analyzer

import (
	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// OpportunityDetector analyzes the NavigationMap and identifies opportunities
// for codebase improvement.
type OpportunityDetector struct {
	analyzer *Analyzer
}

// NewOpportunityDetector creates an OpportunityDetector for the given Analyzer.
func NewOpportunityDetector(a *Analyzer) *OpportunityDetector {
	return &OpportunityDetector{analyzer: a}
}

// Detect returns a list of opportunities found in the navigation map.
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
