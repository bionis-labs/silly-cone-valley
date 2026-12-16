package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

const oldResearchTaskID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"

func verifiedResearch(t *testing.T) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(oldResearchTaskID)
	require.NoError(t, err)
	goalID, err := domain.ParseGoalID(oldGoalID)
	require.NoError(t, err)
	project, err := domain.ParseProjectID(oldProjectID)
	require.NoError(t, err)
	task, _, err := domain.CreateGoalTask(id, project, goalID, nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, mustContract(t), time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindResearch, nil, domain.ReviewChoice{})
	base, err := domain.ParseGitHash("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1")
	require.NoError(t, err)
	at := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	started, _, err := task.Start("laurie", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, err := domain.ParseSubject("b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2", "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")
	require.NoError(t, err)
	submitted, _, err := started.Submit("11111111-1111-4111-8111-111111111111", subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}}, at)
	require.NoError(t, err)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(id, g.ID(), subject, domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	return verified
}

func mustContract(t *testing.T) domain.Contract {
	t.Helper()
	c, err := domain.ParseContract(domain.ContractInput{Title: "Add /version", Objective: "Serve it.", Criteria: []string{"it works"}})
	require.NoError(t, err)
	return c
}

func TestStore_APublishedResearchTaskKeepsItsRecordInItsRowAcrossAReopen(t *testing.T) {
	path := newPath(t)
	codeTaskRows(t, path)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	verified := verifiedResearch(t)
	require.NoError(t, first.SaveTask(t.Context(), verified))
	published, err := first.UpdateTask(t.Context(), verified.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Publish("research/2026-11-27-compare-libraries", time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC))
	})
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second := open(t, path)
	got, err := second.GetTask(t.Context(), verified.ID())

	require.NoError(t, err)
	require.Equal(t, published, got)
	require.Equal(t, domain.RecordID("research/2026-11-27-compare-libraries"), got.Record())
	var record string
	require.NoError(t, rawDB(t, path).QueryRowContext(t.Context(), `SELECT record FROM tasks WHERE id = ?`, oldResearchTaskID).Scan(&record))
	require.Equal(t, "research/2026-11-27-compare-libraries", record)
}

func TestStore_ThePublishedEventsAreStoredWithTheirOwnPayloadsAndDecodeBackToTheSameEvents(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	require.NoError(t, s.SaveProject(t.Context(), contract.SampleWorkSet(t).Project))
	events := contract.SampleGoalEvents(t)
	require.NoError(t, s.SaveGoal(t.Context(), contract.SampleGoal(t), events...))

	payloads := map[string]string{}
	rows, err := rawDB(t, path).QueryContext(t.Context(), `SELECT type, payload FROM events WHERE type IN ('task.published', 'goal.published')`)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var kind, payload string
		require.NoError(t, rows.Scan(&kind, &payload))
		payloads[kind] = payload
	}
	require.NoError(t, rows.Err())

	require.Equal(t, map[string]string{
		"task.published": `{"task_id":"7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b","goal_id":"9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b","record":"research/2026-11-27-compare-libraries","commit":"a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"}`,
		"goal.published": `{"goal_id":"9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}`,
	}, payloads)
	logged, err := s.After(t.Context(), 0, 100)
	require.NoError(t, err)
	var back []domain.Event
	for _, e := range logged {
		back = append(back, e.Event)
	}
	require.Contains(t, back, events[len(events)-2])
	require.Contains(t, back, events[len(events)-1])
}
