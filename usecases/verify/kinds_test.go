package verify_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func goalTaskOf(t *testing.T, r *rig, kind domain.TaskKind, role domain.Role) domain.TaskID {
	t.Helper()
	rootBase, _ := domain.ParseGitHash("b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2")
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	goal, goalEvents := domain.SubmitGoal(goalID, r.task.ProjectID(), mustBrief(t), []domain.RootCommit{{Root: "repo", Commit: rootBase}}, at)
	require.NoError(t, r.store.SaveGoal(t.Context(), goal, goalEvents...))
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a78")
	created, _, err := domain.CreateGoalTask(id, r.task.ProjectID(), goalID, nil, role, kind, domain.SizeS, 0, r.task.Contract(), at)
	require.NoError(t, err)
	tip, _ := domain.ParseGitHash(commitA)
	started, _, err := created.Start("richard", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: tip}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit(runUID, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), submitted))
	return id
}

func TestVerify_TheReviewIsAskedForTheCategoriesOfTheKindOfTheTask(t *testing.T) {
	for name, tt := range map[string]struct {
		kind domain.TaskKind
		role domain.Role
		want []string
	}{
		"a document task":  {domain.KindDocument, domain.RoleArchitect, []string{"accuracy", "completeness", "scope", "conflicts"}},
		"a code goal task": {domain.KindCode, domain.RoleBuilder, []string{"correctness", "tests", "scope", "conflicts"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			id := goalTaskOf(t, r, tt.kind, tt.role)

			_, err := r.svc.Verify(t.Context(), id)

			require.NoError(t, err)
			require.Len(t, r.reviewer.requests, 1)
			require.Equal(t, tt.want, r.reviewer.requests[0].Gate.Categories())
		})
	}
}

func TestVerify_AStandaloneTaskIsReviewedForTheCategoriesOfCode(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, []string{"correctness", "tests", "scope", "conflicts"}, r.reviewer.requests[0].Gate.Categories())
}
