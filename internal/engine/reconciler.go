package engine

import (
	"context"
	"log"
	"time"
)

// Reconciler periodically runs background maintenance tasks such as cleaning
// up stale estimated LLM call records.
type Reconciler struct {
	db       *DB
	interval time.Duration
}

// NewReconciler creates a Reconciler that runs at the given interval.
func NewReconciler(db *DB, interval time.Duration) *Reconciler {
	return &Reconciler{db: db, interval: interval}
}

// Run starts the reconciliation loop, running maintenance every tick.
func (r *Reconciler) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.reconcile()
		}
	}
}

func (r *Reconciler) reconcile() {
	if err := r.db.CleanupEstimatedCalls(); err != nil {
		log.Printf("cleanup estimated calls: %v", err)
	}
}
