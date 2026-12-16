package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	claimsTaskA = "1a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	claimsTaskB = "2a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	claimsTaskC = "3a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	claimsOther = "6b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

func scopedTask(t *testing.T, id, project string, scope ...string) domain.Task {
	t.Helper()
	taskIdentity, err := domain.ParseTaskID(id)
	require.NoError(t, err)
	projectIdentity, err := domain.ParseProjectID(project)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Task " + id[:1], Objective: "It works.", Criteria: []string{"It passes.", "It stays passing."}, Scope: scope})
	require.NoError(t, err)
	task, _ := domain.CreateTask(taskIdentity, projectIdentity, contract, at)
	return task
}

func TestClaims_TwoTasksOfOneProjectWithOverlappingScopesAreReportedWithTheirPatterns(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID, "internal/**", "docs/*.md")
	b := scopedTask(t, claimsTaskB, projectUID, "internal/api/*.go", "cmd/**")

	overlaps := domain.Claims([]domain.Task{b, a}).Overlaps

	require.Len(t, overlaps, 1)
	require.Equal(t, a.ID(), overlaps[0].First)
	require.Equal(t, b.ID(), overlaps[0].Second)
	require.Len(t, overlaps[0].Pairs, 1)
	require.Equal(t, "internal/**", overlaps[0].Pairs[0].First.String())
	require.Equal(t, "internal/api/*.go", overlaps[0].Pairs[0].Second.String())
}

func TestClaims_EveryOverlappingPairOfPatternsIsListed(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID, "src/**", "docs/**")
	b := scopedTask(t, claimsTaskB, projectUID, "src/a.go", "docs/readme.md", "cmd/**")

	overlaps := domain.Claims([]domain.Task{a, b}).Overlaps

	require.Len(t, overlaps, 1)
	require.Len(t, overlaps[0].Pairs, 2)
}

func TestClaims_DisjointScopesDoNotOverlap(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID, "internal/**")
	b := scopedTask(t, claimsTaskB, projectUID, "cmd/**", "docs/*.md")

	require.Empty(t, domain.Claims([]domain.Task{a, b}).Overlaps)
}

func TestClaims_TasksOfDifferentProjectsNeverOverlap(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID, "**")
	b := scopedTask(t, claimsTaskB, claimsOther, "**")

	require.Empty(t, domain.Claims([]domain.Task{a, b}).Overlaps)
}

func TestClaims_ATaskWithNoScopeClaimsNothing(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID)
	b := scopedTask(t, claimsTaskB, projectUID, "**")

	require.Empty(t, domain.Claims([]domain.Task{a, b}).Overlaps)
}

func TestClaims_ADoneOrACancelledTaskHoldsNoClaim(t *testing.T) {
	for _, state := range []domain.TaskState{domain.TaskStateDone, domain.TaskStateCancelled} {
		t.Run(string(state), func(t *testing.T) {
			finished := walkTask(t, goalTaskWithScope(t, claimsTaskA, "internal/**"), state)
			open := scopedTask(t, claimsTaskB, projectUID, "internal/**")

			require.Empty(t, domain.Claims([]domain.Task{finished, open}).Overlaps)
		})
	}
}

func TestClaims_EveryOtherStateStillHoldsItsClaim(t *testing.T) {
	for _, state := range []domain.TaskState{domain.TaskStateReady, domain.TaskStateActive, domain.TaskStateVerifying, domain.TaskStateChangesRequested, domain.TaskStateVerified, domain.TaskStateFrozen, domain.TaskStateDeferred} {
		t.Run(string(state), func(t *testing.T) {
			holding := walkTask(t, goalTaskWithScope(t, claimsTaskA, "internal/**"), state)
			open := scopedTask(t, claimsTaskB, projectUID, "internal/**")

			require.Len(t, domain.Claims([]domain.Task{holding, open}).Overlaps, 1)
		})
	}
}

func TestClaims_AResearchTaskDoesNotClaimFilesOfTheRepository(t *testing.T) {
	research, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, scopedContract(t, "internal/**"), at)
	require.NoError(t, err)
	code := scopedTask(t, claimsTaskB, projectUID, "internal/**")

	require.Empty(t, domain.Claims([]domain.Task{research, code}).Overlaps)
}

func TestClaims_ThreeTasksGiveOneOverlapPerPairInOrderOfId(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID, "src/**")
	b := scopedTask(t, claimsTaskB, projectUID, "src/x/**")
	c := scopedTask(t, claimsTaskC, projectUID, "src/x/y.go", "lib/**")

	overlaps := domain.Claims([]domain.Task{c, a, b}).Overlaps

	require.Len(t, overlaps, 3)
	require.Equal(t, [][2]domain.TaskID{{a.ID(), b.ID()}, {a.ID(), c.ID()}, {b.ID(), c.ID()}}, [][2]domain.TaskID{
		{overlaps[0].First, overlaps[0].Second}, {overlaps[1].First, overlaps[1].Second}, {overlaps[2].First, overlaps[2].Second},
	})
}

func scopedContract(t *testing.T, scope ...string) domain.Contract {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Scoped", Objective: "It works.", Criteria: []string{"It passes.", "It stays passing."}, Scope: scope})
	require.NoError(t, err)
	return contract
}

func goalTaskWithScope(t *testing.T, id string, scope ...string) domain.Task {
	t.Helper()
	identity, err := domain.ParseTaskID(id)
	require.NoError(t, err)
	task, _, err := domain.CreateGoalTask(identity, projectOf(t), goalID(t), nil, domain.RoleBuilder, domain.KindCode, domain.SizeM, 0, scopedContract(t, scope...), at)
	require.NoError(t, err)
	return task
}

func TestClaims_TwoPlainFilesOverlapOnlyWhenTheyAreTheSameFile(t *testing.T) {
	same := domain.Claims([]domain.Task{scopedTask(t, claimsTaskA, projectUID, "src/x.go", "src/y.go"), scopedTask(t, claimsTaskB, projectUID, "src/z.go", "src/y.go")})
	apart := domain.Claims([]domain.Task{scopedTask(t, claimsTaskA, projectUID, "src/x.go"), scopedTask(t, claimsTaskB, projectUID, "src/z.go")})

	require.Len(t, same.Overlaps, 1)
	require.Len(t, same.Overlaps[0].Pairs, 1)
	require.Equal(t, "src/y.go", same.Overlaps[0].Pairs[0].First.String())
	require.Empty(t, apart.Overlaps)
}
