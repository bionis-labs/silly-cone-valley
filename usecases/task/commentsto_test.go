package task

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type mergedPulls map[string]bool

func (m mergedPulls) Merged(address string) bool { return m[address] }

func TestCommentsTo_APullRequestKnownToBeMergedTakesThemAsANewGoal(t *testing.T) {
	const pull = "https://github.com/o/r/pull/7"
	id, err := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	subject, err := domain.ParseSubject("1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222")
	require.NoError(t, err)
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}})
	require.NoError(t, err)
	landing, err := domain.ParseLanding(id.Branch(), true, pull, "")
	require.NoError(t, err)
	done, err := domain.RestoreTask(domain.TaskSnapshot{
		ID: id, ProjectID: domain.ProjectID(id), State: domain.TaskStateDone, Persona: "jared", Attempts: 1,
		Pin: domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: subject.Commit()}}), Delivery: delivery,
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "done"}},
		Landings:  []domain.RootLanding{{Root: "repo", Landing: landing}},
		Contract:  domain.ContractRecord{Title: "Add", Objective: "add it", Criteria: []string{"added"}},
	})
	require.NoError(t, err)

	require.Equal(t, "pull_request", (&Service{}).commentsTo(done, domain.Goal{}))
	require.Equal(t, "pull_request", (&Service{pulls: mergedPulls{}}).commentsTo(done, domain.Goal{}))
	require.Equal(t, "new_goal", (&Service{pulls: mergedPulls{pull: true}}).commentsTo(done, domain.Goal{}))
}
