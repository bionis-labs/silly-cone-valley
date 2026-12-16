package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const researchRecord = domain.RecordID("research/2026-11-27-compare-libraries")

func researchTaskIn(t *testing.T, state domain.TaskState) domain.Task {
	t.Helper()
	task, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)
	return walkTask(t, task, state)
}

func publishedTask(t *testing.T) domain.Task {
	t.Helper()
	task, events, err := researchTaskIn(t, domain.TaskStateVerified).Publish(researchRecord, at)
	return advance(t, task, events, err)
}

func TestTaskPublish_AVerifiedResearchTaskOfAGoalIsDoneWithItsRecordAndTheEventNamesTheGoalTheRecordAndTheCommit(t *testing.T) {
	verified := researchTaskIn(t, domain.TaskStateVerified)

	task, events, err := verified.Publish(researchRecord, at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, task.State())
	require.True(t, task.State().Terminal())
	require.Equal(t, researchRecord, task.Record())
	require.Empty(t, task.Landings())
	require.Equal(t, []domain.Event{domain.TaskPublished{TaskScope: domain.TaskScope{TaskID: taskID(t)}, GoalID: goalID(t), Record: researchRecord.String(), Commit: commitB, At: at}}, events)
	require.Equal(t, "task.published", events[0].EventName())
	require.Empty(t, verified.Record(), "the value it was called on is untouched")
}

func TestTaskPublish_IsRefusedFromEveryStateButVerifiedAndLeavesTheTaskAsItWas(t *testing.T) {
	for _, from := range goalTaskStates {
		if from == domain.TaskStateVerified {
			continue
		}
		t.Run(string(from), func(t *testing.T) {
			task := publishedTask(t)
			if from != domain.TaskStateDone {
				task = researchTaskIn(t, from)
			}

			after, events, err := task.Publish(researchRecord, at)

			require.ErrorIs(t, err, domain.ErrConflict)
			require.Empty(t, events)
			require.Equal(t, from, after.State())
			require.Equal(t, task.Record(), after.Record())
		})
	}
}

func TestTaskPublish_IsRefusedForACodeATaskADocumentTaskAndAStandaloneTask(t *testing.T) {
	document, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)
	for name, task := range map[string]domain.Task{
		"code":       goalTaskIn(t, domain.TaskStateVerified),
		"document":   walkTask(t, document, domain.TaskStateVerified),
		"standalone": taskIn(t, domain.TaskStateVerified),
	} {
		_, events, err := task.Publish(researchRecord, at)

		require.ErrorIs(t, err, domain.ErrConflict, name)
		require.Empty(t, events, name)
	}
}

func TestTaskPublish_NeedsARecordIDOfTheResearchFolder(t *testing.T) {
	for name, record := range map[string]domain.RecordID{
		"empty":    "",
		"a note":   "personas/laurie/notes/20261127-093000-x",
		"decision": "decisions/2026-11-27-x",
		"a climb":  "research/../x",
	} {
		_, events, err := researchTaskIn(t, domain.TaskStateVerified).Publish(record, at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Empty(t, events, name)
	}
}

func TestTaskMerged_IsRefusedForAResearchTaskBecauseItIsPublishedNotMerged(t *testing.T) {
	task, events, err := researchTaskIn(t, domain.TaskStateVerified).Merged(at)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, events)
	require.Equal(t, domain.TaskStateVerified, task.State())
}

func TestTaskMergeFailed_IsRefusedForAResearchTaskBecauseThereIsNothingToMerge(t *testing.T) {
	task, events, err := researchTaskIn(t, domain.TaskStateVerified).MergeFailed("conflict in a.go", hash(t, commitC), at)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, events)
	require.Equal(t, domain.TaskStateVerified, task.State())
	require.Empty(t, task.MergeReport())
}

func TestTaskPublish_ASnapshotKeepsTheRecordAndTheOtherKindsKeepNone(t *testing.T) {
	published := publishedTask(t)

	restored, err := domain.RestoreTask(published.Snapshot())

	require.NoError(t, err)
	require.Equal(t, published.Snapshot(), restored.Snapshot())
	require.Equal(t, researchRecord, restored.Record())
	require.Equal(t, researchRecord, published.Snapshot().Record)
	require.Empty(t, goalTaskIn(t, domain.TaskStateDone).Snapshot().Record)
}

func TestRestoreTask_RefusesARecordOnATaskThatIsNotAPublishedResearchTask(t *testing.T) {
	for name, mutate := range map[string]func(*domain.TaskSnapshot){
		"a verified research task": func(s *domain.TaskSnapshot) {
			*s = researchTaskIn(t, domain.TaskStateVerified).Snapshot()
			s.Record = researchRecord
		},
		"a merged code task": func(s *domain.TaskSnapshot) {
			*s = goalTaskIn(t, domain.TaskStateDone).Snapshot()
			s.Record = researchRecord
		},
		"a published task, no kind": func(s *domain.TaskSnapshot) { *s = publishedTask(t).Snapshot(); s.Kind = "" },
		"a published task, no record": func(s *domain.TaskSnapshot) {
			*s = publishedTask(t).Snapshot()
			s.Record = ""
		},
		"a record of a note": func(s *domain.TaskSnapshot) {
			*s = publishedTask(t).Snapshot()
			s.Record = "personas/laurie/notes/20261127-093000-x"
		},
	} {
		var s domain.TaskSnapshot
		mutate(&s)

		_, err := domain.RestoreTask(s)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func research(states ...domain.TaskState) []domain.GoalTaskOutcome {
	out := make([]domain.GoalTaskOutcome, len(states))
	for i, state := range states {
		out[i] = domain.GoalTaskOutcome{State: state, Kind: domain.KindResearch}
	}
	return out
}

func outcome(kind domain.TaskKind, state domain.TaskState) domain.GoalTaskOutcome {
	return domain.GoalTaskOutcome{State: state, Kind: kind}
}

func TestGoal_FinishPublishesAGoalWhoseDoneWorkIsAllResearchWithNoLandingAndOneEvent(t *testing.T) {
	cases := map[string][]domain.GoalTaskOutcome{
		"one research task and a cancelled one": {outcome(domain.KindResearch, domain.TaskStateDone), outcome(domain.KindCode, domain.TaskStateCancelled)},
		"two research tasks":                    research(domain.TaskStateDone, domain.TaskStateDone),
		"a cancelled document":                  {outcome(domain.KindResearch, domain.TaskStateDone), outcome(domain.KindDocument, domain.TaskStateCancelled)},
	}
	for name, tasks := range cases {
		t.Run(name, func(t *testing.T) {
			running := goalIn(t, domain.GoalStateRunning)

			got, events, err := running.Finish(tasks, at)

			require.NoError(t, err)
			require.Equal(t, domain.GoalStateShipped, got.State())
			require.True(t, got.State().Terminal())
			require.True(t, got.Published())
			require.Empty(t, got.Landings())
			require.Equal(t, []domain.Event{domain.GoalPublished{GoalScope: domain.GoalScope{GoalID: goalID(t)}, At: at}}, events)
			require.Equal(t, "goal.published", events[0].EventName())
			restored, err := domain.RestoreGoal(got.Snapshot())
			require.NoError(t, err)
			require.True(t, restored.Published())
			require.Equal(t, got.Snapshot(), restored.Snapshot())
		})
	}
}

func TestGoal_FinishMakesAGoalReadyToShipWhenDoneWorkIsCodeOrADocumentWhateverElseIsDone(t *testing.T) {
	cases := map[string][]domain.GoalTaskOutcome{
		"code and research":                  {outcome(domain.KindCode, domain.TaskStateDone), outcome(domain.KindResearch, domain.TaskStateDone)},
		"a document and research":            {outcome(domain.KindDocument, domain.TaskStateDone), outcome(domain.KindResearch, domain.TaskStateDone)},
		"code and a cancelled research task": {outcome(domain.KindCode, domain.TaskStateDone), outcome(domain.KindResearch, domain.TaskStateCancelled)},
		"a task with no kind is code":        {outcome("", domain.TaskStateDone), outcome(domain.KindResearch, domain.TaskStateDone)},
		"only code":                          {outcome(domain.KindCode, domain.TaskStateDone), outcome(domain.KindCode, domain.TaskStateDone)},
	}
	for name, tasks := range cases {
		t.Run(name, func(t *testing.T) {
			running := goalIn(t, domain.GoalStateRunning)

			got, events, err := running.Finish(tasks, at)

			require.NoError(t, err)
			require.Equal(t, domain.GoalStateReadyToShip, got.State())
			require.False(t, got.Published())
			require.Equal(t, []domain.Event{domain.GoalReady{GoalScope: domain.GoalScope{GoalID: goalID(t)}, At: at}}, events)
		})
	}
}

func TestGoal_FinishIsRefusedWhenAnyTaskIsStillOpenOrNothingIsDoneOrTheStatesDoNotMatchTheTasks(t *testing.T) {
	cases := map[string]struct {
		tasks []domain.GoalTaskOutcome
		want  error
	}{
		"an open research task":       {[]domain.GoalTaskOutcome{outcome(domain.KindResearch, domain.TaskStateDone), outcome(domain.KindResearch, domain.TaskStateActive)}, domain.ErrConflict},
		"an open code task":           {[]domain.GoalTaskOutcome{outcome(domain.KindResearch, domain.TaskStateDone), outcome(domain.KindCode, domain.TaskStateVerified)}, domain.ErrConflict},
		"nothing done":                {research(domain.TaskStateCancelled, domain.TaskStateCancelled), domain.ErrConflict},
		"a state missing":             {research(domain.TaskStateDone), domain.ErrInvalid},
		"one more state than tasks":   {research(domain.TaskStateDone, domain.TaskStateDone, domain.TaskStateDone), domain.ErrInvalid},
		"a task of a kind nobody has": {[]domain.GoalTaskOutcome{outcome("poetry", domain.TaskStateDone), outcome(domain.KindResearch, domain.TaskStateDone)}, domain.ErrInvalid},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			running := goalIn(t, domain.GoalStateRunning)

			got, events, err := running.Finish(c.tasks, at)

			require.ErrorIs(t, err, c.want)
			require.Empty(t, events)
			require.Equal(t, running, got)
		})
	}
}

func TestGoal_FinishIsRefusedFromEveryStateButRunning(t *testing.T) {
	for _, from := range []domain.GoalState{domain.GoalStatePlanning, domain.GoalStateProposed, domain.GoalStateReadyToShip, domain.GoalStateShipped, domain.GoalStateCancelled} {
		for name, tasks := range map[string][]domain.GoalTaskOutcome{"research": research(domain.TaskStateDone, domain.TaskStateDone), "code": allDone} {
			t.Run(string(from)+" "+name, func(t *testing.T) {
				goal := goalIn(t, from)

				got, events, err := goal.Finish(tasks, at)

				require.ErrorIs(t, err, domain.ErrConflict)
				require.Empty(t, events)
				require.Equal(t, from, got.State())
			})
		}
	}
}

func TestRestoreGoal_ALandingStillNeedsAShippedGoalOnItsOwnBranchAndAShippedGoalMayHaveNone(t *testing.T) {
	shipped := goalIn(t, domain.GoalStateShipped)
	ready := goalIn(t, domain.GoalStateReadyToShip)
	withLanding := ready.Snapshot()
	withLanding.Landings = shipped.Landings()
	elsewhere := shipped.Snapshot()
	other, err := domain.ParseBranch("scv/goal-other")
	require.NoError(t, err)
	elsewhere.Landings = goalLanding(t, other)
	published := shipped.Snapshot()
	published.Landings = nil

	_, errReady := domain.RestoreGoal(withLanding)
	_, errElsewhere := domain.RestoreGoal(elsewhere)
	restored, errPublished := domain.RestoreGoal(published)

	require.ErrorIs(t, errReady, domain.ErrInvalid, "a goal that is not shipped has no landing")
	require.ErrorIs(t, errElsewhere, domain.ErrInvalid)
	require.NoError(t, errPublished)
	require.True(t, restored.Published())
	require.False(t, shipped.Published(), "a goal with a landing was pushed")
}
