-- The event log: every state change, hash-chained. The scope columns sit outside the hash.
CREATE TABLE events (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    type TEXT NOT NULL,
    v INTEGER NOT NULL,
    at TEXT NOT NULL,
    payload TEXT NOT NULL,
    prev_hash BLOB NOT NULL,
    hash BLOB NOT NULL,
    run_id TEXT,
    task_id TEXT,
    goal_id TEXT,
    room_id TEXT
);

CREATE INDEX events_run ON events(run_id, seq);
CREATE INDEX events_task ON events(task_id, seq);
CREATE INDEX events_goal ON events(goal_id, seq);
CREATE INDEX events_room ON events(room_id, seq);

-- The idempotency ledger.
CREATE TABLE commands (
    key TEXT PRIMARY KEY,
    result BLOB NOT NULL,
    digest BLOB NOT NULL
);

-- The roster.
CREATE TABLE personas (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    role TEXT NOT NULL,
    position INTEGER NOT NULL,
    conversation TEXT NOT NULL DEFAULT '',
    queue TEXT NOT NULL DEFAULT '',
    suggestions TEXT NOT NULL DEFAULT '',
    brief TEXT NOT NULL DEFAULT '',
    look TEXT NOT NULL DEFAULT '',
    dismissed_at TEXT NOT NULL DEFAULT '',
    desk TEXT NOT NULL DEFAULT '',
    model_tier TEXT NOT NULL DEFAULT '',
    notes_off INTEGER NOT NULL DEFAULT 0,
    notes_ask INTEGER NOT NULL DEFAULT 0,
    title TEXT NOT NULL DEFAULT '',
    desk_props TEXT NOT NULL DEFAULT '',
    own_setup INTEGER NOT NULL DEFAULT 0,
    model_name TEXT NOT NULL DEFAULT '',
    going_home INTEGER NOT NULL DEFAULT 0,
    host_swap TEXT NOT NULL DEFAULT '',
    runtime TEXT NOT NULL DEFAULT 'claude',
    progress TEXT NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX personas_desk ON personas(desk) WHERE desk <> '' AND dismissed_at = '';

-- Runs and their approval cards.
CREATE TABLE runs (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    persona_id TEXT NOT NULL,
    workspace TEXT NOT NULL,
    model TEXT NOT NULL,
    confined INTEGER NOT NULL,
    state TEXT NOT NULL,
    turn_running INTEGER NOT NULL,
    turns INTEGER NOT NULL,
    ended_as TEXT NOT NULL,
    session TEXT NOT NULL DEFAULT '',
    resumes INTEGER NOT NULL DEFAULT 0,
    window INTEGER NOT NULL DEFAULT 0,
    detached INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX runs_position ON runs(position);
CREATE INDEX runs_persona ON runs(persona_id, position);
CREATE INDEX runs_not_ended ON runs(position) WHERE state <> 'ended';

CREATE TABLE approvals (
    run_id TEXT NOT NULL REFERENCES runs(id),
    idx INTEGER NOT NULL,
    id TEXT NOT NULL UNIQUE,
    tool_use_id TEXT NOT NULL,
    tool TEXT NOT NULL,
    input BLOB,
    hash TEXT NOT NULL,
    tier TEXT NOT NULL,
    state TEXT NOT NULL,
    decision TEXT NOT NULL,
    note TEXT NOT NULL,
    reason TEXT NOT NULL,
    opened_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    closed_at TEXT NOT NULL,
    cause TEXT NOT NULL,
    rules TEXT NOT NULL DEFAULT '',
    keeps TEXT NOT NULL DEFAULT '',
    keep TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (run_id, idx)
);

-- Projects, tasks, gate receipts and goals.
CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    name TEXT NOT NULL,
    auto_on INTEGER NOT NULL DEFAULT 1,
    auto_max_items INTEGER NOT NULL DEFAULT 4,
    auto_max_size TEXT NOT NULL DEFAULT 'M',
    auto_kinds TEXT NOT NULL DEFAULT '["code","document"]',
    auto_hold_seconds INTEGER NOT NULL DEFAULT 30
);

CREATE TABLE project_roots (
    project_id TEXT NOT NULL REFERENCES projects(id),
    root_id TEXT NOT NULL,
    position INTEGER NOT NULL,
    kind TEXT NOT NULL,
    path TEXT NOT NULL,
    branch TEXT NOT NULL,
    PRIMARY KEY (project_id, root_id)
);

CREATE TABLE tasks (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    project_id TEXT NOT NULL REFERENCES projects(id),
    contract TEXT NOT NULL,
    state TEXT NOT NULL,
    persona_id TEXT NOT NULL,
    run_id TEXT NOT NULL,
    attempts INTEGER NOT NULL,
    bases TEXT NOT NULL,
    blocker TEXT NOT NULL,
    delivery TEXT NOT NULL,
    checklist TEXT NOT NULL,
    frozen TEXT NOT NULL,
    landings TEXT NOT NULL,
    goal_id TEXT NOT NULL DEFAULT '',
    deps TEXT NOT NULL DEFAULT '[]',
    role TEXT NOT NULL DEFAULT '',
    size TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 0,
    merge_report TEXT NOT NULL DEFAULT '',
    stalled TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL DEFAULT '',
    record TEXT NOT NULL DEFAULT '',
    work_type TEXT NOT NULL DEFAULT '',
    owner TEXT NOT NULL DEFAULT '',
    state_since TEXT NOT NULL DEFAULT '',
    progress TEXT NOT NULL DEFAULT '',
    review TEXT NOT NULL DEFAULT ''
);

CREATE TABLE receipts (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    id TEXT NOT NULL UNIQUE,
    task_id TEXT NOT NULL REFERENCES tasks(id),
    root TEXT NOT NULL,
    gate TEXT NOT NULL,
    subject_commit TEXT NOT NULL,
    subject_tree TEXT NOT NULL,
    verdict TEXT NOT NULL,
    evidence TEXT NOT NULL,
    started_at TEXT NOT NULL,
    ended_at TEXT NOT NULL,
    review TEXT NOT NULL DEFAULT ''
);

CREATE INDEX receipts_task ON receipts(task_id, seq);

CREATE TABLE goals (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    project_id TEXT NOT NULL REFERENCES projects(id),
    brief TEXT NOT NULL,
    root_bases TEXT NOT NULL,
    state TEXT NOT NULL,
    plan TEXT NOT NULL,
    problem TEXT NOT NULL,
    send_back TEXT NOT NULL,
    task_ids TEXT NOT NULL,
    landings TEXT NOT NULL,
    auto_checked INTEGER NOT NULL DEFAULT 0,
    auto_reason TEXT NOT NULL DEFAULT '',
    auto_checked_at TEXT NOT NULL DEFAULT '',
    held_until TEXT NOT NULL DEFAULT '',
    approved_by TEXT NOT NULL DEFAULT '',
    approval_note TEXT NOT NULL DEFAULT '',
    reply TEXT NOT NULL DEFAULT '',
    plan_asked INTEGER NOT NULL DEFAULT 0
);

-- War rooms.
CREATE TABLE rooms (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    state TEXT NOT NULL,
    conversed INTEGER NOT NULL DEFAULT 0,
    kind TEXT NOT NULL,
    task_id TEXT NOT NULL DEFAULT '',
    other_task_id TEXT NOT NULL DEFAULT '',
    goal_id TEXT NOT NULL DEFAULT '',
    project_id TEXT NOT NULL DEFAULT '',
    attempt INTEGER NOT NULL DEFAULT 0,
    parties TEXT NOT NULL,
    moderator TEXT NOT NULL,
    topic TEXT NOT NULL,
    facts TEXT NOT NULL DEFAULT '',
    said TEXT NOT NULL DEFAULT '[]',
    failed TEXT NOT NULL DEFAULT '{}',
    decision TEXT NOT NULL DEFAULT '',
    decision_rationale TEXT NOT NULL DEFAULT '',
    decided_by TEXT NOT NULL DEFAULT '',
    decided_at TEXT NOT NULL DEFAULT '',
    decision_replaces TEXT NOT NULL DEFAULT '',
    record_id TEXT NOT NULL DEFAULT '',
    ending TEXT NOT NULL DEFAULT '',
    closed_by TEXT NOT NULL DEFAULT '',
    opened_at TEXT NOT NULL,
    ended_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX rooms_task ON rooms(task_id);
CREATE INDEX rooms_goal ON rooms(goal_id);

-- Notes a persona proposed for the owner to accept.
CREATE TABLE note_proposals (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    persona_id TEXT NOT NULL,
    run_id TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    proposed_at TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('pending', 'accepted', 'rejected')),
    decided_at TEXT NOT NULL DEFAULT '',
    record_id TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT ''
);

CREATE INDEX note_proposals_state ON note_proposals(state, position);

-- Questions and plans a persona put to the owner.
CREATE TABLE asks (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('question', 'plan')),
    persona_id TEXT NOT NULL,
    run_id TEXT NOT NULL DEFAULT '',
    task_id TEXT NOT NULL DEFAULT '',
    goal_id TEXT NOT NULL DEFAULT '',
    room_id TEXT NOT NULL DEFAULT '',
    asked_in TEXT NOT NULL CHECK (asked_in IN ('conversation', 'task', 'research', 'planning', 'review', 'room')),
    body TEXT NOT NULL,
    why TEXT NOT NULL DEFAULT '',
    blocking INTEGER NOT NULL DEFAULT 0,
    decide_by TEXT NOT NULL DEFAULT '',
    asked_at TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('open', 'answered', 'dismissed', 'withdrawn')),
    answer TEXT NOT NULL DEFAULT '',
    answered_at TEXT NOT NULL DEFAULT '',
    delivery TEXT NOT NULL DEFAULT 'none' CHECK (delivery IN ('none', 'pending', 'delivered')),
    delivered_run_id TEXT NOT NULL DEFAULT '',
    delivered_route TEXT NOT NULL DEFAULT '',
    delivered_at TEXT NOT NULL DEFAULT '',
    to_role TEXT NOT NULL DEFAULT '',
    answered_by TEXT NOT NULL DEFAULT '',
    handed_to TEXT NOT NULL DEFAULT '',
    handed_run_id TEXT NOT NULL DEFAULT '',
    handed_at TEXT NOT NULL DEFAULT '',
    handed_position INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX asks_state ON asks(state, position);
CREATE INDEX asks_persona ON asks(persona_id, state);
CREATE INDEX asks_undelivered ON asks(position) WHERE delivery = 'pending';
CREATE INDEX asks_handed ON asks(handed_to, handed_position) WHERE handed_to <> '';

-- What a persona shared with the owner: the files are kept under the engine's shared folder, never in the database.
CREATE TABLE shares (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    persona_id TEXT NOT NULL,
    run_id TEXT NOT NULL DEFAULT '',
    task_id TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    files TEXT NOT NULL,
    created_at TEXT NOT NULL,
    removed_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX shares_persona ON shares(persona_id, position);
CREATE INDEX shares_task ON shares(task_id, position) WHERE task_id != '';

-- Guarded commands that wait for the owner's Allow or Deny.
CREATE TABLE confirmations (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    idem_key TEXT NOT NULL UNIQUE,
    command TEXT NOT NULL,
    payload TEXT NOT NULL,
    args_digest TEXT NOT NULL,
    text TEXT NOT NULL,
    persona_id TEXT NOT NULL DEFAULT '',
    approval_id TEXT NOT NULL DEFAULT '',
    requested_at TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('open', 'allowed', 'denied', 'closed')),
    decided_at TEXT NOT NULL DEFAULT '',
    outcome TEXT NOT NULL DEFAULT '' CHECK (outcome IN ('', 'ok', 'failed', 'closed')),
    reason TEXT NOT NULL DEFAULT '',
    finished_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX confirmations_state ON confirmations(state, position);

-- Further idempotency keys of a confirmation: a key whose request found the same request already open.
CREATE TABLE confirmation_keys (
    idem_key TEXT PRIMARY KEY,
    confirmation_id TEXT NOT NULL REFERENCES confirmations(id)
);

-- Whether the setup guide ended.
CREATE TABLE first_run (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    state TEXT NOT NULL CHECK (state IN ('finished', 'skipped'))
);

-- The owner's own figure on the Floor: a look as JSON, as on a persona, or '' for the plain look.
CREATE TABLE owner (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    look TEXT NOT NULL DEFAULT ''
);
