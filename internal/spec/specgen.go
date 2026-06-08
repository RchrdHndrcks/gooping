package spec

import (
	"fmt"
	"time"
)

// SpecGenerator handles the creation and lifecycle of feature specification
// documents within a session.
type SpecGenerator struct {
	Store SpecStore
}

// SpecStore is the persistence interface for SpecDoc entities.
type SpecStore interface {
	CreateSpec(spec *SpecDoc) error
	UpdateSpec(spec *SpecDoc) error
	GetPendingSpecs(sessionID string) ([]SpecDoc, error)
}

// NewSpecGenerator creates a new SpecGenerator backed by the given store.
func NewSpecGenerator(store SpecStore) *SpecGenerator {
	return &SpecGenerator{Store: store}
}

// ProcessPending processes all pending specs for a session, marking draft
// non-approved specs as skipped.
func (g *SpecGenerator) ProcessPending(sessionID string) error {
	specs, err := g.Store.GetPendingSpecs(sessionID)
	if err != nil {
		return err
	}

	for _, s := range specs {
		if s.Status == "draft" && !s.AutoApproved {
			s.Status = "skip"
			s.UpdatedAt = time.Now()
			g.Store.UpdateSpec(&s)
		}
	}

	return nil
}

// GenerateSpec creates a new draft SpecDoc for the given session and goal.
func (g *SpecGenerator) GenerateSpec(sessionID, name, goal string) *SpecDoc {
	return &SpecDoc{
		ID:        fmt.Sprintf("spec_%s_%d", sessionID[:8], time.Now().UnixNano()),
		SessionID: sessionID,
		Name:      name,
		Goal:      goal,
		Status:    "draft",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// Approve marks a SpecDoc as approved and updates its timestamp.
func (s *SpecDoc) Approve() {
	s.AutoApproved = true
	s.Status = "approved"
	s.UpdatedAt = time.Now()
}
