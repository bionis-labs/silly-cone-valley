package run_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func parkedRun(t *testing.T, r *rig, n int, persona domain.PersonaID, workspace string, finish func(domain.Run) (domain.Run, []domain.Event, error)) domain.RunID {
	t.Helper()
	ws, err := domain.ParseWorkspace("/data/ws/" + workspace)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	started, events := domain.StartRunInSession(domain.RunID(uuidOf(n)), persona, ws, model, 0, false, "", false, metricsEpoch)
	require.NoError(t, r.store.SaveRun(t.Context(), started, events...))
	live, events, err := started.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, metricsEpoch)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveRun(t.Context(), live, events...))
	if finish != nil {
		next, events, err := finish(live)
		require.NoError(t, err)
		require.NoError(t, r.store.SaveRun(t.Context(), next, events...))
	}
	return started.ID()
}

func stateOfRun(t *testing.T, r *rig, id domain.RunID) (domain.RunState, domain.Outcome) {
	t.Helper()
	got, err := r.store.GetRun(t.Context(), id)
	require.NoError(t, err)
	return got.State(), got.EndedAs()
}

func TestReplaceParked_EndsTheChatRunsOfOnePersonaThatNobodyIsUsingAndNothingElse(t *testing.T) {
	r := newRig(t)
	drain := func(x domain.Run) (domain.Run, []domain.Event, error) { return x.Drain(metricsEpoch) }
	crash := func(x domain.Run) (domain.Run, []domain.Event, error) {
		return x.Interrupted(domain.InterruptEngineRestart, metricsEpoch)
	}
	stop := func(x domain.Run) (domain.Run, []domain.Event, error) {
		return x.Stop(domain.ProcessExit{}, metricsEpoch)
	}
	hibernatedChat := parkedRun(t, r, 1, "erlich", "chat-1", drain)
	interruptedChat := parkedRun(t, r, 2, "erlich", "chat-2", crash)
	parkedTask := parkedRun(t, r, 3, "erlich", "task-3", drain)
	otherPersona := parkedRun(t, r, 4, "dinesh", "chat-4", drain)
	newest := parkedRun(t, r, 5, "erlich", "chat-5", nil)
	finished := parkedRun(t, r, 6, "erlich", "chat-6", stop)
	chat := func(v run.RunView) bool {
		return strings.HasPrefix(v.Workspace[strings.LastIndex(v.Workspace, "/")+1:], "chat-")
	}

	replaced, err := r.svc.ReplaceParked(t.Context(), "erlich", newest, chat)

	require.NoError(t, err)
	require.ElementsMatch(t, []domain.RunID{hibernatedChat, interruptedChat}, replaced)
	for _, id := range []domain.RunID{hibernatedChat, interruptedChat} {
		state, outcome := stateOfRun(t, r, id)
		require.Equal(t, domain.RunStateEnded, state)
		require.Equal(t, domain.OutcomeReplaced, outcome)
	}
	state, _ := stateOfRun(t, r, parkedTask)
	require.Equal(t, domain.RunStateHibernated, state, "a run that is not a conversation is left for whoever holds it")
	state, _ = stateOfRun(t, r, otherPersona)
	require.Equal(t, domain.RunStateHibernated, state, "another persona's conversation is not ours to end")
	state, _ = stateOfRun(t, r, newest)
	require.Equal(t, domain.RunStateLive, state, "the new run is never replaced")
	_, outcome := stateOfRun(t, r, finished)
	require.Equal(t, domain.OutcomeStopped, outcome, "a run that already ended keeps how it ended")

	again, err := r.svc.ReplaceParked(t.Context(), "erlich", newest, chat)
	require.NoError(t, err)
	require.Empty(t, again)
	history, err := r.svc.History(t.Context(), "erlich", 0, 50)
	require.NoError(t, err)
	var replacedOnes int
	for _, v := range history.Runs {
		if v.EndedAs == string(domain.OutcomeReplaced) {
			replacedOnes++
		}
	}
	require.Equal(t, 2, replacedOnes, "the desk's history says why they ended")
}

func TestReplaceParked_ADeskAfterItListsOnlyTheLiveRun(t *testing.T) {
	r := newRig(t)
	drain := func(x domain.Run) (domain.Run, []domain.Event, error) { return x.Drain(metricsEpoch) }
	for n := 1; n <= 3; n++ {
		parkedRun(t, r, n, "erlich", "chat-"+uuidOf(n), drain)
	}
	newest := parkedRun(t, r, 4, "erlich", "chat-"+uuidOf(4), nil)

	desk, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, desk.Runs, 4)
	_, err = r.svc.ReplaceParked(t.Context(), "erlich", newest, func(run.RunView) bool { return true })
	require.NoError(t, err)

	desk, err = r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, desk.Runs, 1)
	require.Equal(t, newest.String(), desk.Runs[0].ID)
}

func TestReplaceParked_TheRunTheCallerNamesIsNeverEndedWhateverItsState(t *testing.T) {
	r := newRig(t)
	drain := func(x domain.Run) (domain.Run, []domain.Event, error) { return x.Drain(metricsEpoch) }
	older := parkedRun(t, r, 1, "erlich", "chat-1", drain)
	named := parkedRun(t, r, 2, "erlich", "chat-2", drain)

	replaced, err := r.svc.ReplaceParked(t.Context(), "erlich", named, func(run.RunView) bool { return true })

	require.NoError(t, err)
	require.Equal(t, []domain.RunID{older}, replaced)
	state, _ := stateOfRun(t, r, named)
	require.Equal(t, domain.RunStateHibernated, state)
}
