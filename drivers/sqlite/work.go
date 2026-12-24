package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func (s *Store) commitWork(ctx context.Context, what string, write func(*sql.Tx) (bool, error), events []domain.Event) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: %s: begin: %w", what, err)
	}
	defer tx.Rollback()
	changed, err := write(tx)
	if err != nil || !changed {
		return err
	}
	entries, err := appendEvents(ctx, tx, events)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: %s: commit: %w", what, err)
	}
	s.subs.publish(entries)
	return nil
}

func (s *Store) commitWorkLate(ctx context.Context, what string, write func(*sql.Tx) (bool, []domain.Event, error)) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: %s: begin: %w", what, err)
	}
	defer tx.Rollback()
	changed, events, err := write(tx)
	if err != nil || !changed {
		return err
	}
	entries, err := appendEvents(ctx, tx, events)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: %s: commit: %w", what, err)
	}
	s.subs.publish(entries)
	return nil
}

func exists(ctx context.Context, tx *sql.Tx, table, id string) (bool, error) {
	var found int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE id = ?`, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) SaveProject(ctx context.Context, p domain.Project, events ...domain.Event) error {
	return s.commitWork(ctx, "save project", func(tx *sql.Tx) (bool, error) {
		existed, err := exists(ctx, tx, "projects", p.ID().String())
		if err != nil {
			return false, wrap("save project: find it", err)
		}
		return true, upsertProject(ctx, tx, p, !existed)
	}, events)
}

func upsertProject(ctx context.Context, tx *sql.Tx, p domain.Project, writeRoots bool) error {
	auto := p.AutoApproval().Input()
	kinds, err := json.Marshal(auto.Kinds)
	if err != nil {
		return wrap("save project: encode the kinds", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO projects(id, position, name, auto_on, auto_max_items, auto_max_size, auto_kinds, auto_hold_seconds)
		VALUES(?, (SELECT COALESCE(MAX(position), 0) + 1 FROM projects), ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name,
			auto_on = excluded.auto_on, auto_max_items = excluded.auto_max_items, auto_max_size = excluded.auto_max_size, auto_kinds = excluded.auto_kinds,
			auto_hold_seconds = excluded.auto_hold_seconds`,
		p.ID().String(), p.Name().String(), auto.On, auto.MaxItems, auto.MaxSize, string(kinds), auto.HoldSeconds)
	if err != nil || !writeRoots {
		return wrap("save project", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_roots WHERE project_id = ?`, p.ID().String()); err != nil {
		return wrap("save project: clear the roots", err)
	}
	for i, r := range p.Roots() {
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_roots(project_id, root_id, position, kind, path, branch) VALUES(?, ?, ?, ?, ?, ?)`,
			p.ID().String(), r.ID().String(), i, string(r.Kind()), r.Repository().String(), r.Branch().String()); err != nil {
			return wrap("save project: write a root", err)
		}
	}
	return nil
}

func (s *Store) UpdateProject(ctx context.Context, id domain.ProjectID, change func(domain.Project) (domain.Project, []domain.Event, error)) (domain.Project, error) {
	return s.updateProject(ctx, id, false, func(p domain.Project, _ task.ProjectWork) (domain.Project, []domain.Event, error) { return change(p) })
}

func (s *Store) UpdateProjectWithWork(ctx context.Context, id domain.ProjectID, change func(domain.Project, task.ProjectWork) (domain.Project, []domain.Event, error)) (domain.Project, error) {
	return s.updateProject(ctx, id, true, change)
}

func projectWork(ctx context.Context, tx *sql.Tx, id domain.ProjectID) (task.ProjectWork, error) {
	tasks, err := queryTasks(ctx, tx, `WHERE project_id = ?`, id.String())
	if err != nil {
		return task.ProjectWork{}, err
	}
	goals, err := queryGoals(ctx, tx, `WHERE project_id = ?`, id.String())
	return task.ProjectWork{Tasks: tasks, Goals: goals}, err
}

func (s *Store) updateProject(ctx context.Context, id domain.ProjectID, withWork bool, change func(domain.Project, task.ProjectWork) (domain.Project, []domain.Event, error)) (domain.Project, error) {
	var result domain.Project
	err := s.commitWorkLate(ctx, "update project", func(tx *sql.Tx) (bool, []domain.Event, error) {
		projects, err := queryProjects(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(projects) == 0 {
			return false, nil, domain.NotFound("project", id)
		}
		var work task.ProjectWork
		if withWork {
			if work, err = projectWork(ctx, tx, id); err != nil {
				return false, nil, err
			}
		}
		next, produced, err := change(projects[0], work)
		if err != nil {
			result = projects[0]
			return false, nil, err
		}
		result = next
		return true, produced, upsertProject(ctx, tx, next, true)
	})
	return result, err
}

func (s *Store) GetProject(ctx context.Context, id domain.ProjectID) (domain.Project, error) {
	projects, err := queryProjects(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Project{}, err
	}
	if len(projects) == 0 {
		return domain.Project{}, domain.NotFound("project", id)
	}
	return projects[0], nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type projectRow struct {
	id, name            string
	autoOn              bool
	autoItems, autoHold int
	autoSize, autoKinds string
}

func queryProjects(ctx context.Context, q querier, where string, args ...any) ([]domain.Project, error) {
	roots, err := queryRoots(ctx, q, where, args...)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT id, name, auto_on, auto_max_items, auto_max_size, auto_kinds, auto_hold_seconds FROM projects `+where+` ORDER BY position`, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query projects: %w", err)
	}
	defer rows.Close()
	var out []domain.Project
	for rows.Next() {
		var row projectRow
		if err := rows.Scan(&row.id, &row.name, &row.autoOn, &row.autoItems, &row.autoSize, &row.autoKinds, &row.autoHold); err != nil {
			return nil, fmt.Errorf("sqlite: scan project: %w", err)
		}
		p, err := row.restore(roots[row.id])
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode project %q: %w", row.id, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func queryRoots(ctx context.Context, q querier, where string, args ...any) (map[string][]domain.RootSnapshot, error) {
	rows, err := q.QueryContext(ctx, `SELECT project_id, root_id, kind, path, branch FROM project_roots WHERE project_id IN (SELECT id FROM projects `+where+`) ORDER BY project_id, position`, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query project roots: %w", err)
	}
	defer rows.Close()
	out := map[string][]domain.RootSnapshot{}
	for rows.Next() {
		var project, id, kind, path, branch string
		if err := rows.Scan(&project, &id, &kind, &path, &branch); err != nil {
			return nil, fmt.Errorf("sqlite: scan project root: %w", err)
		}
		root, err := restoreRoot(id, kind, path, branch)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode root %q of project %q: %w", id, project, err)
		}
		out[project] = append(out[project], root)
	}
	return out, rows.Err()
}

func restoreRoot(id, kind, path, branch string) (domain.RootSnapshot, error) {
	var r domain.RootSnapshot
	var err error
	if r.ID, err = domain.ParseRootID(id); err != nil {
		return r, err
	}
	if r.Kind, err = domain.ParseRootKind(kind); err != nil {
		return r, err
	}
	if r.Repository, err = domain.ParseRepository(path); err != nil {
		return r, err
	}
	if r.Kind == domain.RootRepository {
		if r.Branch, err = domain.ParseBranch(branch); err != nil {
			return r, err
		}
	}
	return r, nil
}

func (r projectRow) restore(roots []domain.RootSnapshot) (domain.Project, error) {
	if len(roots) == 0 {
		return domain.Project{}, errors.New("it has no root")
	}
	s := domain.ProjectSnapshot{Roots: roots}
	var err error
	if s.ID, err = domain.ParseProjectID(r.id); err != nil {
		return domain.Project{}, err
	}
	if s.Name, err = domain.ParseName(r.name); err != nil {
		return domain.Project{}, err
	}
	var kinds []string
	if err := json.Unmarshal([]byte(r.autoKinds), &kinds); err != nil {
		return domain.Project{}, err
	}
	if s.AutoApproval, err = domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: r.autoOn, MaxItems: r.autoItems, MaxSize: r.autoSize, Kinds: kinds, HoldSeconds: r.autoHold}); err != nil {
		return domain.Project{}, err
	}
	return domain.RestoreProject(s), nil
}

func wrap(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("sqlite: %s: %w", what, err)
}

func (s *Store) SaveTask(ctx context.Context, t domain.Task, events ...domain.Event) error {
	return s.commitWork(ctx, "save task", func(tx *sql.Tx) (bool, error) {
		ok, err := exists(ctx, tx, "projects", t.ProjectID().String())
		if err != nil {
			return false, wrap("save task: find project", err)
		}
		if !ok {
			return false, domain.NotFound("project", t.ProjectID())
		}
		if t.InGoal() {
			known, err := exists(ctx, tx, "goals", t.GoalID().String())
			if err != nil {
				return false, wrap("save task: find goal", err)
			}
			if !known {
				return false, domain.NotFound("goal", t.GoalID())
			}
		}
		return true, upsertTask(ctx, tx, t)
	}, events)
}

func upsertTask(ctx context.Context, tx *sql.Tx, t domain.Task) error {
	snap := t.Snapshot()
	contract, err := json.Marshal(contractRecordPayload(snap.Contract))
	if err != nil {
		return wrap("save task: encode contract", err)
	}
	checklist, err := json.Marshal(checklistPayloads(snap.Checklist))
	if err != nil {
		return wrap("save task: encode checklist", err)
	}
	deps, err := json.Marshal(taskIDStrings(snap.Deps))
	if err != nil {
		return wrap("save task: encode dependencies", err)
	}
	bases, err := json.Marshal(rootCommitPayloads(snap.Pin.Bases()))
	if err != nil {
		return wrap("save task: encode bases", err)
	}
	delivery, err := json.Marshal(rootSubjectPayloads(snap.Delivery.Roots()))
	if err != nil {
		return wrap("save task: encode delivery", err)
	}
	landings, err := json.Marshal(rootLandingPayloads(snap.Landings))
	if err != nil {
		return wrap("save task: encode landings", err)
	}
	review, err := reviewColumn(snap.Review)
	if err != nil {
		return wrap("save task: encode review", err)
	}
	comments, err := ownerAskColumn(snap.Ask)
	if err != nil {
		return wrap("save task: encode the owner's comments", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO tasks(id, position, project_id, contract, state, persona_id, run_id, attempts, bases, blocker,
			delivery, checklist, frozen, landings,
			goal_id, deps, role, size, priority, merge_report, stalled, kind, record, work_type, owner, review, owner_comments)
		VALUES(?, (SELECT COALESCE(MAX(position), 0) + 1 FROM tasks), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET contract = excluded.contract, state = excluded.state, persona_id = excluded.persona_id, run_id = excluded.run_id,
			attempts = excluded.attempts, bases = excluded.bases, blocker = excluded.blocker,
			delivery = excluded.delivery, checklist = excluded.checklist, frozen = excluded.frozen,
			landings = excluded.landings,
			goal_id = excluded.goal_id, deps = excluded.deps, role = excluded.role, size = excluded.size, priority = excluded.priority,
			merge_report = excluded.merge_report, stalled = excluded.stalled, kind = excluded.kind, record = excluded.record,
			work_type = excluded.work_type, owner = excluded.owner, review = excluded.review, owner_comments = excluded.owner_comments`,
		snap.ID.String(), snap.ProjectID.String(), string(contract), string(snap.State), snap.Persona.String(), snap.Run.String(), snap.Attempts,
		string(bases), snap.Blocker, string(delivery), string(checklist),
		snap.Frozen, string(landings),
		snap.Goal.String(), string(deps), string(snap.Role), string(snap.Size), snap.Priority, snap.Merge, snap.Stalled, string(snap.Kind), snap.Record.String(), string(snap.WorkType), snap.Owner.String(), review, comments)
	return wrap("save task", err)
}

func (s *Store) UpdateTask(ctx context.Context, id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) (domain.Task, error) {
	var result domain.Task
	err := s.commitWorkLate(ctx, "update task", func(tx *sql.Tx) (bool, []domain.Event, error) {
		tasks, err := queryTasks(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(tasks) == 0 {
			return false, nil, domain.NotFound("task", id)
		}
		next, produced, err := change(tasks[0])
		if err != nil {
			result = tasks[0]
			return false, nil, err
		}
		result = next
		return true, produced, upsertTask(ctx, tx, next)
	})
	return result, err
}

func (s *Store) GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error) {
	tasks, err := queryTasks(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Task{}, err
	}
	if len(tasks) == 0 {
		return domain.Task{}, domain.NotFound("task", id)
	}
	return tasks[0], nil
}

func (s *Store) Board(ctx context.Context) (task.Snapshot, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return task.Snapshot{}, fmt.Errorf("sqlite: board: begin: %w", err)
	}
	defer tx.Rollback()
	projects, err := queryProjects(ctx, tx, ``)
	if err != nil {
		return task.Snapshot{}, err
	}
	tasks, err := queryTasks(ctx, tx, ``)
	if err != nil {
		return task.Snapshot{}, err
	}
	goals, err := queryGoals(ctx, tx, ``)
	if err != nil {
		return task.Snapshot{}, err
	}
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return task.Snapshot{}, fmt.Errorf("sqlite: board: read sequence: %w", err)
	}
	since, err := queryStateSince[domain.TaskID](ctx, tx, "tasks")
	if err != nil {
		return task.Snapshot{}, err
	}
	goalSince, err := queryStateSince[domain.GoalID](ctx, tx, "goals")
	if err != nil {
		return task.Snapshot{}, err
	}
	return task.Snapshot{AsOf: asOf, Projects: projects, Tasks: tasks, Goals: goals, StateSince: since, GoalSince: goalSince}, nil
}

func queryStateSince[ID ~string](ctx context.Context, q querier, table string) (map[ID]time.Time, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, state_since FROM `+table+` WHERE state_since <> ''`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query %s state times: %w", table, err)
	}
	defer rows.Close()
	since := map[ID]time.Time{}
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, fmt.Errorf("sqlite: scan %s state time: %w", table, err)
		}
		parsed, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode %s %q state time: %w", table, id, err)
		}
		since[ID(id)] = parsed
	}
	return since, rows.Err()
}

func queryTasks(ctx context.Context, q querier, where string, args ...any) ([]domain.Task, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, project_id, contract, state, persona_id, run_id, attempts, bases, blocker,
			delivery, checklist, frozen, landings,
			goal_id, deps, role, size, priority, merge_report, stalled, kind, record, work_type, owner, review, owner_comments
		FROM tasks `+where+` ORDER BY position`, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query tasks: %w", err)
	}
	defer rows.Close()
	var out []domain.Task
	for rows.Next() {
		var row taskRow
		if err := rows.Scan(&row.id, &row.project, &row.contract, &row.state, &row.persona, &row.run, &row.attempts, &row.bases, &row.blocker,
			&row.delivery, &row.checklist, &row.frozen, &row.landings,
			&row.goal, &row.deps, &row.role, &row.size, &row.priority, &row.merge, &row.stalled, &row.kind, &row.record, &row.workType, &row.owner, &row.review, &row.ownerComments); err != nil {
			return nil, fmt.Errorf("sqlite: scan task: %w", err)
		}
		t, err := row.restore()
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode task %q: %w", row.id, err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) TaskHistory(ctx context.Context, id domain.TaskID, after uint64, limit int) ([]feed.Entry, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.readers.QueryContext(ctx,
		`SELECT seq, type, v, at, payload FROM events WHERE task_id = ? AND seq > ? ORDER BY seq LIMIT ?`, id.String(), after, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlite: task history: query: %w", err)
	}
	defer rows.Close()
	entries, err := scanEntries(rows)
	if err != nil {
		return nil, fmt.Errorf("sqlite: task history: %w", err)
	}
	return entries, nil
}

func (s *Store) SaveReceipt(ctx context.Context, r domain.Receipt, events ...domain.Event) error {
	return s.commitWork(ctx, "save receipt", func(tx *sql.Tx) (bool, error) {
		ok, err := exists(ctx, tx, "tasks", r.Task().String())
		if err != nil {
			return false, wrap("save receipt: find task", err)
		}
		if !ok {
			return false, domain.NotFound("task", r.Task())
		}
		evidence, err := json.Marshal(evidencePayloads(r.Evidence()))
		if err != nil {
			return false, wrap("save receipt: encode evidence", err)
		}
		review, err := encodeReview(r.Review())
		if err != nil {
			return false, wrap("save receipt: encode review", err)
		}
		result, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO receipts(id, task_id, root, gate, subject_commit, subject_tree, verdict, evidence, started_at, ended_at, review)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.ID(), r.Task().String(), r.Root().String(), r.Gate().String(), r.Subject().Commit().String(), r.Subject().Tree().String(),
			string(r.Verdict()), string(evidence), formatTime(r.StartedAt()), formatTime(r.EndedAt()), review)
		if err != nil {
			return false, wrap("save receipt", err)
		}
		added, err := result.RowsAffected()
		return added > 0, wrap("save receipt: count", err)
	}, events)
}

func (s *Store) Receipts(ctx context.Context, id domain.TaskID) ([]domain.Receipt, error) {
	rows, err := s.readers.QueryContext(ctx, `
		SELECT root, gate, subject_commit, subject_tree, verdict, evidence, started_at, ended_at, review
		FROM receipts WHERE task_id = ? ORDER BY seq`, id.String())
	if err != nil {
		return nil, fmt.Errorf("sqlite: receipts: query: %w", err)
	}
	defer rows.Close()
	var out []domain.Receipt
	for rows.Next() {
		var row receiptRow
		if err := rows.Scan(&row.root, &row.gate, &row.commit, &row.tree, &row.verdict, &row.evidence, &row.started, &row.ended, &row.review); err != nil {
			return nil, fmt.Errorf("sqlite: scan receipt: %w", err)
		}
		r, err := row.restore(id)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode receipt of task %s: %w", id, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
