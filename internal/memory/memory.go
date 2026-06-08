package memory

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/RchrdHndrcks/falopa/gooping/internal/spec"
)

type Memory struct {
	db        *sql.DB
	sessionID string
}

func New(db *sql.DB, sessionID string) *Memory {
	return &Memory{db: db, sessionID: sessionID}
}

func (m *Memory) SaveLearning(category, description, bodyHash, keywords, context string, sourcePR int) error {
	id := fmt.Sprintf("lrn_%s_%d", m.sessionID[:8], time.Now().UnixNano())
	_, err := m.db.Exec(`
		INSERT OR IGNORE INTO learnings (id, session_id, category, description, body_hash, keywords, context, source_pr)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id, m.sessionID, category, description, bodyHash, keywords, context, sourcePR)
	return err
}

func (m *Memory) GetLearnings(category string, limit int) ([]spec.Learning, error) {
	if limit <= 0 {
		limit = 20
	}

	var rows *sql.Rows
	var err error
	if category != "" {
		rows, err = m.db.Query(`
			SELECT id, session_id, category, description, body_hash, COALESCE(keywords, ''),
			       COALESCE(context, ''), applied, COALESCE(source_pr, 0), created_at
			FROM learnings
			WHERE session_id = ? AND category = ? AND applied = FALSE
			ORDER BY created_at DESC LIMIT ?
		`, m.sessionID, category, limit)
	} else {
		rows, err = m.db.Query(`
			SELECT id, session_id, category, description, body_hash, COALESCE(keywords, ''),
			       COALESCE(context, ''), applied, COALESCE(source_pr, 0), created_at
			FROM learnings
			WHERE session_id = ? AND applied = FALSE
			ORDER BY created_at DESC LIMIT ?
		`, m.sessionID, limit)
	}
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

func (m *Memory) MarkApplied(id string) error {
	_, err := m.db.Exec(`UPDATE learnings SET applied=TRUE, applied_at=datetime('now') WHERE id=?`, id)
	return err
}

func (m *Memory) ReinjectLearnings(session *spec.Session) error {
	learnings, err := m.GetLearnings("", 10)
	if err != nil {
		return err
	}

	for _, l := range learnings {
		m.db.Exec(`UPDATE learnings SET applied=TRUE, applied_at=datetime('now') WHERE id=?`, l.ID)
	}

	return nil
}

func (m *Memory) HasDuplicate(bodyHash string) bool {
	var count int
	err := m.db.QueryRow(`SELECT COUNT(*) FROM learnings WHERE body_hash = ?`, bodyHash).Scan(&count)
	if err != nil {
		return false
	}
	return count > 0
}

func (m *Memory) PruneOldActions(retentionDays int) error {
	_, err := m.db.Exec(`
		DELETE FROM actions WHERE created_at < datetime('now', '-' || ? || ' days')
		AND session_id NOT IN (SELECT id FROM sessions WHERE status IN ('active', 'wind_down'))
	`, retentionDays)
	return err
}

func (m *Memory) PruneOldLearnings(retentionDays int) error {
	_, err := m.db.Exec(`
		DELETE FROM learnings WHERE applied = FALSE
		AND created_at < datetime('now', '-' || ? || ' days')
	`, retentionDays)
	return err
}

func (m *Memory) PruneOldLLMCalls(retentionDays int) error {
	_, err := m.db.Exec(`
		DELETE FROM llm_calls WHERE created_at < datetime('now', '-' || ? || ' days')
	`, retentionDays)
	return err
}
