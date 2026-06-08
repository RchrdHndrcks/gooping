package engine

import (
	"context"
	"log"
	"time"
)

type Reconciler struct {
	db       *DB
	interval time.Duration
}

func NewReconciler(db *DB, interval time.Duration) *Reconciler {
	return &Reconciler{db: db, interval: interval}
}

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
