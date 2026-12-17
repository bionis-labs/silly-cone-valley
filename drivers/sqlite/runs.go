package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (s *Store) SaveRun(ctx context.Context, r domain.Run, events ...domain.Event) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	entries, err := s.commitRun(ctx, r, events)
	if err != nil {
		return err
	}
	s.subs.publish(entries)
	return nil
}

func (s *Store) commitRun(ctx context.Context, r domain.Run, events []domain.Event) ([]feed.Entry, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("sqlite: save run: begin: %w", err)
	}
	defer tx.Rollback()
	snapshot := r.Snapshot()
	if err := upsertRun(ctx, tx, snapshot); err != nil {
		return nil, err
	}
	if err := replaceApprovals(ctx, tx, snapshot); err != nil {
		return nil, err
	}
	entries, err := appendEvents(ctx, tx, events)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("sqlite: save run: commit: %w", err)
	}
	return entries, nil
}

const (
	nextRunPosition    = `SELECT COALESCE(MAX(position), 0) + 1 FROM runs`
	liveRunsWhere      = `WHERE state <> 'ended'`
	oneRunWhere        = `WHERE id = ?`
	runOfApprovalWhere = `WHERE id = (SELECT run_id FROM approvals WHERE id = ?)`
	workspaceWhere     = `WHERE workspace = ?`
	pageWhere          = `WHERE position < ?`
	personaPageWhere   = `WHERE persona_id = ? AND position < ?`
	pageTail           = ` ORDER BY position DESC LIMIT ?`
	allTail            = ` ORDER BY position`
)

func runsQuery(tail string) string {
	return `SELECT position, id, persona_id, workspace, model, window, confined, session, resumes, detached, state, turn_running, turns, ended_as, started_at, ended_at FROM runs ` + tail
}

func approvalsQuery(tail string) string {
	return `
		SELECT run_id, id, tool_use_id, tool, input, hash, tier, cause, rules, keeps, state, decision, keep, note, reason, opened_at, expires_at, closed_at
		FROM approvals WHERE run_id IN (SELECT id FROM runs ` + tail + `) ORDER BY run_id, idx`
}

func upsertRun(ctx context.Context, tx *sql.Tx, r domain.RunSnapshot) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO runs(id, position, persona_id, workspace, model, window, confined, session, resumes, detached, state, turn_running, turns, ended_as, started_at, ended_at)
		VALUES(?, (`+nextRunPosition+`), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET state = excluded.state, turn_running = excluded.turn_running, turns = excluded.turns, ended_as = excluded.ended_as, ended_at = excluded.ended_at`,
		r.ID.String(), r.PersonaID.String(), r.Workspace.String(), r.Model.String(), r.Window, r.Confined, r.Session.String(), r.Resumes, r.Detached, string(r.State), r.TurnRunning, r.Turns, string(r.EndedAs), formatTime(r.StartedAt), formatTime(r.EndedAt))
	if err != nil {
		return fmt.Errorf("sqlite: save run: upsert: %w", err)
	}
	return nil
}

func replaceApprovals(ctx context.Context, tx *sql.Tx, r domain.RunSnapshot) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM approvals WHERE run_id = ?`, r.ID.String()); err != nil {
		return fmt.Errorf("sqlite: save run: clear approvals: %w", err)
	}
	for i, a := range r.Approvals {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO approvals(run_id, idx, id, tool_use_id, tool, input, hash, tier, cause, rules, keeps, state, decision, keep, note, reason, opened_at, expires_at, closed_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.ID.String(), i, a.ID.String(), a.ToolUseID, a.Tool, a.Input, a.Hash, a.Tier.String(), string(a.Cause), strings.Join(a.Rules, "\n"), joinKeeps(a.Keeps),
			string(a.State), string(a.Decision), string(a.Keep), a.Note, string(a.Reason), formatTime(a.OpenedAt), formatTime(a.ExpiresAt), formatTime(a.ClosedAt))
		if err != nil {
			return fmt.Errorf("sqlite: save run: insert approval %s: %w", a.ID, err)
		}
	}
	return nil
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t.UTC(), err
}

func (s *Store) GetRun(ctx context.Context, id domain.RunID) (domain.Run, error) {
	runs, _, err := s.readRuns(ctx, oneRunWhere, id.String())
	if err != nil {
		return domain.Run{}, err
	}
	if len(runs) == 0 {
		return domain.Run{}, domain.NotFound("run", id)
	}
	return runs[0], nil
}

func (s *Store) RunOfApproval(ctx context.Context, id domain.ApprovalID) (domain.Run, error) {
	runs, _, err := s.readRuns(ctx, runOfApprovalWhere, id.String())
	if err != nil {
		return domain.Run{}, err
	}
	if len(runs) == 0 {
		return domain.Run{}, domain.NotFound("approval", id)
	}
	return runs[0], nil
}

func (s *Store) RunsIn(ctx context.Context, workspace domain.Workspace) ([]domain.Run, error) {
	runs, _, err := s.readRuns(ctx, workspaceWhere, workspace.String())
	return runs, err
}

func (s *Store) Runs(ctx context.Context) (run.RunsSnapshot, error) {
	return s.snapshotOf(ctx, ``)
}

func (s *Store) LiveRuns(ctx context.Context) (run.RunsSnapshot, error) {
	return s.snapshotOf(ctx, liveRunsWhere)
}

func (s *Store) RunsBefore(ctx context.Context, persona domain.PersonaID, cursor uint64, limit int) (run.RunsPage, error) {
	if limit <= 0 {
		return run.RunsPage{}, nil
	}
	if cursor == 0 {
		cursor = math.MaxInt64
	}
	where, args := pageWhere, []any{cursor}
	if persona != "" {
		where, args = personaPageWhere, []any{persona.String(), cursor}
	}
	rows, _, err := s.readRunRows(ctx, where+pageTail, append(args, limit+1)...)
	if err != nil {
		return run.RunsPage{}, err
	}
	page := run.RunsPage{}
	for _, row := range rows[:min(len(rows), limit)] {
		page.Runs = append(page.Runs, row.run)
	}
	if len(rows) > limit {
		page.Next = rows[limit-1].position
	}
	return page, nil
}

const runsTouchedQuery = `SELECT run_id FROM events WHERE seq > ? AND run_id IS NOT NULL ORDER BY seq`

func (s *Store) RunsTouchedAfter(ctx context.Context, after uint64) (run.RunsTouched, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return run.RunsTouched{}, fmt.Errorf("sqlite: runs touched: begin: %w", err)
	}
	defer tx.Rollback()
	var touched run.RunsTouched
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&touched.AsOf); err != nil {
		return run.RunsTouched{}, fmt.Errorf("sqlite: runs touched: as of: %w", err)
	}
	rows, err := tx.QueryContext(ctx, runsTouchedQuery, after)
	if err != nil {
		return run.RunsTouched{}, fmt.Errorf("sqlite: runs touched: query: %w", err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return run.RunsTouched{}, fmt.Errorf("sqlite: runs touched: scan: %w", err)
		}
		if !seen[id] {
			seen[id] = true
			touched.Runs = append(touched.Runs, domain.RunID(id))
		}
	}
	if err := rows.Err(); err != nil {
		return run.RunsTouched{}, fmt.Errorf("sqlite: runs touched: rows: %w", err)
	}
	return touched, nil
}

func (s *Store) snapshotOf(ctx context.Context, where string, args ...any) (run.RunsSnapshot, error) {
	runs, asOf, err := s.readRuns(ctx, where, args...)
	if err != nil {
		return run.RunsSnapshot{}, err
	}
	return run.RunsSnapshot{AsOf: asOf, Runs: runs}, nil
}

func (s *Store) readRuns(ctx context.Context, where string, args ...any) ([]domain.Run, uint64, error) {
	rows, asOf, err := s.readRunRows(ctx, where+allTail, args...)
	if err != nil {
		return nil, 0, err
	}
	runs := make([]domain.Run, len(rows))
	for i, row := range rows {
		runs[i] = row.run
	}
	return runs, asOf, nil
}

func (s *Store) RunHistory(ctx context.Context, id domain.RunID, after uint64, limit int) ([]feed.Entry, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.readers.QueryContext(ctx,
		`SELECT seq, type, v, at, payload FROM events WHERE run_id = ? AND seq > ? ORDER BY seq LIMIT ?`, id.String(), after, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlite: run history: query: %w", err)
	}
	defer rows.Close()
	entries, err := scanEntries(rows)
	if err != nil {
		return nil, fmt.Errorf("sqlite: run history: %w", err)
	}
	return entries, nil
}

type runRow struct {
	position uint64
	run      domain.Run
}

func (s *Store) readRunRows(ctx context.Context, tail string, args ...any) ([]runRow, uint64, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("sqlite: read runs: begin: %w", err)
	}
	defer tx.Rollback()
	snapshots, positions, err := queryRuns(ctx, tx, tail, args)
	if err != nil {
		return nil, 0, err
	}
	approvals, err := queryApprovalsOf(ctx, tx, tail, args)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]runRow, 0, len(snapshots))
	for i, snap := range snapshots {
		snap.Approvals = approvals[snap.ID]
		restored, err := domain.RestoreRun(snap)
		if err != nil {
			return nil, 0, fmt.Errorf("sqlite: restore run %s: %w", snap.ID, err)
		}
		rows = append(rows, runRow{position: positions[i], run: restored})
	}
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return nil, 0, fmt.Errorf("sqlite: read runs: read sequence: %w", err)
	}
	return rows, asOf, nil
}

func queryRuns(ctx context.Context, tx *sql.Tx, tail string, args []any) ([]domain.RunSnapshot, []uint64, error) {
	rows, err := tx.QueryContext(ctx, runsQuery(tail), args...)
	if err != nil {
		return nil, nil, fmt.Errorf("sqlite: query runs: %w", err)
	}
	defer rows.Close()
	var out []domain.RunSnapshot
	var positions []uint64
	for rows.Next() {
		var position uint64
		var id, persona, workspace, model, session, state, endedAs, startedAt, endedAt string
		var snap domain.RunSnapshot
		if err := rows.Scan(&position, &id, &persona, &workspace, &model, &snap.Window, &snap.Confined, &session, &snap.Resumes, &snap.Detached, &state, &snap.TurnRunning, &snap.Turns, &endedAs, &startedAt, &endedAt); err != nil {
			return nil, nil, fmt.Errorf("sqlite: scan run: %w", err)
		}
		if err := parseRunParts(&snap, id, persona, workspace, model); err != nil {
			return nil, nil, fmt.Errorf("sqlite: decode run %q: %w", id, err)
		}
		snap.Session, snap.State, snap.EndedAs = domain.SessionID(session), domain.RunState(state), domain.Outcome(endedAs)
		var timeErr error
		if snap.StartedAt, timeErr = parseTime(startedAt); timeErr != nil {
			return nil, nil, fmt.Errorf("sqlite: decode run %q: started_at: %w", id, timeErr)
		}
		if snap.EndedAt, timeErr = parseTime(endedAt); timeErr != nil {
			return nil, nil, fmt.Errorf("sqlite: decode run %q: ended_at: %w", id, timeErr)
		}
		out = append(out, snap)
		positions = append(positions, position)
	}
	return out, positions, rows.Err()
}

func parseRunParts(snap *domain.RunSnapshot, id, persona, workspace, model string) error {
	var err error
	if snap.ID, err = domain.ParseRunID(id); err != nil {
		return err
	}
	if snap.PersonaID, err = domain.ParsePersonaID(persona); err != nil {
		return err
	}
	if snap.Workspace, err = domain.ParseWorkspace(workspace); err != nil {
		return err
	}
	snap.Model, err = domain.ParseModel(model)
	return err
}

func queryApprovalsOf(ctx context.Context, tx *sql.Tx, tail string, args []any) (map[domain.RunID][]domain.ApprovalSnapshot, error) {
	rows, err := tx.QueryContext(ctx, approvalsQuery(tail), args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query approvals: %w", err)
	}
	defer rows.Close()
	out := map[domain.RunID][]domain.ApprovalSnapshot{}
	for rows.Next() {
		var owner string
		a, err := scanApproval(rows, &owner)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode approval of run %s: %w", owner, err)
		}
		runID := domain.RunID(owner)
		out[runID] = append(out[runID], a)
	}
	return out, rows.Err()
}

func scanApproval(rows *sql.Rows, owner *string) (domain.ApprovalSnapshot, error) {
	var a domain.ApprovalSnapshot
	var id, tier, cause, rules, keeps, state, decision, keep, reason, opened, expires, closed string
	if err := rows.Scan(owner, &id, &a.ToolUseID, &a.Tool, &a.Input, &a.Hash, &tier, &cause, &rules, &keeps, &state, &decision, &keep, &a.Note, &reason, &opened, &expires, &closed); err != nil {
		return a, err
	}
	var err error
	if a.ID, err = domain.ParseApprovalID(id); err != nil {
		return a, err
	}
	if a.Tier, err = domain.ParseTier(tier); err != nil {
		return a, err
	}
	if a.Cause, err = domain.ParseApprovalCause(cause); err != nil {
		return a, err
	}
	a.Rules, a.Keeps, a.Keep = splitRules(rules), knownKeeps(strings.Split(keeps, ",")), knownKeep(keep)
	a.State, a.Decision, a.Reason = domain.ApprovalState(state), domain.ApprovalDecision(decision), domain.CloseReason(reason)
	for target, text := range map[*time.Time]string{&a.OpenedAt: opened, &a.ExpiresAt: expires, &a.ClosedAt: closed} {
		if *target, err = parseTime(text); err != nil {
			return a, err
		}
	}
	return a, nil
}
