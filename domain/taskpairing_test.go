package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestCreateGoalTask_AKindAndARoleThatDoNotGoTogetherAreRefusedWhateverPlanAskedForThem(t *testing.T) {
	for name, tt := range map[string]struct {
		role domain.Role
		kind domain.TaskKind
		want string
	}{
		"code for the researcher":    {domain.RoleResearcher, domain.KindCode, "a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got researcher"},
		"code for the architect":     {domain.RoleArchitect, domain.KindCode, "a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got architect"},
		"research for a builder":     {domain.RoleBuilder, domain.KindResearch, "a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got builder"},
		"research for the default":   {"", domain.KindResearch, "a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got builder"},
		"a document for researcher":  {domain.RoleResearcher, domain.KindDocument, "a document task is written by an architect, a builder, a PM, a QA engineer, a lawyer, a growth lead, a devops engineer or a UX designer, got researcher"},
		"a document for the host":    {domain.RoleHost, domain.KindDocument, "a document task is written by an architect, a builder, a PM, a QA engineer, a lawyer, a growth lead, a devops engineer or a UX designer, got host"},
		"research for the architect": {domain.RoleArchitect, domain.KindResearch, "a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got architect"},
	} {
		t.Run(name, func(t *testing.T) {
			_, events, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, tt.role, tt.kind, domain.SizeS, 0, goodContract(t), at)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.ErrorContains(t, err, tt.want)
			require.Empty(t, events)
		})
	}
}

func TestCreateGoalTask_EveryPairThatAPlanAllowsIsStillCreated(t *testing.T) {
	for _, kind := range []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindResearch, ""} {
		roles := kind.Roles()
		if kind == "" {
			roles = domain.KindCode.Roles()
		}
		for _, role := range roles {
			_, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, role, kind, domain.SizeS, 0, goodContract(t), at)

			require.NoError(t, err, "%s by %s", kind, role)
		}
	}
}

func TestRestoreTask_AStoredTaskWhoseKindAndRoleDoNotGoTogetherStillLoadsAndSaysSo(t *testing.T) {
	for name, change := range map[string]func(*domain.TaskSnapshot){
		"code by the researcher": func(s *domain.TaskSnapshot) { s.Kind, s.Role = "", domain.RoleResearcher },
		"research by a builder":  func(s *domain.TaskSnapshot) { s.Kind, s.Role = domain.KindResearch, domain.RoleBuilder },
	} {
		snapshot := newGoalTask(t).Snapshot()
		change(&snapshot)

		restored, err := domain.RestoreTask(snapshot)

		require.NoError(t, err, name)
		require.False(t, restored.RoleFitsKind(), name)
	}
	fitting, err := domain.RestoreTask(newGoalTask(t).Snapshot())
	require.NoError(t, err)
	require.True(t, fitting.RoleFitsKind())
	require.True(t, taskIn(t, domain.TaskStateReady).RoleFitsKind(), "a standalone task is a code task of a builder")
}
