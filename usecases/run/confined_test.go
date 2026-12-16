package run_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func confinedRun(t *testing.T, id string) domain.Run {
	t.Helper()
	return seededRun(t, id, "erlich", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	})
}

func TestResume_AConfinedRunResumesConfinedInItsOwnFolder(t *testing.T) {
	r := newRig(t)
	interrupted := confinedRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.NoError(t, err)
	session := r.rt.last()
	require.False(t, session.spec.Regular)
	require.Equal(t, interrupted.Workspace().String(), session.spec.Dir)
}

func TestResume_ARunThatStartedInAnotherModeThanItWouldResumeInIsLeftInterrupted(t *testing.T) {
	r := newRig(t)
	interrupted := interruptedIn(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "/data/ws/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.False(t, interrupted.Confined())
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.ErrorIs(t, err, run.ErrPersonaChanged)
	require.NotContains(t, r.rt.calls, "start")
	require.Equal(t, "interrupted", r.view(t, interrupted.ID().String()).State)
}

func chatClaim(id string) *fakeTaskRuns {
	return &fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(id): {Chat: true, Regular: true}}}
}

func (r *rig) confined(t *testing.T, persona, prompt string) (run.RunView, *fakeSession) {
	t.Helper()
	view, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: persona, Workspace: "/data/ws/room-1-1", Prompt: prompt, Detached: true, Task: run.TaskRun{Tools: []string{}}})
	require.NoError(t, err)
	return view, r.rt.last()
}

func decideRead(t *testing.T, session *fakeSession, id, path string) run.Decision {
	t.Helper()
	decision, err := session.spec.Controller.Decide(t.Context(), run.ToolRequest{SessionID: session.id, ToolUseID: id, Tool: "Read", Input: []byte(`{"file_path":"` + path + `"}`)})
	require.NoError(t, err)
	return decision
}

func TestApprove_AConfinedRunIsRefusedEveryToolButTheGatewaysAndNeverOpensACard(t *testing.T) {
	r := newRig(t)
	view, session := r.confined(t, "erlich", "argue")
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })

	refused := settled(t, r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("pwd")))
	gateway := settled(t, r.ask(t.Context(), session, "toolu_2", domain.GatewayToolPrefix+"room_say", []byte(`{}`)))

	require.False(t, refused.Allow)
	require.Contains(t, refused.Message, "started without the tool Bash")
	require.True(t, gateway.Allow)
	require.Zero(t, countNamed(r.names(t, view.ID), "approval.opened"))
}
