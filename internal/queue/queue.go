// Package queue provides a database-backed FIFO queue for fixes and rebase
// operations, supporting the main agent loop's priority-based scheduling.
package queue

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

// Queue reads from the SQLite database to implement NextFix and NextRebase
// operations, using the database as the single source of truth.
type Queue struct {
	db *sql.DB
}

// New creates a Queue backed by the given database connection.
func New(db *sql.DB) *Queue {
	return &Queue{db: db}
}

// NextFix returns the oldest pending fix, or nil if none exist.
func (q *Queue) NextFix() *spec.Fix {
	row := q.db.QueryRow(`
		SELECT id, session_id, pr_number, pr_repo, logs, diagnosis, summary, status
		FROM fixes
		WHERE status = 'pending'
		ORDER BY created_at ASC
		LIMIT 1
	`)

	var f spec.Fix
	err := row.Scan(&f.ID, &f.SessionID, &f.PRNumber, &f.PRRepo,
		&f.Logs, &f.Diagnosis, &f.Summary, &f.Status)
	if err != nil {
		return nil
	}
	return &f
}

// PendingFixes returns the count of pending fixes.
func (q *Queue) PendingFixes() (int, error) {
	var count int
	err := q.db.QueryRow(`SELECT COUNT(*) FROM fixes WHERE status = 'pending'`).Scan(&count)
	return count, err
}

// NextRebase returns the oldest pending rebase and marks it as processing.
func (q *Queue) NextRebase() *spec.RebaseQueueItem {
	row := q.db.QueryRow(`
		SELECT id, session_id, branch_id, reason, status
		FROM rebase_queue
		WHERE status = 'pending'
		ORDER BY created_at ASC
		LIMIT 1
	`)

	var r spec.RebaseQueueItem
	err := row.Scan(&r.ID, &r.SessionID, &r.BranchID, &r.Reason, &r.Status)
	if err != nil {
		return nil
	}

	q.db.Exec(`UPDATE rebase_queue SET status = 'processing' WHERE id = ?`, r.ID)
	return &r
}

// NextStale returns the next pending rebase for a stale branch.
func (q *Queue) NextStale(sessionID string, staleAfter time.Duration) *spec.RebaseQueueItem {
	row := q.db.QueryRow(`
		SELECT rq.id, rq.session_id, rq.branch_id, rq.reason, rq.status
		FROM rebase_queue rq
		JOIN branches b ON b.id = rq.branch_id
		WHERE rq.status = 'pending'
		  AND b.session_id = ?
		  AND b.is_stale = TRUE
		ORDER BY rq.created_at ASC
		LIMIT 1
	`, sessionID)

	var r spec.RebaseQueueItem
	err := row.Scan(&r.ID, &r.SessionID, &r.BranchID, &r.Reason, &r.Status)
	if err != nil {
		return nil
	}
	return &r
}

// EnqueueFix inserts or replaces a fix in the queue.
func (q *Queue) EnqueueFix(fix *spec.Fix) error {
	_, err := q.db.Exec(`
		INSERT OR REPLACE INTO fixes (id, session_id, pr_number, pr_repo, logs, diagnosis, summary, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'pending')
	`, fix.ID, fix.SessionID, fix.PRNumber, fix.PRRepo, fix.Logs, fix.Diagnosis, fix.Summary)
	return err
}

// EnqueueRebase adds a rebase to the queue, ignoring duplicates for the same
// branch and reason.
func (q *Queue) EnqueueRebase(sessionID, branchID, reason string) error {
	id := fmt.Sprintf("reb_%s_%s_%d", sessionID[:8], branchID[:8], time.Now().UnixNano())
	_, err := q.db.Exec(`
		INSERT OR IGNORE INTO rebase_queue (id, session_id, branch_id, reason)
		VALUES (?, ?, ?, ?)
	`, id, sessionID, branchID, reason)
	return err
}
