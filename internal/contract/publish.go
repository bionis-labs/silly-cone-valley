package contract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const sampleResearchRecord = domain.RecordID("research/2026-11-27-compare-libraries")

func (w workFixture) verifiedResearchTask(t *testing.T, id, goal string) domain.Task {
	t.Helper()
	base := w.goalTask(t, id, goal)
	research, _, err := domain.CreateGoalTask(base.ID(), w.project.ID(), base.GoalID(), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, base.Contract(), sampleAt)
	require.NoError(t, err)
	pin := domain.NewPin([]domain.RootCommit{{Root: w.project.Home().ID(), Commit: mustHash(t, sampleCommit)}})
	task, _, err := research.Start("laurie", sampleRunID, pin, sampleAt)
	require.NoError(t, err)
	task, _, err = task.Submit(sampleRunID, w.subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}, {Criterion: "a2", Met: true, Evidence: "c2"}}, sampleAt)
	require.NoError(t, err)
	task, _, err = task.Settle(w.profile, w.passingReceipts(t, task), sampleAt)
	require.NoError(t, err)
	return task
}

func publishedTaskRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedGoal(t, s, w, goalOne)
	verified := w.verifiedResearchTask(t, taskOne, goalOne)
	code := w.verifiedGoalTask(t, taskTwo, goalOne)
	require.NoError(t, s.SaveTask(t.Context(), verified))
	require.NoError(t, s.SaveTask(t.Context(), code))

	published, err := s.UpdateTask(t.Context(), verified.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Publish(sampleResearchRecord, sampleAt)
	})

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, published.State())
	got := mustGetTask(t, s, taskOne)
	require.Equal(t, published, got)
	require.Equal(t, sampleResearchRecord, got.Record())
	require.Equal(t, published.Snapshot(), got.Snapshot())
	require.Empty(t, mustGetTask(t, s, taskTwo).Record(), "a code task has none")
	board, err := s.Board(t.Context())
	require.NoError(t, err)
	records := map[domain.TaskID]domain.RecordID{}
	for _, task := range board.Tasks {
		records[task.ID()] = task.Record()
	}
	require.Equal(t, map[domain.TaskID]domain.RecordID{taskOne: sampleResearchRecord, taskTwo: ""}, records)
	history, err := s.TaskHistory(t.Context(), verified.ID(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, domain.TaskPublished{
		TaskScope: domain.TaskScope{TaskID: taskOne}, GoalID: mustGoalID(t, goalOne), Record: sampleResearchRecord.String(), Commit: w.subject.Commit().String(), At: sampleAt,
	}, history[len(history)-1].Event)
	_, err = s.UpdateTask(t.Context(), verified.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Publish("research/2026-11-27-other", sampleAt)
	})
	require.ErrorIs(t, err, domain.ErrConflict, "a published task is not published again")
	require.Equal(t, sampleResearchRecord, mustGetTask(t, s, taskOne).Record())
}

func publishedGoalHasNoLanding(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	running := w.goalIn(t, goalOne, domain.GoalStateRunning)
	require.NoError(t, s.SaveGoal(t.Context(), running))
	done := []domain.GoalTaskOutcome{{State: domain.TaskStateDone, Kind: domain.KindResearch}, {State: domain.TaskStateCancelled, Kind: domain.KindCode}}

	published, err := s.UpdateGoal(t.Context(), running.ID(), func(current domain.Goal) (domain.Goal, []domain.Event, error) {
		return current.Finish(done, sampleAt)
	})

	require.NoError(t, err)
	require.True(t, published.Published())
	got, err := s.GetGoal(t.Context(), running.ID())
	require.NoError(t, err)
	require.Equal(t, published, got)
	require.Equal(t, domain.GoalStateShipped, got.State())
	require.Empty(t, got.Landings())
	require.True(t, got.Published())
	board, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Goal{published}, board.Goals)
	history, err := s.GoalHistory(t.Context(), running.ID(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, domain.GoalPublished{GoalScope: domain.GoalScope{GoalID: running.ID()}, At: sampleAt}, history[len(history)-1].Event)
	require.False(t, w.goalIn(t, goalTwo, domain.GoalStateShipped).Published())
}
