package bridges

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var fixtureAt = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func fixtureTaskID(n int) domain.TaskID {
	id, err := domain.ParseTaskID(fmt.Sprintf("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a%02x", n))
	if err != nil {
		panic(err)
	}
	return id
}

func fixtureContract(t *testing.T) domain.Contract {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	return contract
}

func fixtureProfile(t *testing.T) domain.GateProfile {
	t.Helper()
	repository, err := domain.ParseRepository("/data/repo")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	return domain.ProfileFor(domain.KindCode, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, domain.ReviewChoice{})
}

func submittedTask(t *testing.T, n int) domain.Task {
	t.Helper()
	projectID, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	goalID, err := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(fixtureTaskID(n), projectID, goalID, nil, "", domain.KindCode, domain.SizeS, 0, fixtureContract(t), fixtureAt)
	require.NoError(t, err)
	base, err := domain.ParseGitHash("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1")
	require.NoError(t, err)
	started, _, err := created.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), fixtureAt)
	require.NoError(t, err)
	subject, err := domain.ParseSubject("c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3", "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4")
	require.NoError(t, err)
	submitted, _, err := started.Submit("11111111-1111-4111-8111-111111111111", subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, fixtureAt)
	require.NoError(t, err)
	return submitted
}
