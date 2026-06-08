package memory

// Schema is the full DDL for the Gooping SQLite database, including all
// tables, indexes, and constraints.
var Schema = `
CREATE TABLE IF NOT EXISTS schema_version (
    version     INTEGER PRIMARY KEY,
    applied_at  TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    checksum    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS config_meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id              TEXT PRIMARY KEY,
    goal            TEXT NOT NULL,
    mode            TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'active',
    iteration       INTEGER DEFAULT 0,
    autonomy        TEXT NOT NULL DEFAULT 'medium',
    budget_used     REAL DEFAULT 0,
    error_state     TEXT,
    eval_yes_count  INTEGER DEFAULT 0,
    started_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    crashed_at      TIMESTAMP,
    completed_at    TIMESTAMP
);

CREATE TABLE IF NOT EXISTS branches (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    name            TEXT NOT NULL,
    base_branch     TEXT NOT NULL,
    base_is_gooping BOOLEAN DEFAULT FALSE,
    last_rebase     TIMESTAMP,
    is_stale        BOOLEAN DEFAULT FALSE,
    is_active       BOOLEAN DEFAULT TRUE,
    diff_lines      INTEGER DEFAULT 0,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(session_id, name)
);

CREATE INDEX IF NOT EXISTS idx_branches_stale ON branches(is_stale) WHERE is_stale = TRUE;
CREATE INDEX IF NOT EXISTS idx_branches_session ON branches(session_id);

CREATE TABLE IF NOT EXISTS prs (
    number          INTEGER,
    repo            TEXT NOT NULL,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    branch_id       TEXT NOT NULL REFERENCES branches(id),
    title           TEXT NOT NULL,
    description     TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'open',
    ci_status       TEXT,
    draft           BOOLEAN DEFAULT TRUE,
    retries         INTEGER DEFAULT 0,
    max_retries     INTEGER DEFAULT 3,
    merged_at       TIMESTAMP,
    closed_at       TIMESTAMP,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (number, repo)
);

CREATE INDEX IF NOT EXISTS idx_prs_ci ON prs(ci_status);

CREATE TABLE IF NOT EXISTS actions (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    iteration       INTEGER NOT NULL,
    hash            TEXT NOT NULL,
    attempt         INTEGER DEFAULT 1,
    action_type     TEXT NOT NULL,
    description     TEXT NOT NULL,
    files           TEXT NOT NULL,
    branch_id       TEXT REFERENCES branches(id),
    status          TEXT NOT NULL DEFAULT 'planned',
    llm_cost        REAL,
    outcome         TEXT,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(session_id, iteration)
);

CREATE INDEX IF NOT EXISTS idx_actions_hash ON actions(hash);
CREATE INDEX IF NOT EXISTS idx_actions_session ON actions(session_id);

CREATE TABLE IF NOT EXISTS fingerprints (
    path            TEXT PRIMARY KEY,
    hash            TEXT NOT NULL,
    size            INTEGER NOT NULL,
    mod_time        TIMESTAMP NOT NULL,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS fixes (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    pr_number       INTEGER NOT NULL,
    pr_repo         TEXT NOT NULL,
    logs            TEXT NOT NULL,
    diagnosis       TEXT NOT NULL,
    summary         TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending',
    applied_at      TIMESTAMP,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (pr_number, pr_repo) REFERENCES prs(number, repo)
);

CREATE INDEX IF NOT EXISTS idx_fixes_status ON fixes(status) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS issues (
    number          INTEGER,
    repo            TEXT NOT NULL,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    title           TEXT NOT NULL,
    body_hash       TEXT NOT NULL,
    severity        TEXT,
    status          TEXT NOT NULL DEFAULT 'open',
    fix_pr          INTEGER,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (number, repo)
);

CREATE INDEX IF NOT EXISTS idx_issues_bodyhash ON issues(body_hash);

CREATE TABLE IF NOT EXISTS specs (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    name            TEXT NOT NULL,
    goal            TEXT NOT NULL,
    context         TEXT,
    design          TEXT,
    api_interface   TEXT,
    implementation  TEXT,
    acceptance      TEXT,
    status          TEXT NOT NULL DEFAULT 'draft',
    auto_approved   BOOLEAN DEFAULT FALSE,
    pr_number       INTEGER,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(session_id, name)
);

CREATE TABLE IF NOT EXISTS learnings (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    category        TEXT NOT NULL,
    description     TEXT NOT NULL,
    body_hash       TEXT NOT NULL UNIQUE,
    keywords        TEXT,
    context         TEXT,
    applied         BOOLEAN DEFAULT FALSE,
    source_pr       INTEGER,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    applied_at      TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_learnings_active ON learnings(applied) WHERE applied = FALSE;

CREATE TABLE IF NOT EXISTS llm_calls (
    id               TEXT PRIMARY KEY,
    session_id       TEXT NOT NULL REFERENCES sessions(id),
    model            TEXT NOT NULL,
    phase            TEXT NOT NULL,
    goroutine        TEXT NOT NULL,
    prompt_tokens    INTEGER NOT NULL,
    completion_tokens INTEGER NOT NULL,
    cost             REAL NOT NULL,
    estimated        BOOLEAN DEFAULT FALSE,
    duration_ms      INTEGER,
    success          BOOLEAN DEFAULT TRUE,
    created_at       TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_llm_calls_day ON llm_calls(created_at);
CREATE INDEX IF NOT EXISTS idx_llm_calls_session ON llm_calls(session_id);

CREATE TABLE IF NOT EXISTS loop_detection (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    plan_hash       TEXT NOT NULL,
    plan_type       TEXT NOT NULL,
    description     TEXT NOT NULL,
    count           INTEGER DEFAULT 1,
    first_seen      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_seen       TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(session_id, plan_hash)
);

CREATE TABLE IF NOT EXISTS rebase_queue (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES sessions(id),
    branch_id       TEXT NOT NULL REFERENCES branches(id),
    reason          TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending',
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(branch_id, reason)
);

CREATE INDEX IF NOT EXISTS idx_rebase_pending ON rebase_queue(status) WHERE status = 'pending';
`
