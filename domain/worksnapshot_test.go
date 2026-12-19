package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRestoreTask_EveryStateSurvivesASnapshot(t *testing.T) {
	for _, state := range allTaskStates {
		t.Run(string(state), func(t *testing.T) {
			task := taskIn(t, state)

			restored, err := domain.RestoreTask(task.Snapshot())

			require.NoError(t, err)
			require.Equal(t, task, restored)
		})
	}
}

func TestRestoreTask_ABlockedAndAFrozenTaskSurviveToo(t *testing.T) {
	blocked, _, err := taskIn(t, domain.TaskStateActive).Block(runID("r1"), "need the API key", at)
	require.NoError(t, err)

	restored, err := domain.RestoreTask(blocked.Snapshot())

	require.NoError(t, err)
	require.True(t, restored.Blocked())
}

func TestRestoreTask_TheTasksThatCarryLeftoversSurviveToo(t *testing.T) {
	titleOnly, err := domain.ParseContract(domain.ContractInput{Title: "Just an idea"})
	require.NoError(t, err)
	project, _ := domain.ParseProjectID(projectUID)
	idea, _ := domain.CreateTask(taskID(t), project, titleOnly, at)
	cancelledIdea, _, err := idea.Cancel(at)
	require.NoError(t, err)
	blocked, _, err := taskIn(t, domain.TaskStateActive).Block(runID("r1"), "need the API key", at)
	require.NoError(t, err)
	blockedThenCancelled, _, err := blocked.Cancel(at)
	require.NoError(t, err)
	blockedThenDeferred, _, err := blocked.Defer(at)
	require.NoError(t, err)
	frozenThenCancelled, _, err := taskIn(t, domain.TaskStateFrozen).Cancel(at)
	require.NoError(t, err)

	for name, task := range map[string]domain.Task{
		"a title-only draft cancelled": cancelledIdea, "blocked then cancelled": blockedThenCancelled,
		"blocked then deferred": blockedThenDeferred, "frozen then cancelled": frozenThenCancelled,
	} {
		t.Run(name, func(t *testing.T) {
			restored, err := domain.RestoreTask(task.Snapshot())

			require.NoError(t, err)
			require.Equal(t, task, restored)
		})
	}
}

func TestTask_AReadyTaskKeepsACompleteContractWhenEdited(t *testing.T) {
	titleOnly, err := domain.ParseContract(domain.ContractInput{Title: "Just an idea"})
	require.NoError(t, err)

	edited, events, err := taskIn(t, domain.TaskStateReady).Edit(titleOnly, "", at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, events)
	require.Equal(t, domain.TaskStateReady, edited.State())
	require.Equal(t, goodContract(t).Title(), edited.Contract().Title())
}

func TestTask_ADeferredOrCancelledTaskLosesItsBlockerAndItsFreeze(t *testing.T) {
	blocked, _, err := taskIn(t, domain.TaskStateActive).Block(runID("r1"), "need the API key", at)
	require.NoError(t, err)
	deferred, _, err := blocked.Defer(at)
	require.NoError(t, err)
	cancelled, _, err := blocked.Cancel(at)
	require.NoError(t, err)
	frozen, _, err := taskIn(t, domain.TaskStateFrozen).Cancel(at)
	require.NoError(t, err)

	require.Empty(t, deferred.Blocker())
	require.Empty(t, cancelled.Blocker())
	require.Empty(t, frozen.FrozenBecause())
}

func TestRestoreTask_RefusesWhatNoSequenceOfActionsCouldHaveMade(t *testing.T) {
	cases := map[string]func(*domain.TaskSnapshot){
		"unknown state":          func(s *domain.TaskSnapshot) { s.State = "limbo" },
		"active without run":     func(s *domain.TaskSnapshot) { s.Run = "" },
		"active without persona": func(s *domain.TaskSnapshot) { s.Persona = "" },
		"started without pin":    func(s *domain.TaskSnapshot) { s.Pin = domain.Pin{} },
		"never started":          func(s *domain.TaskSnapshot) { s.Attempts = 0; s.Pin = domain.Pin{} },
		"blocked while active":   func(s *domain.TaskSnapshot) { s.Blocker = "why" },
		"frozen text while live": func(s *domain.TaskSnapshot) { s.Frozen = "why" },
		"landing while active":   func(s *domain.TaskSnapshot) { s.Landings = landingFor(t, taskID(t).Branch()) },
		"checklist without subject": func(s *domain.TaskSnapshot) {
			s.Checklist = fullChecklist()
		},
		"bad contract": func(s *domain.TaskSnapshot) { s.Contract.Title = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s := taskIn(t, domain.TaskStateActive).Snapshot()
			mutate(&s)

			_, err := domain.RestoreTask(s)

			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestRestoreTask_ASnapshotWrittenBeforeKindsExistedIsACodeTaskAndKeepsItsBytes(t *testing.T) {
	task := goalTaskIn(t, domain.TaskStateReady)
	old := task.Snapshot()
	require.Empty(t, old.Kind)

	restored, err := domain.RestoreTask(old)

	require.NoError(t, err)
	require.Equal(t, domain.KindCode, restored.Kind())
	require.Equal(t, task, restored)
	require.Equal(t, old, restored.Snapshot())
}

func TestRestoreTask_ADocumentTaskSurvivesASnapshotAndTheKindCodeIsTheSameAsNone(t *testing.T) {
	document, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)
	explicit := newGoalTask(t).Snapshot()
	explicit.Kind = domain.KindCode

	restored, err := domain.RestoreTask(document.Snapshot())
	require.NoError(t, err)
	code, err := domain.RestoreTask(explicit)
	require.NoError(t, err)

	require.Equal(t, document, restored)
	require.Equal(t, newGoalTask(t), code)
	require.Empty(t, code.Snapshot().Kind)
}

func TestRestoreTask_RefusesAnUnknownKindAndAKindOnAStandaloneTask(t *testing.T) {
	unknown := newGoalTask(t).Snapshot()
	unknown.Kind = "poetry"
	standalone := taskIn(t, domain.TaskStateReady).Snapshot()
	standalone.Kind = domain.KindDocument

	for name, snapshot := range map[string]domain.TaskSnapshot{"unknown": unknown, "standalone": standalone} {
		_, err := domain.RestoreTask(snapshot)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func landingFor(t *testing.T, branch domain.Branch) []domain.RootLanding {
	t.Helper()
	l, err := domain.ParseLanding(branch, true, "", "")
	require.NoError(t, err)
	return inRepo(l)
}

func TestRestoreTask_ADoneTaskNeedsItsOwnBranchAndAVerifyingOneNeedsASubject(t *testing.T) {
	done := taskIn(t, domain.TaskStateDone).Snapshot()
	other, _ := domain.ParseBranch("main")
	done.Landings = landingFor(t, other)
	_, err := domain.RestoreTask(done)
	require.ErrorIs(t, err, domain.ErrInvalid)

	verifying := taskIn(t, domain.TaskStateVerifying).Snapshot()
	verifying.Delivery, verifying.Checklist = domain.Delivery{}, nil
	_, err = domain.RestoreTask(verifying)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRestoreTask_ADraftNeedsNoCompleteContractButAReadyTaskDoes(t *testing.T) {
	draft := taskIn(t, domain.TaskStateDraft).Snapshot()
	draft.Contract.Criteria = nil
	_, err := domain.RestoreTask(draft)
	require.NoError(t, err)

	ready := taskIn(t, domain.TaskStateReady).Snapshot()
	ready.Contract.Criteria = nil
	_, err = domain.RestoreTask(ready)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRestoreProject_RoundTrip(t *testing.T) {
	id, _ := domain.ParseProjectID(projectUID)
	name, _ := domain.ParseName("P")
	repo, _ := domain.ParseRepository("/r")
	base, _ := domain.ParseBranch("main")
	p, _ := domain.AddProject(id, name, domain.NewRepositoryRoot("r", repo, base), at)
	other, _ := domain.ParseRepository("/s")
	p, _, err := p.AddRoot(domain.NewRepositoryRoot("s", other, base), at)
	require.NoError(t, err)
	require.Equal(t, p, domain.RestoreProject(p.Snapshot()))
}
