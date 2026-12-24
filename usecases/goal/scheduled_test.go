package goal_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
)

func TestSubmitScheduled_TheSameIdNeverMakesASecondGoal(t *testing.T) {
	r := newRig(t)
	id := domain.GoalID("0a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a09")
	schedule := domain.ScheduleID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01")

	require.NoError(t, r.svc.SubmitScheduled(t.Context(), id, r.project.ID(), "Fix the errors", "", schedule))
	require.NoError(t, r.svc.SubmitScheduled(t.Context(), id, r.project.ID(), "Fix the errors again", "", schedule))

	views, err := r.svc.List(t.Context())
	require.NoError(t, err)
	require.Len(t, views.Goals, 1)
	require.Equal(t, schedule.String(), views.Goals[0].Schedule)
	require.Equal(t, "Fix the errors", views.Goals[0].Brief)
	unfinished := func(except domain.GoalID) int {
		n, err := r.svc.UnfinishedScheduled(t.Context(), schedule, except)
		require.NoError(t, err)
		return n
	}
	require.Equal(t, 1, unfinished(""))
	require.Zero(t, unfinished(id))
	_, err = r.svc.Cancel(t.Context(), id.String())
	require.NoError(t, err)
	require.Zero(t, unfinished(""))
}

func TestAScheduledGoalKeepsItsSamplesOutOfThePullRequestAndSaysWhoStartedIt(t *testing.T) {
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "Errors", Project: "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", Every: 5, Path: "/var/log/errors.jsonl",
		Rules: []domain.ScheduleRuleInput{{Measure: "count", Op: ">=", Number: 1}}, Action: "goal", Instructions: "Fix them."})
	require.NoError(t, err)
	made, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, at)
	const token = "abcdefghij0123456789TOKEN"
	brief, data, err := domain.FrameScheduleRun(made, domain.ScheduleRun{Reading: domain.ScheduleReading{
		Rules: []domain.RuleReading{{Value: 1, Known: true, Holds: true}}, Samples: []string{"user ana@example.com sent Bearer " + token},
	}}, func() string { return "0a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a09" })
	require.NoError(t, err)
	parsed, err := domain.ParseBrief(brief)
	require.NoError(t, err)
	g, _ := domain.SubmitScheduledGoal("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", parsed, nil, made.ID(), at, nil)
	g = g.WithCheckLogs(domain.CheckLogs(data))

	prompt := goal.BuildHostPrompt(g, "Demo", nil, goal.RepoSummary{}, nil, nil, nil)
	body := land.BuildGoalBody(g, nil, nil, nil)

	require.Contains(t, prompt, `Goal, started by the schedule "Errors" (its instructions are the goal):`)
	require.NotContains(t, prompt, "Goal, written by the owner")
	require.Contains(t, prompt, "ana@example.com")
	require.Less(t, strings.Index(prompt, "Fix them."), strings.Index(prompt, "ana@example.com"))
	require.Contains(t, body, "Fix them.")
	require.NotContains(t, body, "ana@example.com")
	for _, text := range []string{prompt, body, brief, data} {
		require.NotContains(t, text, token)
	}
}

func TestHasProject_AnUnknownProjectIsNotThereAndThatIsNoError(t *testing.T) {
	r := newRig(t)

	there, err := r.svc.HasProject(t.Context(), r.project.ID())
	require.NoError(t, err)
	require.True(t, there)
	there, err = r.svc.HasProject(t.Context(), "11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	require.False(t, there)
}
