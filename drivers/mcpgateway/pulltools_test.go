package mcpgateway_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type stubPullWorker struct {
	allowed bool
	failure error
	asked   [][2]string
}

func (w *stubPullWorker) HostActs(context.Context) bool { return w.allowed }

func (w *stubPullWorker) SubmitOnPullRequest(_ context.Context, address, brief string) (goal.GoalView, error) {
	w.asked = append(w.asked, [2]string{address, brief})
	if w.failure != nil {
		return goal.GoalView{}, w.failure
	}
	return goal.GoalView{ID: "goal-1", State: "planning", PullRequest: address}, nil
}

type pullPersona struct {
	stubPersona
	host bool
}

func (p *pullPersona) MayWorkOnPullRequests(context.Context) bool { return p.host }

const pullWorkArgsOK = `{"address":"https://github.com/o/r/pull/12","brief":"Fix the red check."}`

func TestPullWorkTool_OnlyTheHostGetsItAndOnlyOnceTheEngineHasSomethingToCallThrough(t *testing.T) {
	box, client, _ := toolboxRig(t)

	for name, c := range map[string]struct {
		agent  func() thread.Agent
		worker bool
		want   bool
	}{
		"host":                  {func() thread.Agent { return &pullPersona{host: true} }, true, true},
		"another persona":       {func() thread.Agent { return &pullPersona{host: false} }, true, false},
		"an agent with no role": {func() thread.Agent { return &stubPersona{} }, true, false},
		"nothing wired":         {func() thread.Agent { return &pullPersona{host: true} }, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			if c.worker {
				box.WithPullWork(&stubPullWorker{})
			} else {
				box.WithPullWork(nil)
			}
			access, err := box.OpenPersona(t.Context(), domain.RunID("run-"+name), c.agent())

			require.NoError(t, err)
			require.Equal(t, c.want, contains(toolNames(t, client, tokenOf(t, access)), "pull_request_work"))
		})
	}
}

func contains(names []string, name string) bool { return slices.Contains(names, name) }

func TestPullWorkTool_WhenTheOwnerHasNotLetTheHostActNothingIsSubmittedAndTheHostIsTold(t *testing.T) {
	box, client, _ := toolboxRig(t)
	worker := &stubPullWorker{allowed: false}
	box.WithPullWork(worker)
	access, err := box.OpenPersona(t.Context(), "run-1", &pullPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "pull_request_work", pullWorkArgsOK)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "ask them instead")
	require.Empty(t, worker.asked)
}

func TestPullWorkTool_WhenTheOwnerLetsTheHostActTheCallGoesThroughAndNamesTheGoal(t *testing.T) {
	box, client, _ := toolboxRig(t)
	worker := &stubPullWorker{allowed: true}
	box.WithPullWork(worker)
	access, err := box.OpenPersona(t.Context(), "run-1", &pullPersona{host: true})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "pull_request_work", pullWorkArgsOK)

	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Contains(t, text, "goal-1")
	require.Contains(t, text, "planning")
	require.Equal(t, [][2]string{{"https://github.com/o/r/pull/12", "Fix the red check."}}, worker.asked)
}

func TestPullWorkTool_ARefusalOfTheEngineComesBackAsAMessageAndAnUnknownMemberIsRejected(t *testing.T) {
	box, client, _ := toolboxRig(t)
	worker := &stubPullWorker{allowed: true, failure: errors.Join(domain.ErrConflict, errors.New("it is not open"))}
	box.WithPullWork(worker)
	access, err := box.OpenPersona(t.Context(), "run-1", &pullPersona{host: true})
	require.NoError(t, err)
	token := tokenOf(t, access)

	_, body := call(client, token, "pull_request_work", pullWorkArgsOK)
	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "it is not open")

	_, body = call(client, token, "pull_request_work", `{"address":"x","brief":"y","force":true}`)
	_, isError = resultText(t, body)
	require.True(t, isError)
	require.Len(t, worker.asked, 1)
}

var _ mcpgateway.PullWorker = (*stubPullWorker)(nil)
