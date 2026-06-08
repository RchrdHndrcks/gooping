package engine

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
	_ "modernc.org/sqlite"
)

// WriteOp represents a write operation to be serialized through the single
// writer goroutine.
type WriteOp struct {
	Op     string
	Args   map[string]interface{}
	Query  string
	Params []interface{}
	Done   chan error
	Result interface{}
}

// DB wraps a SQLite connection with a single-writer goroutine that serializes
// all write operations, ensuring thread-safe access without locks.
type DB struct {
	db     *sql.DB
	writes chan WriteOp
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.Mutex
}

// NewDB opens a SQLite database and starts the single-writer goroutine.
func NewDB(dbPath string) (*DB, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	ctx, cancel := context.WithCancel(context.Background())

	d := &DB{
		db:     db,
		writes: make(chan WriteOp, 100),
		ctx:    ctx,
		cancel: cancel,
	}

	if err := d.applyPragmas(); err != nil {
		cancel()
		db.Close()
		return nil, err
	}

	d.wg.Add(1)
	go d.writerLoop()

	return d, nil
}

func (d *DB) applyPragmas() error {
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
	}
	for _, p := range pragmas {
		if _, err := d.db.Exec(p); err != nil {
			return fmt.Errorf("pragma: %w", err)
		}
	}
	return nil
}

func (d *DB) writerLoop() {
	defer d.wg.Done()
	for {
		select {
		case <-d.ctx.Done():
			return
		case op := <-d.writes:
			d.executeOp(op)
		}
	}
}

func (d *DB) executeOp(op WriteOp) {
	var err error

	switch op.Op {
	case "exec":
		_, err = d.db.Exec(op.Query, op.Params...)
	case "query_row":
		err = d.db.QueryRow(op.Query, op.Params...).Scan(op.Result)
	case "budget_check":
		err = d.budgetCheckExec(op.Args["session_id"].(string), op.Args["estimated_cost"].(float64))
	default:
		err = fmt.Errorf("unknown op: %s", op.Op)
	}

	if op.Done != nil {
		op.Done <- err
	}
}

// Exec sends an Exec query through the single writer.
func (d *DB) Exec(query string, params ...interface{}) error {
	done := make(chan error, 1)
	d.writes <- WriteOp{
		Op:     "exec",
		Query:  query,
		Params: params,
		Done:   done,
	}
	return <-done
}

// BudgetCheck reserves budget for an LLM call if limits allow, returning an
// error if the daily or per-run budget would be exceeded.
func (d *DB) BudgetCheck(sessionID string, estimatedCost float64) error {
	done := make(chan error, 1)
	d.writes <- WriteOp{
		Op:   "budget_check",
		Args: map[string]interface{}{"session_id": sessionID, "estimated_cost": estimatedCost},
		Done: done,
	}
	return <-done
}

func (d *DB) budgetCheckExec(sessionID string, estimatedCost float64) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var dailyTotal float64
	err = tx.QueryRow(`
		SELECT COALESCE(SUM(CASE WHEN estimated THEN 0 ELSE cost END), 0)
		FROM llm_calls
		WHERE session_id = ?
		  AND (estimated = FALSE OR created_at > datetime('now', '-5 minutes'))
	`, sessionID).Scan(&dailyTotal)
	if err != nil {
		return fmt.Errorf("query daily total: %w", err)
	}

	var sessionTotal float64
	err = tx.QueryRow(`
		SELECT COALESCE(SUM(cost), 0) FROM llm_calls
		WHERE session_id = ?
	`, sessionID).Scan(&sessionTotal)
	if err != nil {
		return fmt.Errorf("query session total: %w", err)
	}

	var cfgDailyUSD, cfgMaxPerRun float64
	err = tx.QueryRow(`
		SELECT COALESCE(CAST(value AS REAL), 5.0) FROM config_meta WHERE key = 'daily_usd'
	`).Scan(&cfgDailyUSD)
	if err != nil {
		cfgDailyUSD = 5.0
	}

	err = tx.QueryRow(`
		SELECT COALESCE(CAST(value AS REAL), 50.0) FROM config_meta WHERE key = 'max_per_run'
	`).Scan(&cfgMaxPerRun)
	if err != nil {
		cfgMaxPerRun = 50.0
	}

	if dailyTotal+estimatedCost > cfgDailyUSD {
		return fmt.Errorf("daily budget would be exceeded: $%.2f + $%.2f > $%.2f",
			dailyTotal, estimatedCost, cfgDailyUSD)
	}

	if sessionTotal+estimatedCost > cfgMaxPerRun {
		return fmt.Errorf("max per-run budget would be exceeded: $%.2f + $%.2f > $%.2f",
			sessionTotal, estimatedCost, cfgMaxPerRun)
	}

	id := fmt.Sprintf("llm_%s_%d", sessionID[:8], time.Now().UnixNano())
	_, err = tx.Exec(`
		INSERT INTO llm_calls (id, session_id, model, phase, goroutine, prompt_tokens, completion_tokens, cost, estimated, success)
		VALUES (?, ?, 'reserved', 'budget_check', 'main', 0, 0, ?, TRUE, TRUE)
	`, id, sessionID, estimatedCost)
	if err != nil {
		return fmt.Errorf("reserve budget: %w", err)
	}

	return tx.Commit()
}

// ReserveLLMCall reserves budget for an LLM call and returns a reservation ID.
func (d *DB) ReserveLLMCall(sessionID, model, phase, goroutine string, estimatedCost float64) (string, error) {
	done := make(chan error, 1)
	result := make(chan string, 1)

	d.writes <- WriteOp{
		Op: "reserve_llm",
		Args: map[string]interface{}{
			"session_id":     sessionID,
			"model":          model,
			"phase":          phase,
			"goroutine":      goroutine,
			"estimated_cost": estimatedCost,
		},
		Done:   done,
		Result: result,
	}

	id := <-result
	err := <-done
	return id, err
}

// CommitLLMCall updates an estimated LLM call with actual usage and cost.
func (d *DB) CommitLLMCall(callID string, realCost float64, promptTokens, completionTokens int, durationMs int, success bool) error {
	return d.Exec(`
		UPDATE llm_calls SET
			cost = ?,
			prompt_tokens = ?,
			completion_tokens = ?,
			duration_ms = ?,
			estimated = FALSE,
			success = ?
		WHERE id = ?
	`, realCost, promptTokens, completionTokens, durationMs, success, callID)
}

// RunMigrations executes the SQL schema to create tables and indexes.
func (d *DB) RunMigrations(schema string) error {
	_, err := d.db.Exec(schema)
	return err
}

// GetDB returns the underlying sql.DB for read-only access by other subsystems.
func (d *DB) GetDB() *sql.DB {
	return d.db
}

// Close shuts down the writer goroutine and closes the database.
func (d *DB) Close() error {
	d.cancel()
	d.wg.Wait()
	return d.db.Close()
}

// ExecDirect executes a write query directly on the database bypassing the
// single-writer queue. Used for internal batch operations.
func (d *DB) ExecDirect(query string, params ...interface{}) (sql.Result, error) {
	return d.db.Exec(query, params...)
}

// QueryRowDirect executes a read query returning a single row.
func (d *DB) QueryRowDirect(query string, params ...interface{}) *sql.Row {
	return d.db.QueryRow(query, params...)
}

// QueryDirect executes a read query returning multiple rows.
func (d *DB) QueryDirect(query string, params ...interface{}) (*sql.Rows, error) {
	return d.db.Query(query, params...)
}

// GetLastActiveSession returns the most recent session that is active, paused,
// paused_for_review, or in wind-down.
func (d *DB) GetLastActiveSession() *spec.Session {
	row := d.db.QueryRow(`
		SELECT id, goal, mode, status, iteration, autonomy, budget_used,
		       COALESCE(error_state, ''), eval_yes_count, started_at
		FROM sessions
		WHERE status IN ('active', 'paused', 'paused_for_review', 'wind_down')
		ORDER BY started_at DESC
		LIMIT 1
	`)

	var s spec.Session
	err := row.Scan(&s.ID, &s.Goal, &s.Mode, &s.Status, &s.Iteration,
		&s.Autonomy, &s.BudgetUsed, &s.ErrorState, &s.EvalYesCount, &s.StartedAt)
	if err != nil {
		return nil
	}
	return &s
}

// GetLastAction returns the latest action for a session, ordered by iteration desc.
func (d *DB) GetLastAction(sessionID string) *spec.Action {
	row := d.db.QueryRow(`
		SELECT id, session_id, iteration, hash, attempt, action_type, description,
		       files, COALESCE(branch_id, ''), status, COALESCE(llm_cost, 0), COALESCE(outcome, '')
		FROM actions
		WHERE session_id = ?
		ORDER BY iteration DESC
		LIMIT 1
	`, sessionID)

	var a spec.Action
	err := row.Scan(&a.ID, &a.SessionID, &a.Iteration, &a.Hash, &a.Attempt,
		&a.ActionType, &a.Description, &a.Files, &a.BranchID, &a.Status,
		&a.LLMCost, &a.Outcome)
	if err != nil {
		return nil
	}
	return &a
}

// CreateSession inserts a new session record.
func (d *DB) CreateSession(session *spec.Session) error {
	return d.Exec(`
		INSERT INTO sessions (id, goal, mode, status, iteration, autonomy, budget_used, eval_yes_count, started_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, session.ID, session.Goal, session.Mode, session.Status, session.Iteration,
		session.Autonomy, session.BudgetUsed, session.EvalYesCount, session.StartedAt)
}

// UpdateSession persists changes to an existing session.
func (d *DB) UpdateSession(session *spec.Session) error {
	return d.Exec(`
		UPDATE sessions SET status=?, iteration=?, budget_used=?, error_state=?,
			eval_yes_count=?, crashed_at=?, completed_at=?
		WHERE id=?
	`, session.Status, session.Iteration, session.BudgetUsed, session.ErrorState,
		session.EvalYesCount, session.CrashedAt, session.CompletedAt, session.ID)
}

// MarkSessionFailed sets a session's status to failed with a reason.
func (d *DB) MarkSessionFailed(sessionID, reason string) error {
	return d.Exec(`UPDATE sessions SET status='failed', error_state=? WHERE id=?`, reason, sessionID)
}

// CreateAction inserts a new action record.
func (d *DB) CreateAction(action *spec.Action) error {
	return d.Exec(`
		INSERT INTO actions (id, session_id, iteration, hash, attempt, action_type, description, files, branch_id, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, action.ID, action.SessionID, action.Iteration, action.Hash, action.Attempt,
		action.ActionType, action.Description, action.Files, action.BranchID, action.Status, action.CreatedAt)
}

// UpdateAction persists changes to an existing action.
func (d *DB) UpdateAction(action *spec.Action) error {
	return d.Exec(`
		UPDATE actions SET status=?, llm_cost=?, outcome=? WHERE id=?
	`, action.Status, action.LLMCost, action.Outcome, action.ID)
}

// DeleteAction removes an action by ID.
func (d *DB) DeleteAction(id string) error {
	return d.Exec(`DELETE FROM actions WHERE id=?`, id)
}

// GetActionByHash looks up a non-failed action by session ID and plan hash.
func (d *DB) GetActionByHash(sessionID, hash string) *spec.Action {
	row := d.db.QueryRow(`
		SELECT id, session_id, iteration, hash, attempt, action_type, description,
		       files, COALESCE(branch_id, ''), status, COALESCE(llm_cost, 0), COALESCE(outcome, '')
		FROM actions
		WHERE session_id = ? AND hash = ? AND status NOT IN ('failed')
		LIMIT 1
	`, sessionID, hash)

	var a spec.Action
	err := row.Scan(&a.ID, &a.SessionID, &a.Iteration, &a.Hash, &a.Attempt,
		&a.ActionType, &a.Description, &a.Files, &a.BranchID, &a.Status,
		&a.LLMCost, &a.Outcome)
	if err != nil {
		return nil
	}
	return &a
}

// CreateBranch inserts a new branch record.
func (d *DB) CreateBranch(branch *spec.Branch) error {
	return d.Exec(`
		INSERT INTO branches (id, session_id, name, base_branch, base_is_gooping, is_active, diff_lines, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, branch.ID, branch.SessionID, branch.Name, branch.BaseBranch,
		branch.BaseIsGooping, branch.IsActive, branch.DiffLines, branch.CreatedAt)
}

// EndBranch marks a branch as inactive.
func (d *DB) EndBranch(branchID string) error {
	return d.Exec(`UPDATE branches SET is_active=FALSE WHERE id=?`, branchID)
}

// ReTargetBranch updates a branch's base branch.
func (d *DB) ReTargetBranch(branchID, newBase string) error {
	return d.Exec(`UPDATE branches SET base_branch=? WHERE id=?`, newBase, branchID)
}

// MarkBranchStale marks a branch as stale, triggering a rebase.
func (d *DB) MarkBranchStale(branchID string) error {
	return d.Exec(`UPDATE branches SET is_stale=TRUE WHERE id=?`, branchID)
}

// GetBranchesByBase returns all active branches with the given base branch.
func (d *DB) GetBranchesByBase(baseBranch string) []spec.Branch {
	rows, err := d.db.Query(`
		SELECT id, session_id, name, base_branch, base_is_gooping, is_stale, is_active, diff_lines, created_at
		FROM branches
		WHERE base_branch = ? AND is_active = TRUE
	`, baseBranch)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var branches []spec.Branch
	for rows.Next() {
		var b spec.Branch
		if err := rows.Scan(&b.ID, &b.SessionID, &b.Name, &b.BaseBranch,
			&b.BaseIsGooping, &b.IsStale, &b.IsActive, &b.DiffLines, &b.CreatedAt); err == nil {
			branches = append(branches, b)
		}
	}
	return branches
}

// GetActiveBranches returns all active branches for a session.
func (d *DB) GetActiveBranches(sessionID string) []spec.Branch {
	rows, err := d.db.Query(`
		SELECT id, session_id, name, base_branch, base_is_gooping, is_stale, is_active, diff_lines, created_at
		FROM branches
		WHERE session_id = ? AND is_active = TRUE
	`, sessionID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var branches []spec.Branch
	for rows.Next() {
		var b spec.Branch
		if err := rows.Scan(&b.ID, &b.SessionID, &b.Name, &b.BaseBranch,
			&b.BaseIsGooping, &b.IsStale, &b.IsActive, &b.DiffLines, &b.CreatedAt); err == nil {
			branches = append(branches, b)
		}
	}
	return branches
}

// GetBranchByID returns a branch by its ID.
func (d *DB) GetBranchByID(branchID string) *spec.Branch {
	row := d.db.QueryRow(`
		SELECT id, session_id, name, base_branch, base_is_gooping, is_stale, is_active, diff_lines, created_at
		FROM branches WHERE id = ?
	`, branchID)

	var b spec.Branch
	err := row.Scan(&b.ID, &b.SessionID, &b.Name, &b.BaseBranch,
		&b.BaseIsGooping, &b.IsStale, &b.IsActive, &b.DiffLines, &b.CreatedAt)
	if err != nil {
		return nil
	}
	return &b
}

// CreatePR inserts a new PR record.
func (d *DB) CreatePR(pr *spec.PR) error {
	return d.Exec(`
		INSERT INTO prs (number, repo, session_id, branch_id, title, description, status, ci_status, draft, retries, max_retries, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, pr.Number, pr.Repo, pr.SessionID, pr.BranchID, pr.Title, pr.Description,
		pr.Status, pr.CIStatus, pr.Draft, pr.Retries, pr.MaxRetries, pr.CreatedAt)
}

// UpdatePR persists changes to an existing PR.
func (d *DB) UpdatePR(pr *spec.PR) error {
	return d.Exec(`
		UPDATE prs SET status=?, ci_status=?, draft=?, retries=? WHERE number=? AND repo=?
	`, pr.Status, pr.CIStatus, pr.Draft, pr.Retries, pr.Number, pr.Repo)
}

// SetCIStatus updates the CI status of a PR.
func (d *DB) SetCIStatus(pr spec.PR, status spec.CIStatus) error {
	return d.Exec(`UPDATE prs SET ci_status=? WHERE number=? AND repo=?`, status, pr.Number, pr.Repo)
}

// SetStatus is an alias for SetCIStatus.
func (d *DB) SetStatus(pr spec.PR, status spec.CIStatus) error {
	return d.SetCIStatus(pr, status)
}

// IncrementRetries increments the retry count for a PR.
func (d *DB) IncrementRetries(pr spec.PR) error {
	return d.Exec(`UPDATE prs SET retries=retries+1 WHERE number=? AND repo=?`, pr.Number, pr.Repo)
}

// MarkPRMerged marks a PR as merged with the current timestamp.
func (d *DB) MarkPRMerged(pr spec.PR) error {
	now := time.Now()
	return d.Exec(`UPDATE prs SET status='closed', merged_at=? WHERE number=? AND repo=?`, now, pr.Number, pr.Repo)
}

// MarkPRClosed marks a PR as closed without merge.
func (d *DB) MarkPRClosed(pr spec.PR) error {
	now := time.Now()
	return d.Exec(`UPDATE prs SET status='closed', closed_at=? WHERE number=? AND repo=?`, now, pr.Number, pr.Repo)
}

// LinkPR updates the CI status for a PR identified by branch.
func (d *DB) LinkPR(branchID string, prNumber int, repo string, ciStatus spec.CIStatus) error {
	return d.Exec(`UPDATE prs SET ci_status=? WHERE number=? AND repo=?`, ciStatus, prNumber, repo)
}

// GetPRByBranchID returns the PR associated with a branch.
func (d *DB) GetPRByBranchID(branchID string) *spec.PR {
	row := d.db.QueryRow(`
		SELECT number, repo, session_id, branch_id, title, description, status,
		       COALESCE(ci_status, ''), draft, retries, max_retries, created_at
		FROM prs WHERE branch_id = ?
	`, branchID)

	var pr spec.PR
	err := row.Scan(&pr.Number, &pr.Repo, &pr.SessionID, &pr.BranchID, &pr.Title,
		&pr.Description, &pr.Status, &pr.CIStatus, &pr.Draft, &pr.Retries,
		&pr.MaxRetries, &pr.CreatedAt)
	if err != nil {
		return nil
	}
	return &pr
}

// GetPRsByCIStatus returns all PRs with the given CI status.
func (d *DB) GetPRsByCIStatus(ciStatus spec.CIStatus) []spec.PR {
	rows, err := d.db.Query(`
		SELECT number, repo, session_id, branch_id, title, description, status,
		       COALESCE(ci_status, ''), draft, retries, max_retries, created_at
		FROM prs WHERE ci_status = ?
	`, string(ciStatus))
	if err != nil {
		return nil
	}
	defer rows.Close()

	var prs []spec.PR
	for rows.Next() {
		var pr spec.PR
		if err := rows.Scan(&pr.Number, &pr.Repo, &pr.SessionID, &pr.BranchID, &pr.Title,
			&pr.Description, &pr.Status, &pr.CIStatus, &pr.Draft, &pr.Retries,
			&pr.MaxRetries, &pr.CreatedAt); err == nil {
			prs = append(prs, pr)
		}
	}
	return prs
}

// GetOpenPRs returns all open PRs for a session.
func (d *DB) GetOpenPRs(sessionID string) []spec.PR {
	rows, err := d.db.Query(`
		SELECT number, repo, session_id, branch_id, title, description, status,
		       COALESCE(ci_status, ''), draft, retries, max_retries, created_at
		FROM prs WHERE session_id = ? AND status = 'open'
	`, sessionID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var prs []spec.PR
	for rows.Next() {
		var pr spec.PR
		if err := rows.Scan(&pr.Number, &pr.Repo, &pr.SessionID, &pr.BranchID, &pr.Title,
			&pr.Description, &pr.Status, &pr.CIStatus, &pr.Draft, &pr.Retries,
			&pr.MaxRetries, &pr.CreatedAt); err == nil {
			prs = append(prs, pr)
		}
	}
	return prs
}

// SaveFix persists a CI fix record.
func (d *DB) SaveFix(fix *spec.Fix) error {
	return d.Exec(`
		INSERT INTO fixes (id, session_id, pr_number, pr_repo, logs, diagnosis, summary, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, fix.ID, fix.SessionID, fix.PRNumber, fix.PRRepo, fix.Logs, fix.Diagnosis, fix.Summary, fix.Status)
}

// GetNextUnplannedIssue returns the next open issue without an associated fix PR.
func (d *DB) GetNextUnplannedIssue(sessionID string) *spec.Issue {
	row := d.db.QueryRow(`
		SELECT number, repo, session_id, title, body_hash, COALESCE(severity, ''), status, COALESCE(fix_pr, 0)
		FROM issues
		WHERE session_id = ? AND status = 'open' AND fix_pr IS NULL
		LIMIT 1
	`, sessionID)

	var i spec.Issue
	err := row.Scan(&i.Number, &i.Repo, &i.SessionID, &i.Title, &i.BodyHash,
		&i.Severity, &i.Status, &i.FixPR)
	if err != nil {
		return nil
	}
	return &i
}

// RecordPlanLoop records or increments the loop counter for a plan hash.
func (d *DB) RecordPlanLoop(sessionID, planHash string) error {
	_, err := d.db.Exec(`
		INSERT INTO loop_detection (id, session_id, plan_hash, plan_type, description, count, first_seen, last_seen)
		VALUES (?, ?, ?, 'unknown', '', 1, datetime('now'), datetime('now'))
		ON CONFLICT(session_id, plan_hash) DO UPDATE SET
			count = count + 1,
			last_seen = datetime('now')
	`, fmt.Sprintf("lp_%s_%d", sessionID[:8], time.Now().UnixNano()), sessionID, planHash)
	return err
}

// GetLoopCount returns how many times a plan hash has been detected as a loop.
func (d *DB) GetLoopCount(sessionID, planHash string) int {
	var count int
	err := d.db.QueryRow(`
		SELECT COALESCE(count, 0) FROM loop_detection
		WHERE session_id = ? AND plan_hash = ?
	`, sessionID, planHash).Scan(&count)
	if err != nil {
		return 0
	}
	return count
}

// UpsertFingerprint inserts or updates a file fingerprint record.
func (d *DB) UpsertFingerprint(path, hash string, size int64, modTime time.Time) error {
	return d.Exec(`
		INSERT INTO fingerprints (path, hash, size, mod_time, updated_at)
		VALUES (?, ?, ?, ?, datetime('now'))
		ON CONFLICT(path) DO UPDATE SET
			hash = excluded.hash,
			size = excluded.size,
			mod_time = excluded.mod_time,
			updated_at = datetime('now')
	`, path, hash, size, modTime)
}

// DeleteFingerprint removes a file fingerprint record.
func (d *DB) DeleteFingerprint(path string) error {
	return d.Exec(`DELETE FROM fingerprints WHERE path = ?`, path)
}

// EnqueueRebase adds a rebase request to the queue.
func (d *DB) EnqueueRebase(sessionID, branchID, reason string) error {
	id := fmt.Sprintf("reb_%s_%s_%d", sessionID[:8], branchID[:8], time.Now().UnixNano())
	_, err := d.db.Exec(`
		INSERT OR IGNORE INTO rebase_queue (id, session_id, branch_id, reason)
		VALUES (?, ?, ?, ?)
	`, id, sessionID, branchID, reason)
	return err
}

// MarkCIPending sets a PR's CI status to pending.
func (d *DB) MarkCIPending(pr spec.PR) error {
	return d.SetCIStatus(pr, spec.CIPending)
}

// CreateSpec persists a new SpecDoc.
func (d *DB) CreateSpec(s *spec.SpecDoc) error {
	return d.Exec(`
		INSERT INTO specs (id, session_id, name, goal, context, design, api_interface, implementation, acceptance, status, auto_approved, pr_number, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, s.ID, s.SessionID, s.Name, s.Goal, s.Context, s.Design, s.APIInterface,
		s.Implementation, s.Acceptance, s.Status, s.AutoApproved, s.PRNumber, s.CreatedAt, s.UpdatedAt)
}

// UpdateSpec persists changes to an existing SpecDoc.
func (d *DB) UpdateSpec(s *spec.SpecDoc) error {
	return d.Exec(`
		UPDATE specs SET status=?, auto_approved=?, pr_number=?, updated_at=? WHERE id=?
	`, s.Status, s.AutoApproved, s.PRNumber, s.UpdatedAt, s.ID)
}

// GetPendingSpecs returns all draft specs for a session.
func (d *DB) GetPendingSpecs(sessionID string) ([]spec.SpecDoc, error) {
	rows, err := d.db.Query(`
		SELECT id, session_id, name, goal, COALESCE(context, ''), COALESCE(design, ''),
		       COALESCE(api_interface, ''), COALESCE(implementation, ''), COALESCE(acceptance, ''),
		       status, auto_approved, COALESCE(pr_number, 0), created_at, updated_at
		FROM specs WHERE session_id = ? AND status = 'draft'
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var specs []spec.SpecDoc
	for rows.Next() {
		var s spec.SpecDoc
		if err := rows.Scan(&s.ID, &s.SessionID, &s.Name, &s.Goal, &s.Context, &s.Design,
			&s.APIInterface, &s.Implementation, &s.Acceptance, &s.Status, &s.AutoApproved,
			&s.PRNumber, &s.CreatedAt, &s.UpdatedAt); err == nil {
			specs = append(specs, s)
		}
	}
	return specs, nil
}

// CleanupEstimatedCalls removes stale estimated LLM call records older than 1 hour.
func (d *DB) CleanupEstimatedCalls() error {
	_, err := d.db.Exec(`DELETE FROM llm_calls WHERE estimated = TRUE AND created_at < datetime('now', '-1 hour')`)
	return err
}

// GetSession returns a session by its ID.
func (d *DB) GetSession(id string) *spec.Session {
	row := d.db.QueryRow(`
		SELECT id, goal, mode, status, iteration, autonomy, budget_used,
		       COALESCE(error_state, ''), eval_yes_count, started_at
		FROM sessions WHERE id = ?
	`, id)

	var s spec.Session
	err := row.Scan(&s.ID, &s.Goal, &s.Mode, &s.Status, &s.Iteration,
		&s.Autonomy, &s.BudgetUsed, &s.ErrorState, &s.EvalYesCount, &s.StartedAt)
	if err != nil {
		return nil
	}
	return &s
}

// SaveLearning persists a learning record (dedup by body_hash).
func (d *DB) SaveLearning(l *spec.Learning) error {
	return d.Exec(`
		INSERT OR IGNORE INTO learnings (id, session_id, category, description, body_hash, keywords, context, source_pr)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, l.ID, l.SessionID, l.Category, l.Description, l.BodyHash, l.Keywords, l.Context, l.SourcePR)
}

// GetUnappliedLearnings returns up to 20 unapplied learnings for a session.
func (d *DB) GetUnappliedLearnings(sessionID string) ([]spec.Learning, error) {
	rows, err := d.db.Query(`
		SELECT id, session_id, category, description, body_hash, COALESCE(keywords, ''),
		       COALESCE(context, ''), applied, COALESCE(source_pr, 0), created_at
		FROM learnings
		WHERE session_id = ? AND applied = FALSE
		ORDER BY created_at DESC
		LIMIT 20
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var learnings []spec.Learning
	for rows.Next() {
		var l spec.Learning
		if err := rows.Scan(&l.ID, &l.SessionID, &l.Category, &l.Description, &l.BodyHash,
			&l.Keywords, &l.Context, &l.Applied, &l.SourcePR, &l.CreatedAt); err == nil {
			learnings = append(learnings, l)
		}
	}
	return learnings, nil
}
