package run_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type fakeTeam struct {
	counts map[domain.Role]int
	err    error
}

func (f fakeTeam) Counts(context.Context) (map[domain.Role]int, error) { return f.counts, f.err }

var colleagueTools = []string{"mcp__scv__owner_ask", "mcp__scv__colleague_ask"}

func TestLaunch_AppendsTheDirectoryToARunThatMayAskColleagues(t *testing.T) {
	r, _, _ := knowingRig(t)
	r.svc.WithTeam(fakeTeam{counts: map[domain.Role]int{domain.RoleUX: 1}})
	req := skilledRequest()
	req.Task.Gateway = colleagueTools

	_, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	prompt := r.rt.last().spec.Prompt
	require.Contains(t, prompt, "Who else works in this office, by role.")
	require.Contains(t, prompt, "- ux (1 on the floor): ")
	require.Contains(t, prompt, "- legal (nobody yet, asking waits for a hire): ")
}

func TestLaunch_LeavesTheDirectoryOutOfARunWithoutTheColleagueTool(t *testing.T) {
	r, _, _ := knowingRig(t)
	r.svc.WithTeam(fakeTeam{counts: map[domain.Role]int{domain.RoleUX: 1}})
	req := skilledRequest()
	req.Task.Gateway = []string{"mcp__scv__review_verdict"}

	_, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	require.NotContains(t, r.rt.last().spec.Prompt, "Who else works in this office")
}

func TestLaunch_StartsWithoutCountsWhenTheTeamCannotBeRead(t *testing.T) {
	r, _, _ := knowingRig(t)
	r.svc.WithTeam(fakeTeam{err: errors.New("the roster is gone")})
	req := skilledRequest()
	req.Task.Gateway = colleagueTools

	_, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	prompt := r.rt.last().spec.Prompt
	require.Contains(t, prompt, "- ux: ")
	require.NotContains(t, prompt, "on the floor")
}

func TestResume_CarriesTheDirectoryAgain(t *testing.T) {
	r, _ := skilledRig(t)
	r.svc.WithTeam(fakeTeam{counts: map[domain.Role]int{domain.RoleUX: 2}})
	view, session := r.goLiveRegular(t)
	chat := run.TaskRun{Chat: true, Regular: true, Gateway: colleagueTools}
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): chat}})
	session.crash(137)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })

	_, err := r.svc.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	require.Contains(t, r.rt.last().spec.Prompt, "- ux (2 on the floor): ")
}
