package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func submitted(t *testing.T, text string) domain.Goal {
	t.Helper()
	brief, err := domain.ParseBrief(text)
	require.NoError(t, err)
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	goal, _ := domain.SubmitGoal(goalID(t), project, brief, nil, at)
	return goal
}

func TestSubmitGoal_TheBranchIsTheStartOfTheBriefInShortWordsWithNoHash(t *testing.T) {
	cases := map[string]string{
		"Move the Bionis brand kit and the PDF report library into _ops, so any partner who clones it can build": "scv/move-the-bionis-brand-kit-and",
		"In alcance, make each project's four settings editable on screen":                                       "scv/in-alcance-make-each-project",
		"Añadir límite de peticiones\nsecond line is ignored":                                                    "scv/anadir-limite-de-peticiones",
		"  Fix: the login (again)!  ":                                                                            "scv/fix-the-login-again",
		"???":                                                                                                    "scv/goal-" + goalUID,
	}
	for brief, want := range cases {
		require.Equal(t, want, submitted(t, brief).Branch().String(), brief)
	}
}

func TestSubmitGoalAvoiding_ABranchAnotherGoalHoldsGetsTheNextNumber(t *testing.T) {
	brief, err := domain.ParseBrief("Add a rate limit")
	require.NoError(t, err)
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	first, err := domain.ParseBranch("scv/add-a-rate-limit")
	require.NoError(t, err)
	second, err := domain.ParseBranch("scv/add-a-rate-limit-2")
	require.NoError(t, err)

	goal, _ := domain.SubmitGoalAvoiding(goalID(t), project, brief, nil, at, []domain.Branch{first, second})

	require.Equal(t, "scv/add-a-rate-limit-3", goal.Branch().String())
}

func TestRestoreGoal_AGoalWithoutAStoredBranchKeepsTheBranchMadeFromItsID(t *testing.T) {
	snapshot := submitted(t, "Add a rate limit").Snapshot()
	snapshot.Branch = ""

	restored, err := domain.RestoreGoal(snapshot)

	require.NoError(t, err)
	require.Equal(t, "scv/goal-"+goalUID, restored.Branch().String())
}

func TestRestoreGoal_ABranchThatGitCannotUseIsRefused(t *testing.T) {
	snapshot := submitted(t, "Add a rate limit").Snapshot()
	snapshot.Branch = "scv/has space"

	_, err := domain.RestoreGoal(snapshot)

	require.Error(t, err)
}
