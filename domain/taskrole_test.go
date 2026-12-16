package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestTaskEdit_MovesATaskThatHasNotStartedToAnotherRoleOfItsKind(t *testing.T) {
	for name, task := range map[string]domain.Task{"draft": taskIn(t, domain.TaskStateDraft), "ready": goalTaskIn(t, domain.TaskStateReady)} {
		moved, events, err := task.Edit(goodContract(t), domain.RoleQA, at)

		require.NoError(t, err, name)
		require.Equal(t, domain.RoleQA, moved.Role(), name)
		require.Len(t, events, 1)
		require.Equal(t, domain.RoleQA, events[0].(domain.TaskEdited).Role, name)
		require.Equal(t, domain.RoleBuilder, task.Role(), "the task it started from is unchanged")
	}
}

func TestTaskEdit_NoRoleOrTheSameRoleWritesNoRoleInTheEvent(t *testing.T) {
	for name, role := range map[string]domain.Role{"none given": "", "the same role": domain.RoleBuilder} {
		moved, events, err := goalTaskIn(t, domain.TaskStateReady).Edit(goodContract(t), role, at)

		require.NoError(t, err, name)
		require.Equal(t, domain.RoleBuilder, moved.Role(), name)
		require.Empty(t, events[0].(domain.TaskEdited).Role, name)
	}
}

func TestTaskEdit_ALoneTaskWithNoRoleIsABuilderAndCanMoveToAnotherCodeRole(t *testing.T) {
	moved, events, err := taskIn(t, domain.TaskStateReady).Edit(goodContract(t), domain.RoleUX, at)

	require.NoError(t, err)
	require.Equal(t, domain.RoleUX, moved.Role())
	require.Equal(t, domain.RoleUX, events[0].(domain.TaskEdited).Role)
}

func TestTaskEdit_RefusesARoleThatCannotTakeTheKindWithTheKindRuleSentence(t *testing.T) {
	for name, role := range map[string]domain.Role{"the researcher on code": domain.RoleResearcher, "no such role": "wizard"} {
		_, _, err := goalTaskIn(t, domain.TaskStateReady).Edit(goodContract(t), role, at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Contains(t, err.Error(), "a code task is built by "+domain.KindCode.RolesPhrase(), name)
	}
	document, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)

	_, _, err = document.Edit(goodContract(t), domain.RoleResearcher, at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = document.Edit(goodContract(t), domain.RoleLegal, at)
	require.NoError(t, err)
}

func TestTaskEdit_RefusesToMoveATaskThatHasStarted(t *testing.T) {
	_, _, err := goalTaskIn(t, domain.TaskStateActive).Edit(goodContract(t), domain.RoleQA, at)
	require.ErrorIs(t, err, domain.ErrConflict, "an active task cannot be edited at all")
	snapshot := goalTaskIn(t, domain.TaskStateActive).Snapshot()
	snapshot.State, snapshot.Run = domain.TaskStateReady, ""
	restarted, err := domain.RestoreTask(snapshot)
	require.NoError(t, err)

	_, _, err = restarted.Edit(goodContract(t), domain.RoleQA, at)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Contains(t, err.Error(), "has started")
	_, _, err = restarted.Edit(goodContract(t), "", at)
	require.NoError(t, err, "its contract can still be edited")
}
