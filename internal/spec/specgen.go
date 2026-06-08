package spec

import (
	"fmt"
	"time"
)

type SpecGenerator struct {
	Store SpecStore
}

type SpecStore interface {
	CreateSpec(spec *SpecDoc) error
	UpdateSpec(spec *SpecDoc) error
	GetPendingSpecs(sessionID string) ([]SpecDoc, error)
}

func NewSpecGenerator(store SpecStore) *SpecGenerator {
	return &SpecGenerator{Store: store}
}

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

func (s *SpecDoc) Approve() {
	s.AutoApproved = true
	s.Status = "approved"
	s.UpdatedAt = time.Now()
}
