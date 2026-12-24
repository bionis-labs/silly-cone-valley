package mcpgateway_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type stubAmender struct {
	view     goal.GoalView
	failure  error
	proposed []domain.AmendmentInput
	ids      []string
	issue    domain.IssueRef
}

func (a *stubAmender) List(context.Context) (goal.GoalList, error) {
	return goal.GoalList{Goals: []goal.GoalView{
		{ID: "goal-1", State: "running", Brief: "Ship the docs", Issue: a.issue, Tasks: []goal.TaskProgress{{Key: "api", Title: "Write the API page", State: "ready"}}, Amendment: &goal.AmendmentView{Reason: "more pages"}},
		{ID: "goal-2", State: "shipped", Brief: "Old"},
	}}, nil
}

func (a *stubAmender) ProposeAmendment(_ context.Context, id string, in domain.AmendmentInput) (goal.GoalView, error) {
	a.ids = append(a.ids, id)
	a.proposed = append(a.proposed, in)
	return a.view, a.failure
}

type amendPersona struct {
	stubPersona
	host bool
}

func (p *amendPersona) MayAmendGoals(context.Context) bool { return p.host }

const goalAmendArgsOK = `{"goal":"goal-1","reason":"The docs need a guide page","brief":"Ship the docs and a guide","add":[{"key":"guide","title":"Write the guide","objective":"Explain setup","criteria":["Has steps"],"role":"writer","size":"S","review":{"level":"standard"},"depends_on":["api"]}],"drop":["old"]}`

func TestGoalAmendTools_OnlyTheHostGetsThemOnceTheEngineHasSomethingToCallThrough(t *testing.T) {
	box, client, _ := toolboxRig(t)
	for name, c := range map[string]struct {
		agent   func() thread.Agent
		amender bool
		want    bool
	}{
		"host":                  {func() thread.Agent { return &amendPersona{host: true} }, true, true},
		"another persona":       {func() thread.Agent { return &amendPersona{host: false} }, true, false},
		"an agent with no role": {func() thread.Agent { return &stubPersona{} }, true, false},
		"nothing wired":         {func() thread.Agent { return &amendPersona{host: true} }, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			if c.amender {
				box.WithGoalAmend(&stubAmender{})
			} else {
				box.WithGoalAmend(nil)
			}
			access, err := box.OpenPersona(t.Context(), domain.RunID("run-"+name), c.agent())

			require.NoError(t, err)
			names := toolNames(t, client, tokenOf(t, access))
			require.Equal(t, c.want, contains(names, "goal_amend"))
			require.Equal(t, c.want, contains(names, "goal_status"))
		})
	}
}

func TestGoalStatusTool_ListsOnlyGoalsThatCanStillChange(t *testing.T) {
	box, client, _ := toolboxRig(t)
	box.WithGoalAmend(&stubAmender{})
	access, err := box.OpenPersona(t.Context(), "run-1", &amendPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "goal_status", `{}`)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Contains(t, text, "Goal goal-1 (running): Ship the docs")
	require.Contains(t, text, "api: Write the API page (ready)")
	require.Contains(t, text, "A change is waiting: more pages")
	require.NotContains(t, text, "goal-2")
}

func TestGoalAmendTool_PassesTheChangeThroughAndSaysWhenItIsOnHold(t *testing.T) {
	box, client, _ := toolboxRig(t)
	amender := &stubAmender{view: goal.GoalView{ID: "goal-1", Auto: goal.AutoApprovalView{HeldUntil: time.Date(2026, 12, 20, 10, 0, 30, 0, time.UTC)}}}
	box.WithGoalAmend(amender)
	access, err := box.OpenPersona(t.Context(), "run-1", &amendPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "goal_amend", goalAmendArgsOK)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Contains(t, text, "on hold until 10:00:30")
	require.Equal(t, []string{"goal-1"}, amender.ids)
	in := amender.proposed[0]
	require.Equal(t, "The docs need a guide page", in.Reason)
	require.Equal(t, "Ship the docs and a guide", in.Brief)
	require.Equal(t, []string{"old"}, in.Drop)
	require.Len(t, in.Add, 1)
	require.Equal(t, "guide", in.Add[0].Key)
	require.Equal(t, []string{"api"}, in.Add[0].DependsOn)
}

func TestGoalAmendTool_WithoutAHoldItWaitsForTheOwner(t *testing.T) {
	box, client, _ := toolboxRig(t)
	box.WithGoalAmend(&stubAmender{view: goal.GoalView{ID: "goal-1"}})
	access, err := box.OpenPersona(t.Context(), "run-1", &amendPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "goal_amend", `{"goal":"goal-1","reason":"x","drop":["a"]}`)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Contains(t, text, "waits for the owner")
}

func TestGoalAmendTool_ARefusedChangeIsReturnedAsAnErrorTheHostCanReadAndFix(t *testing.T) {
	box, client, _ := toolboxRig(t)
	box.WithGoalAmend(&stubAmender{failure: errors.Join(domain.ErrInvalid, errors.New("task api has started"))})
	access, err := box.OpenPersona(t.Context(), "run-1", &amendPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "goal_amend", `{"goal":"goal-1","reason":"x","drop":["api"]}`)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "task api has started")
}

func TestGoalAmendTool_UnknownArgumentsAreRefused(t *testing.T) {
	box, client, _ := toolboxRig(t)
	amender := &stubAmender{}
	box.WithGoalAmend(amender)
	access, err := box.OpenPersona(t.Context(), "run-1", &amendPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "goal_amend", `{"goal":"goal-1","reason":"x","surprise":1}`)

	_, isError := resultText(t, body)
	require.True(t, isError)
	require.Empty(t, amender.ids)
}

func TestGoalStatusTool_TheBriefOfAnIssueGoalIsMarkedData(t *testing.T) {
	box, client, _ := toolboxRig(t)
	box.WithGoalAmend(&stubAmender{issue: domain.IssueRef{Repo: "o/r", Number: 7}})
	access, err := box.OpenPersona(t.Context(), "run-1", &amendPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "goal_status", `{}`)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Regexp(t, `===== ISSUE \w+ BEGIN =====\nShip the docs\n===== ISSUE \w+ END =====`, text)
}
