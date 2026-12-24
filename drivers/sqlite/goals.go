package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func (s *Store) SaveGoal(ctx context.Context, g domain.Goal, events ...domain.Event) error {
	return s.commitWork(ctx, "save goal", func(tx *sql.Tx) (bool, error) {
		ok, err := exists(ctx, tx, "projects", g.ProjectID().String())
		if err != nil {
			return false, wrap("save goal: find project", err)
		}
		if !ok {
			return false, domain.NotFound("project", g.ProjectID())
		}
		return true, upsertGoal(ctx, tx, g)
	}, events)
}

func upsertGoal(ctx context.Context, tx *sql.Tx, g domain.Goal) error {
	snap := g.Snapshot()
	plan, err := json.Marshal(planPayloadOf(snap.Plan))
	if err != nil {
		return wrap("save goal: encode plan", err)
	}
	tasks, err := json.Marshal(taskIDStrings(snap.Tasks))
	if err != nil {
		return wrap("save goal: encode tasks", err)
	}
	bases, err := json.Marshal(rootCommitPayloads(snap.RootBases))
	if err != nil {
		return wrap("save goal: encode root bases", err)
	}
	landings, err := json.Marshal(rootLandingPayloads(snap.Landings))
	if err != nil {
		return wrap("save goal: encode landings", err)
	}
	amendment, err := encodeAmendment(snap.Amendment)
	if err != nil {
		return wrap("save goal: encode amendment", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO goals(id, position, project_id, brief, root_bases, state, plan, problem, send_back, task_ids,
			landings, auto_checked, auto_reason, auto_checked_at, held_until, approved_by, approval_note, reply, plan_asked, branch, pull_address, pull_branch, pull_root, amendment, check_logs, issue, schedule_id)
		VALUES(?, (SELECT COALESCE(MAX(position), 0) + 1 FROM goals), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET project_id = excluded.project_id, brief = excluded.brief, root_bases = excluded.root_bases,
			state = excluded.state, plan = excluded.plan, problem = excluded.problem, send_back = excluded.send_back, task_ids = excluded.task_ids,
			landings = excluded.landings,
			auto_checked = excluded.auto_checked, auto_reason = excluded.auto_reason, auto_checked_at = excluded.auto_checked_at, held_until = excluded.held_until,
			approved_by = excluded.approved_by, approval_note = excluded.approval_note, reply = excluded.reply, plan_asked = excluded.plan_asked, branch = excluded.branch,
			pull_address = excluded.pull_address, pull_branch = excluded.pull_branch, pull_root = excluded.pull_root, amendment = excluded.amendment, check_logs = excluded.check_logs, issue = excluded.issue, schedule_id = excluded.schedule_id`,
		snap.ID.String(), snap.ProjectID.String(), snap.Brief, string(bases), string(snap.State), string(plan), snap.Problem, snap.Note, string(tasks),
		string(landings),
		snap.AutoChecked, snap.AutoReason, timeText(snap.AutoCheckAt), timeText(snap.HeldUntil), string(snap.ApprovedBy), snap.ApprovalNote, snap.Reply, snap.PlanAsked, snap.Branch, snap.PullAddress, snap.PullBranch, snap.PullRoot.String(), amendment, string(snap.CheckLogs), snap.Issue, snap.Schedule.String())
	return wrap("save goal", err)
}

func (s *Store) GetGoal(ctx context.Context, id domain.GoalID) (domain.Goal, error) {
	goals, err := queryGoals(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Goal{}, err
	}
	if len(goals) == 0 {
		return domain.Goal{}, domain.NotFound("goal", id)
	}
	return goals[0], nil
}

func (s *Store) UpdateGoal(ctx context.Context, id domain.GoalID, change func(domain.Goal) (domain.Goal, []domain.Event, error)) (domain.Goal, error) {
	var result domain.Goal
	err := s.commitWorkLate(ctx, "update goal", func(tx *sql.Tx) (bool, []domain.Event, error) {
		goals, err := queryGoals(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(goals) == 0 {
			return false, nil, domain.NotFound("goal", id)
		}
		next, produced, err := change(goals[0])
		if err != nil {
			result = goals[0]
			return false, nil, err
		}
		result = next
		return true, produced, upsertGoal(ctx, tx, next)
	})
	return result, err
}

func queryGoals(ctx context.Context, q querier, where string, args ...any) ([]domain.Goal, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, project_id, brief, root_bases, state, plan, problem, send_back, task_ids, landings,
			auto_checked, auto_reason, auto_checked_at, held_until, approved_by, approval_note, reply, plan_asked, branch,
			pull_address, pull_branch, pull_root, amendment, check_logs, issue, schedule_id
		FROM goals `+where+` ORDER BY position`, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query goals: %w", err)
	}
	defer rows.Close()
	var out []domain.Goal
	for rows.Next() {
		var row goalRow
		if err := rows.Scan(&row.id, &row.project, &row.brief, &row.rootBases, &row.state, &row.plan, &row.problem, &row.note, &row.tasks,
			&row.landings, &row.autoChecked, &row.autoReason, &row.autoCheckedAt, &row.heldUntil, &row.approvedBy, &row.approvalNote, &row.reply, &row.planAsked, &row.branch, &row.pullAddress, &row.pullBranch, &row.pullRoot, &row.amendment, &row.checkLogs, &row.issue, &row.schedule); err != nil {
			return nil, fmt.Errorf("sqlite: scan goal: %w", err)
		}
		g, err := row.restore()
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode goal %q: %w", row.id, err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) GoalHistory(ctx context.Context, id domain.GoalID, after uint64, limit int) ([]feed.Entry, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.readers.QueryContext(ctx,
		`SELECT seq, type, v, at, payload FROM events WHERE goal_id = ? AND seq > ? ORDER BY seq LIMIT ?`, id.String(), after, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlite: goal history: query: %w", err)
	}
	defer rows.Close()
	entries, err := scanEntries(rows)
	if err != nil {
		return nil, fmt.Errorf("sqlite: goal history: %w", err)
	}
	return entries, nil
}
