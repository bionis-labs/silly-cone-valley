package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const commitC = "e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5"

func projectOf(t *testing.T) domain.ProjectID {
	t.Helper()
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	return project
}

func goodRecord() domain.ContractRecord {
	return domain.ContractRecord{
		Title: "Add rate limiting", Objective: "Requests over 100 per minute get HTTP 429.",
		Criteria: []string{"Requests above the limit return 429.", "Limits are configurable."}, Constraints: []string{"Do not change endpoint signatures."},
		Scope: []string{"internal/api/**", "config/*.json"},
	}
}

func newGoalTask(t *testing.T) domain.Task {
	t.Helper()
	task, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleBuilder, domain.KindCode, domain.SizeM, 0, goodContract(t), at)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return task
}

func goalTaskIn(t *testing.T, state domain.TaskState) domain.Task {
	t.Helper()
	return walkTask(t, newGoalTask(t), state)
}

func hash(t *testing.T, s string) domain.GitHash {
	t.Helper()
	h, err := domain.ParseGitHash(s)
	require.NoError(t, err)
	return h
}

var goalTaskStates = []domain.TaskState{
	domain.TaskStateReady, domain.TaskStateActive, domain.TaskStateVerifying, domain.TaskStateChangesRequested, domain.TaskStateVerified,
	domain.TaskStateDone, domain.TaskStateFrozen, domain.TaskStateDeferred, domain.TaskStateCancelled,
}

func TestCreateGoalTask_StartsReadyAndCarriesTheGoalFields(t *testing.T) {
	deps := []domain.TaskID{"8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}

	task, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), deps, domain.RoleBuilder, domain.KindCode, domain.SizeL, 2, goodContract(t), at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateReady, task.State())
	require.True(t, task.InGoal())
	require.Equal(t, goalID(t), task.GoalID())
	require.Equal(t, deps, task.Deps())
	require.Equal(t, domain.RoleBuilder, task.Role())
	require.Equal(t, domain.SizeL, task.Size())
	require.Equal(t, 2, task.Priority())
	require.Len(t, events, 1)
	created, ok := events[0].(domain.GoalTaskCreated)
	require.True(t, ok)
	require.Equal(t, domain.GoalTaskCreated{
		TaskID: taskID(t), ProjectID: projectOf(t), GoalID: goalID(t), Deps: deps, Role: domain.RoleBuilder,
		Size: domain.SizeL, Priority: 2, Contract: goodRecord(), At: at,
	}, created)
	id, ok := domain.TaskOf(created)
	require.True(t, ok)
	require.Equal(t, taskID(t), id)
}

func TestCreateGoalTask_DefaultsToTheBuilderRoleAndPriorityThree(t *testing.T) {
	task, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, "", domain.KindCode, domain.SizeS, 0, goodContract(t), at)

	require.NoError(t, err)
	require.Equal(t, domain.RoleBuilder, task.Role())
	require.Equal(t, 3, task.Priority())
}

func TestCreateGoalTask_RefusesWhatNoPlanItemCouldHold(t *testing.T) {
	bare, err := domain.ParseContract(domain.ContractInput{Title: "Idea"})
	require.NoError(t, err)
	other := domain.TaskID("8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	for name, tt := range map[string]struct {
		goal     domain.GoalID
		deps     []domain.TaskID
		role     domain.Role
		size     domain.Size
		priority int
		contract domain.Contract
	}{
		"no goal":          {"", nil, domain.RoleBuilder, domain.SizeM, 3, goodContract(t)},
		"unknown role":     {goalID(t), nil, "nobody", domain.SizeM, 3, goodContract(t)},
		"no size":          {goalID(t), nil, domain.RoleBuilder, "", 3, goodContract(t)},
		"bad size":         {goalID(t), nil, domain.RoleBuilder, "XL", 3, goodContract(t)},
		"priority zero up": {goalID(t), nil, domain.RoleBuilder, domain.SizeM, 5, goodContract(t)},
		"priority below":   {goalID(t), nil, domain.RoleBuilder, domain.SizeM, -1, goodContract(t)},
		"self dependency":  {goalID(t), []domain.TaskID{taskID(t)}, domain.RoleBuilder, domain.SizeM, 3, goodContract(t)},
		"twice dependency": {goalID(t), []domain.TaskID{other, other}, domain.RoleBuilder, domain.SizeM, 3, goodContract(t)},
		"empty dependency": {goalID(t), []domain.TaskID{""}, domain.RoleBuilder, domain.SizeM, 3, goodContract(t)},
		"incomplete":       {goalID(t), nil, domain.RoleBuilder, domain.SizeM, 3, bare},
	} {
		task, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), tt.goal, tt.deps, tt.role, domain.KindCode, tt.size, tt.priority, tt.contract, at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Empty(t, events, name)
		require.Equal(t, domain.Task{}.State(), task.State(), name)
	}
}

func TestCreateGoalTask_AnEmptyKindAndTheCodeKindAreCodeAndTheEventCarriesNoKind(t *testing.T) {
	for _, kind := range []domain.TaskKind{"", domain.KindCode} {
		task, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleBuilder, kind, domain.SizeM, 0, goodContract(t), at)

		require.NoError(t, err)
		require.Equal(t, domain.KindCode, task.Kind())
		require.Empty(t, events[0].(domain.GoalTaskCreated).Kind)
		require.Empty(t, task.Snapshot().Kind)
	}
}

func TestCreateGoalTask_ADocumentAndAResearchTaskKeepTheirKindOnTheTaskTheEventAndTheSnapshot(t *testing.T) {
	for kind, role := range map[domain.TaskKind]domain.Role{domain.KindDocument: domain.RoleArchitect, domain.KindResearch: domain.RoleResearcher} {
		task, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, role, kind, domain.SizeM, 0, goodContract(t), at)

		require.NoError(t, err, kind)
		require.Equal(t, kind, task.Kind())
		require.Equal(t, kind, events[0].(domain.GoalTaskCreated).Kind)
		require.Equal(t, kind, task.Snapshot().Kind)
	}
}

func TestCreateGoalTask_RefusesAnUnknownKind(t *testing.T) {
	task, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleBuilder, "poetry", domain.SizeM, 0, goodContract(t), at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Contains(t, err.Error(), "kind")
	require.Empty(t, events)
	require.Equal(t, domain.Task{}.State(), task.State())
}

func TestCreateTask_AStandaloneTaskIsCode(t *testing.T) {
	task, _ := domain.CreateTask(taskID(t), projectOf(t), goodContract(t), at)

	require.Equal(t, domain.KindCode, task.Kind())
}

func TestCreateGoalTask_CopiesTheDependencies(t *testing.T) {
	deps := []domain.TaskID{"8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}
	task, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), deps, domain.RoleBuilder, domain.KindCode, domain.SizeS, 3, goodContract(t), at)
	require.NoError(t, err)

	deps[0] = "x"

	require.Equal(t, domain.TaskID("8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"), task.Deps()[0])
	require.Equal(t, domain.TaskID("8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"), events[0].(domain.GoalTaskCreated).Deps[0])
}

func TestCreateTask_AStandaloneTaskIsExactlyAsBefore(t *testing.T) {
	task, events := domain.CreateTask(taskID(t), projectOf(t), goodContract(t), at)

	require.Equal(t, domain.TaskStateDraft, task.State())
	require.Equal(t, []domain.Event{domain.TaskCreated{TaskID: taskID(t), ProjectID: projectOf(t), Contract: goodRecord(), At: at}}, events)
	require.False(t, task.InGoal())
	require.Empty(t, task.GoalID())
	require.Empty(t, task.Deps())
	require.Equal(t, domain.RoleBuilder, task.Role())
	require.Empty(t, task.Size())
	require.Equal(t, 3, task.Priority())
	require.Empty(t, task.MergeReport())
	snapshot := task.Snapshot()
	require.Equal(t, domain.TaskSnapshot{ID: taskID(t), ProjectID: projectOf(t), Contract: goodRecord(), State: domain.TaskStateDraft}, snapshot)
}

func TestTask_AStandaloneTaskStillLandsOnItsOwnBranch(t *testing.T) {
	landed := taskIn(t, domain.TaskStateDone)

	require.Equal(t, domain.TaskStateDone, landed.State())
	require.Equal(t, landed.Branch(), landed.Landings()[0].Landing.Branch())
}

func TestGoalTask_MergedTable(t *testing.T) {
	for _, from := range goalTaskStates {
		t.Run("merged from "+string(from), func(t *testing.T) {
			task, events, err := goalTaskIn(t, from).Merged(at)

			if from != domain.TaskStateVerified {
				require.ErrorIs(t, err, domain.ErrConflict)
				require.Empty(t, events)
				require.Equal(t, from, task.State())
				return
			}
			require.NoError(t, err)
			require.Equal(t, domain.TaskStateDone, task.State())
			require.Len(t, events, 1)
		})
	}
}

func TestGoalTask_MergeFailedTable(t *testing.T) {
	for _, from := range goalTaskStates {
		t.Run("merge failed from "+string(from), func(t *testing.T) {
			task, events, err := goalTaskIn(t, from).MergeFailed("conflict in a.go", hash(t, commitC), at)

			if from != domain.TaskStateVerified {
				require.ErrorIs(t, err, domain.ErrConflict)
				require.Empty(t, events)
				require.Equal(t, from, task.State())
				return
			}
			require.NoError(t, err)
			require.Equal(t, domain.TaskStateChangesRequested, task.State())
			require.Len(t, events, 1)
		})
	}
}

func TestGoalTask_LandIsRefusedFromEveryState(t *testing.T) {
	for _, from := range goalTaskStates {
		t.Run("land from "+string(from), func(t *testing.T) {
			task := goalTaskIn(t, from)
			landing, err := domain.ParseLanding(task.Branch(), true, "https://github.com/o/r/pull/1", "")
			require.NoError(t, err)

			after, events, err := task.Land(inRepo(landing), at)

			require.ErrorIs(t, err, domain.ErrConflict)
			require.Empty(t, events)
			require.Equal(t, from, after.State())
		})
	}
}

func TestStandaloneTask_MergedAndMergeFailedAreRefusedFromEveryState(t *testing.T) {
	for _, from := range allTaskStates {
		t.Run(string(from), func(t *testing.T) {
			task := taskIn(t, from)

			_, events, err := task.Merged(at)
			require.ErrorIs(t, err, domain.ErrConflict)
			require.Empty(t, events)
			_, events, err = task.MergeFailed("conflict", hash(t, commitC), at)
			require.ErrorIs(t, err, domain.ErrConflict)
			require.Empty(t, events)
		})
	}
}

func TestGoalTask_OtherCellsFollowTheSameTableAsAStandaloneTask(t *testing.T) {
	for _, tr := range taskTriggers() {
		if tr.name == "land" || tr.name == "deliver" || tr.name == "send back" || tr.name == "make ready" || tr.name == "edit" || tr.name == "check stalled" || tr.name == "review waiting" {
			continue
		}
		for _, from := range goalTaskStates {
			t.Run(tr.name+" from "+string(from), func(t *testing.T) {
				task, _, err := tr.apply(t, goalTaskIn(t, from))

				want, allowed := tr.moves[from]
				if !allowed {
					require.ErrorIs(t, err, domain.ErrConflict)
					return
				}
				require.NoError(t, err)
				require.Equal(t, want, task.State())
			})
		}
	}
}

func TestGoalTask_MergedDeliversWithoutALandingAndNamesTheCommit(t *testing.T) {
	task, events, err := goalTaskIn(t, domain.TaskStateVerified).Merged(at)

	require.NoError(t, err)
	require.Empty(t, task.Landings())
	require.Equal(t, domain.TaskMerged{TaskID: taskID(t), GoalID: goalID(t), Commit: commitB, At: at}, events[0])
	require.True(t, task.State().Terminal())
}

func TestGoalTask_MergeFailedMovesTheBaseAndStoresTheReport(t *testing.T) {
	verified := goalTaskIn(t, domain.TaskStateVerified)

	task, events, err := verified.MergeFailed("  conflict in a.go  ", hash(t, commitC), at)

	require.NoError(t, err)
	require.Equal(t, hash(t, commitC), task.Pin().Base(""))
	require.Equal(t, "conflict in a.go", task.MergeReport())
	require.Equal(t, domain.TaskMergeFailed{TaskID: taskID(t), Root: "repo", Report: "conflict in a.go", Base: commitC, At: at}, events[0])
	require.Equal(t, hash(t, commitA), verified.Pin().Base(""))
	require.Empty(t, verified.MergeReport())
}

func TestGoalTask_StartAcceptsTheMovedBaseAndAnyNewerOne(t *testing.T) {
	failed, _, err := goalTaskIn(t, domain.TaskStateVerified).MergeFailed("conflict", hash(t, commitC), at)
	require.NoError(t, err)

	newer, _, err := failed.Start("erlich", runID("r2"), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitB)}}), at)
	require.NoError(t, err)
	require.Equal(t, hash(t, commitB), newer.Pin().Base(""))
	_, _, err = failed.Start("erlich", runID("r2"), domain.NewPin([]domain.RootCommit{{Root: "other", Commit: hash(t, commitC)}}), at)
	require.ErrorIs(t, err, domain.ErrConflict)

	started, events, err := failed.Start("erlich", runID("r2"), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitC)}}), at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateActive, started.State())
	require.Equal(t, 2, started.Attempts())
	require.Equal(t, commitC, events[0].(domain.TaskStarted).Bases[0].Commit.String())
	require.Equal(t, "conflict", started.MergeReport())
}

func TestGoalTask_AReviewFailureKeepsTheBaseUntilTheNextStartBringsANewerOne(t *testing.T) {
	failed := goalTaskIn(t, domain.TaskStateChangesRequested)

	require.Equal(t, hash(t, commitA), failed.Pin().Base(""))
	_, _, err := failed.Start("erlich", runID("r2"), failed.Pin(), at)
	require.NoError(t, err)
	started, _, err := failed.Start("erlich", runID("r2"), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitC)}}), at)
	require.NoError(t, err)
	require.Equal(t, hash(t, commitC), started.Pin().Base(""))
}

func TestMeetGoal_MovesTheBaseOfAGoalTaskOnTheSameRootsAndTheHandInRecordsIt(t *testing.T) {
	active := goalTaskIn(t, domain.TaskStateActive)
	newest := domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitC)}})

	met, err := active.MeetGoal(newest)
	require.NoError(t, err)
	require.Equal(t, newest, met.Pin())
	submitted, events, err := met.Submit(met.Run(), subjectB(t), fullChecklist(), at)
	require.NoError(t, err)
	require.Equal(t, newest, submitted.Pin())
	require.Equal(t, newest.Bases(), events[0].(domain.TaskSubmitted).Bases)

	_, err = active.MeetGoal(domain.NewPin([]domain.RootCommit{{Root: "other", Commit: hash(t, commitC)}}))
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = taskIn(t, domain.TaskStateActive).MeetGoal(newest)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestSpentAttempts_AMergeConflictCostsNoAttemptAndAMergeThatFailedOtherwiseCostsOne(t *testing.T) {
	require.Equal(t, 3, domain.SpentAttempts(3, []domain.Event{domain.TaskStarted{}, domain.TaskSubmitted{}}))
	require.Equal(t, 2, domain.SpentAttempts(3, []domain.Event{domain.TaskStarted{}, mergeFailed("a.go"), domain.TaskStarted{}, mergeFailed()}))
}

func TestStandaloneTask_TheBaseStillNeverMoves(t *testing.T) {
	failed := taskIn(t, domain.TaskStateChangesRequested)

	_, _, err := failed.Start("erlich", runID("r2"), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitC)}}), at)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestGoalTask_TheFirstStartPinsWhateverTipTheEngineChose(t *testing.T) {
	started, _, err := newGoalTask(t).Start("erlich", runID("r1"), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(t, commitC)}}), at)

	require.NoError(t, err)
	require.Equal(t, hash(t, commitC), started.Pin().Base(""))
}

func TestGoalTask_ASubmitClearsTheMergeReport(t *testing.T) {
	failed, _, err := goalTaskIn(t, domain.TaskStateVerified).MergeFailed("conflict", hash(t, commitC), at)
	require.NoError(t, err)
	started, _, err := failed.Start("erlich", runID("r2"), failed.Pin(), at)
	require.NoError(t, err)

	submitted, _, err := started.Submit(runID("r2"), subjectB(t), fullChecklist(), at)

	require.NoError(t, err)
	require.Empty(t, submitted.MergeReport())
}

func TestGoalTask_AMergeReportIsBoundedAndNeedsABase(t *testing.T) {
	verified := goalTaskIn(t, domain.TaskStateVerified)
	_, _, err := verified.MergeFailed(strings.Repeat("é", 50000), hash(t, commitC), at)
	require.NoError(t, err)

	for name, report := range map[string]string{"empty": " ", "long": strings.Repeat("é", 50001), "nul": "a\x00"} {
		_, _, err := verified.MergeFailed(report, hash(t, commitC), at)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	_, _, err = verified.MergeFailed("conflict", domain.GitHash{}, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestGoalTask_SnapshotsRoundTripInTheStatesAGoalTaskReaches(t *testing.T) {
	failed, _, err := goalTaskIn(t, domain.TaskStateVerified).MergeFailed("conflict", hash(t, commitC), at)
	require.NoError(t, err)
	cases := map[string]domain.Task{
		"ready": goalTaskIn(t, domain.TaskStateReady), "merge failed": failed, "merged": goalTaskIn(t, domain.TaskStateDone), "verified": goalTaskIn(t, domain.TaskStateVerified),
	}
	for name, task := range cases {
		restored, err := domain.RestoreTask(task.Snapshot())

		require.NoError(t, err, name)
		require.Equal(t, task.Snapshot(), restored.Snapshot(), name)
		require.Equal(t, task.MergeReport(), restored.MergeReport(), name)
	}
}

func TestRestoreTask_RefusesGoalFieldsNoActionCouldProduce(t *testing.T) {
	standalone := taskIn(t, domain.TaskStateReady).Snapshot()
	goalDone := goalTaskIn(t, domain.TaskStateDone).Snapshot()
	landing, err := domain.ParseLanding(taskID(t).Branch(), true, "https://github.com/o/r/pull/1", "")
	require.NoError(t, err)
	for name, mutate := range map[string]func(*domain.TaskSnapshot){
		"standalone with dependencies": func(s *domain.TaskSnapshot) { s.Deps = []domain.TaskID{"x"} },
		"standalone with a report":     func(s *domain.TaskSnapshot) { s.Merge = "r" },
		"bad role":                     func(s *domain.TaskSnapshot) { s.Role = "nobody" },
		"bad size":                     func(s *domain.TaskSnapshot) { s.Size = "XXL" },
		"bad work type":                func(s *domain.TaskSnapshot) { s.WorkType = "party" },
		"goal task of size XL":         func(s *domain.TaskSnapshot) { s.Goal, s.Size = goalDone.Goal, domain.SizeXL },
		"goal task with an owner":      func(s *domain.TaskSnapshot) { s.Goal, s.Owner = goalDone.Goal, "erlich" },
		"goal task with a work type":   func(s *domain.TaskSnapshot) { s.Goal, s.WorkType = goalDone.Goal, domain.WorkFix },
		"bad priority":                 func(s *domain.TaskSnapshot) { s.Priority = 9 },
		"self dependency":              func(s *domain.TaskSnapshot) { s.Goal, s.Deps = goalDone.Goal, []domain.TaskID{s.ID} },
	} {
		s := standalone
		mutate(&s)

		_, err := domain.RestoreTask(s)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	withLanding := goalDone
	withLanding.Landings = inRepo(landing)
	_, err = domain.RestoreTask(withLanding)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRestoreTask_AStandaloneDoneTaskStillNeedsItsLanding(t *testing.T) {
	done := taskIn(t, domain.TaskStateDone).Snapshot()
	done.Landings = nil

	_, err := domain.RestoreTask(done)

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestGoalTask_AStalledCheckIsAllowedWhileVerifyingOrVerifiedAndEveryOtherStateRefusesIt(t *testing.T) {
	gate, _ := domain.ParseGateID("integrate")
	for _, from := range goalTaskStates {
		t.Run(string(from), func(t *testing.T) {
			task := goalTaskIn(t, from)

			stalled, events, err := task.CheckStalled(gate, "the checks could not run", at)

			if from != domain.TaskStateVerifying && from != domain.TaskStateVerified {
				require.ErrorIs(t, err, domain.ErrConflict)
				require.Empty(t, events)
				return
			}
			require.NoError(t, err)
			require.Equal(t, from, stalled.State())
			require.Equal(t, "integrate", stalled.Stalled())
			require.Len(t, events, 1)
		})
	}
}

func TestGoalTask_TheStalledMarkClearsWhenTheTaskMovesOn(t *testing.T) {
	gate, _ := domain.ParseGateID("integrate")
	verified, _, err := goalTaskIn(t, domain.TaskStateVerified).CheckStalled(gate, "x", at)
	require.NoError(t, err)

	merged, _, err := verified.Merged(at)
	require.NoError(t, err)
	sentBack, _, err := verified.MergeFailed("conflict", hash(t, commitC), at)
	require.NoError(t, err)
	cancelled, _, err := verified.Cancel(at)
	require.NoError(t, err)

	require.Empty(t, merged.Stalled())
	require.Empty(t, sentBack.Stalled())
	require.Empty(t, cancelled.Stalled())
	verifying, _, err := goalTaskIn(t, domain.TaskStateVerifying).CheckStalled(gate, "x", at)
	require.NoError(t, err)
	frozen, _, err := verifying.Freeze("breaker", at)
	require.NoError(t, err)
	require.Empty(t, frozen.Stalled())
}

func TestStandaloneTask_AVerifiedTaskWaitsForTheOwnerAndHasNoCheckToStall(t *testing.T) {
	gate, _ := domain.ParseGateID("review")

	_, events, err := taskIn(t, domain.TaskStateVerified).CheckStalled(gate, "x", at)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, events)
}

func TestRestoreTask_AStalledMarkSurvivesTheSnapshotAndOnlyFitsAVerifyingOrVerifiedTask(t *testing.T) {
	gate, _ := domain.ParseGateID("integrate")
	stalled, _, err := goalTaskIn(t, domain.TaskStateVerified).CheckStalled(gate, "x", at)
	require.NoError(t, err)

	restored, err := domain.RestoreTask(stalled.Snapshot())

	require.NoError(t, err)
	require.Equal(t, "integrate", restored.Stalled())
	bad := goalTaskIn(t, domain.TaskStateActive).Snapshot()
	bad.Stalled = "integrate"
	_, err = domain.RestoreTask(bad)
	require.ErrorIs(t, err, domain.ErrInvalid)
}
