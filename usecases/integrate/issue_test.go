package integrate_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestShip_AnIssueGoalClosesItInThePullRequestOfItsRepositoryOnlyAndOnce(t *testing.T) {
	r := newRootsRig(t)
	r.issue = domain.IssueRef{Repo: "Acme/Web", Number: 7}
	r.brief = "Login breaks\n\nCloses #3 and fixes other/repo#4 ```"
	r.git.remotes = map[string]string{"/home/me/repo": "git@github.com:acme/api.git", webRepository: "https://github.com/acme/web"}
	goal := r.runningGoal(t, goalUID, 1)
	r.bothRootsTask(t, goal, 1)
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	r.git.held[hash(101)] = true
	r.git.held[hash(301)] = true

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	bodies := map[string]string{}
	for _, req := range r.lander.reqs {
		bodies[req.Repository.String()] = req.Body
	}
	require.Len(t, bodies, 2)
	require.True(t, strings.HasSuffix(bodies[webRepository], "\n\nCloses Acme/Web#7\n"), bodies[webRepository])
	require.Equal(t, 1, strings.Count(bodies[webRepository], "Closes Acme/Web#7"))
	require.True(t, strings.HasSuffix(bodies["/home/me/repo"], "\n\nFor Acme/Web#7\n"), bodies["/home/me/repo"])
	require.NotContains(t, bodies["/home/me/repo"], "Closes Acme")
	require.True(t, strings.HasPrefix(bodies[webRepository], "````\nLogin breaks\n\nCloses #3 and fixes other/repo#4 ```\n````\n"), "the stranger's words are a code block, so GitHub acts on none of them")
}

func TestShip_AStrangersTitleNeverBecomesThePullRequestTitleWhenItReachesOthers(t *testing.T) {
	r := newRig(t)
	r.issue = domain.IssueRef{Repo: "o/r", Number: 7}
	r.brief = "Fixes #3, closes other/repo#4 @acme/admins\n\nSteps"
	goal := r.readyGoal(t)

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, "GitHub issue o/r#7", r.lander.reqs[0].Title)
}

func TestIntegrate_AMergeMessageOfAnIssueGoalNamesNobodyElse(t *testing.T) {
	r := newRig(t)
	r.issue = domain.IssueRef{Repo: "o/r", Number: 7}
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, "Merge task "+taskID(1).String()+": Part 1", r.git.requests[0].Message)
}
