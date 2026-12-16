package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

const (
	oldGoalID    = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	oldTaskID    = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	oldProjectID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	oldContract  = `{"title":"Add /version","objective":"Serve it.","criteria":["it works"],"constraints":[],"scope":[]}`
	oldPlan      = `{"rationale":"one step","items":[{"key":"api","contract":` + oldContract + `,"role":"builder","size":"S","depends_on":[]}]}`
)

func codeTaskRows(t *testing.T, path string) {
	t.Helper()
	_, err := emptyDatabase(t, path).ExecContext(t.Context(), `
		INSERT INTO projects(id, position, name) VALUES ('`+oldProjectID+`', 1, 'Silly-Cone Valley');
		INSERT INTO project_roots(project_id, root_id, position, kind, path, branch) VALUES ('`+oldProjectID+`', 'repo', 0, 'repository', '/data/repo', 'main');
		INSERT INTO goals(id, position, project_id, brief, root_bases, state, plan, problem, send_back, task_ids, landings)
		VALUES ('`+oldGoalID+`', 1, '`+oldProjectID+`', 'Add a /version endpoint.', '[{"root":"repo","commit":"a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"}]', 'running', '`+oldPlan+`', '', '', '["`+oldTaskID+`"]', '[]');
		INSERT INTO tasks(id, position, project_id, contract, state, persona_id, run_id, attempts, bases, blocker, delivery,
			checklist, frozen, landings, goal_id, deps, role, size, priority, merge_report, stalled)
		VALUES ('`+oldTaskID+`', 1, '`+oldProjectID+`', '`+oldContract+`', 'ready', '', '', 0, '[]', '', '[]', '[]', '', '[]', '`+oldGoalID+`', '[]', 'builder', 'S', 3, '', '')`)
	require.NoError(t, err)
}

func TestStore_ACodeTaskSavedAgainStaysWithoutAKindInItsRowAndItsGoalsPlan(t *testing.T) {
	path := newPath(t)
	codeTaskRows(t, path)
	s := open(t, path)
	task, err := s.GetTask(t.Context(), domain.TaskID(oldTaskID))
	require.NoError(t, err)
	goal, err := s.GetGoal(t.Context(), domain.GoalID(oldGoalID))
	require.NoError(t, err)

	require.NoError(t, s.SaveTask(t.Context(), task))
	require.NoError(t, s.SaveGoal(t.Context(), goal))

	var kind, plan string
	require.NoError(t, rawDB(t, path).QueryRowContext(t.Context(), `SELECT kind FROM tasks`).Scan(&kind))
	require.NoError(t, rawDB(t, path).QueryRowContext(t.Context(), `SELECT plan FROM goals`).Scan(&plan))
	require.Empty(t, kind)
	require.JSONEq(t, oldPlan, plan)
}

func TestStore_ADocumentTaskKeepsItsKindInItsRowAfterAReopen(t *testing.T) {
	path := newPath(t)
	codeTaskRows(t, path)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	old, err := first.GetTask(t.Context(), domain.TaskID(oldTaskID))
	require.NoError(t, err)
	snapshot := old.Snapshot()
	snapshot.Kind = domain.KindDocument
	snapshot.Role = domain.RoleArchitect
	document, err := domain.RestoreTask(snapshot)
	require.NoError(t, err)
	require.NoError(t, first.SaveTask(t.Context(), document))
	require.NoError(t, first.Close())

	second := open(t, path)
	got, err := second.GetTask(t.Context(), document.ID())

	require.NoError(t, err)
	require.Equal(t, domain.KindDocument, got.Kind())
	require.Equal(t, document, got)
}

func TestStore_AGoalTaskEventOfACodeTaskIsStoredWithoutAKindAndALegacyPayloadDecodesAsCode(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	w := contract.SampleWorkSet(t)
	require.NoError(t, s.SaveProject(t.Context(), w.Project))
	require.NoError(t, s.SaveGoal(t.Context(), contract.SampleGoal(t), contract.SampleGoalEvents(t)...))

	rows, err := rawDB(t, path).QueryContext(t.Context(), `SELECT seq, payload FROM events WHERE type = 'task.goal_created' ORDER BY seq`)
	require.NoError(t, err)
	defer rows.Close()
	var seqs []uint64
	var payloads []string
	for rows.Next() {
		var seq uint64
		var payload string
		require.NoError(t, rows.Scan(&seq, &payload))
		seqs, payloads = append(seqs, seq), append(payloads, payload)
	}
	require.NoError(t, rows.Err())

	require.Len(t, payloads, 2)
	require.NotContains(t, payloads[0], `"kind"`)
	require.Contains(t, payloads[1], `"kind":"document"`)
	_, err = rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET payload = ? WHERE seq = ?`, legacyGoalTaskCreated, seqs[1])
	require.NoError(t, err)
	entries, err := s.After(t.Context(), seqs[1]-1, 1)
	require.NoError(t, err)
	created := entries[0].Event.(domain.GoalTaskCreated)
	require.Equal(t, domain.RoleArchitect, created.Role)
	require.Empty(t, created.Kind)
}

func TestStore_APlanItemKindIsStoredInTheProposedEventOnlyWhenItIsNotCode(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	require.NoError(t, s.SaveProject(t.Context(), contract.SampleWorkSet(t).Project))
	require.NoError(t, s.SaveGoal(t.Context(), contract.SampleGoal(t), contract.SampleGoalEvents(t)...))

	rows, err := rawDB(t, path).QueryContext(t.Context(), `SELECT payload FROM events WHERE type = 'goal.plan_proposed' ORDER BY seq`)
	require.NoError(t, err)
	defer rows.Close()
	var payloads []string
	for rows.Next() {
		var payload string
		require.NoError(t, rows.Scan(&payload))
		payloads = append(payloads, payload)
	}
	require.NoError(t, rows.Err())

	require.Len(t, payloads, 2)
	require.NotContains(t, payloads[0], `"kind"`)
	require.Contains(t, payloads[1], `"kind":"document"`)
}

const legacyGoalTaskCreated = `{"task_id":"7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b","project_id":"5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b","goal_id":"9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b",` +
	`"deps":[],"role":"architect","size":"S","priority":3,"contract":{"title":"Write the contract","objective":"One page.","criteria":["The page names the limits."],"constraints":[],"scope":["docs/**"]}}`
