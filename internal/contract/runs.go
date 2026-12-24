package contract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func approvalRequest(id, toolUse string) domain.ApprovalRequest {
	return domain.ApprovalRequest{ID: domain.ApprovalID(id), ToolUseID: toolUse, Tool: "Bash", Input: []byte(`{"command":"rm -rf build"}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}
}

func startRun(t *testing.T, id string) (domain.Run, []domain.Event) {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/" + id)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	return domain.StartRunInSession(runID, "erlich", workspace, model, 200000, false, "", false, at)
}

func startRunIn(t *testing.T, id string, session domain.SessionID, resumes bool) (domain.Run, []domain.Event) {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/" + id)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	return domain.StartRunInSession(runID, "erlich", workspace, model, 0, false, session, resumes, at)
}

func liveRun(t *testing.T, id string) (domain.Run, []domain.Event) {
	t.Helper()
	r, events := startRun(t, id)
	r, more, err := r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332", Tools: []string{"Bash"}, PermissionMode: "default"}, at)
	require.NoError(t, err)
	return r, append(events, more...)
}

func Runs(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"an empty store has no runs and sequence zero":                       noRuns,
		"an unknown run is not found":                                        unknownRun,
		"a saved run comes back as it was, approvals and all":                runRoundTrip,
		"a run keeps its session and whether it opened it":                   runSession,
		"a detached run keeps its flag and its started event carries it":     detachedRun,
		"saving again replaces the run and its approvals":                    runReplaced,
		"runs are listed in the order they were started with their sequence": runsListed,
		"a run's history holds only its own events, in order, from a cursor": runHistory,
		"a run saved without events leaves the sequence alone":               runWithoutEvents,
		"the history of an unknown run is empty":                             emptyHistory,
		"every event type survives the store and comes back equal":           everyEvent,
	}
	runsReads(t, newStore)
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func noRuns(t *testing.T, newStore StoreFactory) {
	snap, err := newStore(t).Runs(t.Context())

	require.NoError(t, err)
	require.Empty(t, snap.Runs)
	require.Zero(t, snap.AsOf)
}

func unknownRun(t *testing.T, newStore StoreFactory) {
	_, err := newStore(t).GetRun(t.Context(), "6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func busy(t *testing.T, id string) (domain.Run, []domain.Event) {
	t.Helper()
	r, events := liveRun(t, id)
	r, more, err := r.OpenApproval(approvalRequest("11111111-1111-4111-8111-111111111111", "toolu_a"), at)
	require.NoError(t, err)
	events = append(events, more...)
	r, more, err = r.OpenApproval(approvalRequest("22222222-2222-4222-8222-222222222222", "toolu_b"), at)
	require.NoError(t, err)
	events = append(events, more...)
	r, more, err = r.DecideApproval("11111111-1111-4111-8111-111111111111", domain.ApprovalAllowed, "ok", at)
	require.NoError(t, err)
	r, _, err = r.TurnStarted()
	require.NoError(t, err)
	return r, append(events, more...)
}

func runRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r, events := busy(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, s.SaveRun(t.Context(), r, events...))

	got, err := s.GetRun(t.Context(), r.ID())

	require.NoError(t, err)
	require.Equal(t, r, got)
	require.True(t, got.Waiting())
	require.Equal(t, `{"command":"rm -rf build"}`, string(got.OpenApprovals()[0].Input()))
	require.Equal(t, domain.CauseRuntimeAsk, got.OpenApprovals()[0].Cause())
}

func runSession(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)
	opening, openEvents := startRunIn(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", session, false)
	later, laterEvents := startRunIn(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", session, true)
	require.NoError(t, s.SaveRun(t.Context(), opening, openEvents...))
	require.NoError(t, s.SaveRun(t.Context(), later, laterEvents...))

	for _, want := range []domain.Run{opening, later} {
		got, err := s.GetRun(t.Context(), want.ID())
		require.NoError(t, err)
		require.Equal(t, want, got)
		require.Equal(t, session, got.Session())
	}
	snap, err := s.Runs(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Run{opening, later}, snap.Runs)
}

func detachedRun(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)
	runID, err := domain.ParseRunID("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/research-1")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	detached, events := domain.StartDetachedRunInSession(runID, "laurie", workspace, model, 0, true, session, at)
	require.NoError(t, s.SaveRun(t.Context(), detached, events...))

	got, err := s.GetRun(t.Context(), runID)
	history, historyErr := s.RunHistory(t.Context(), runID, 0, 10)

	require.NoError(t, err)
	require.True(t, got.Detached())
	require.Equal(t, detached, got)
	require.NoError(t, historyErr)
	require.Equal(t, events[0], history[0].Event)
	plain, _ := startRun(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	require.False(t, plain.Detached())
}

func runReplaced(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r, events := busy(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, s.SaveRun(t.Context(), r, events...))
	r, more, err := r.Stop(domain.ProcessExit{Code: 0, Swept: 1}, at)
	require.NoError(t, err)
	require.NoError(t, s.SaveRun(t.Context(), r, more...))

	got, err := s.GetRun(t.Context(), r.ID())

	require.NoError(t, err)
	require.Equal(t, r, got)
	require.Equal(t, domain.RunStateEnded, got.State())
	require.Empty(t, got.OpenApprovals())
	require.Len(t, got.Approvals(), 2)
	require.Empty(t, got.Approvals()[1].Input())
}

func runsListed(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, firstEvents := startRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	second, secondEvents := startRun(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	require.NoError(t, s.SaveRun(t.Context(), first, firstEvents...))
	require.NoError(t, s.SaveRun(t.Context(), second, secondEvents...))
	first, more, err := first.InitValidated(domain.RuntimeInit{}, at)
	require.NoError(t, err)
	require.NoError(t, s.SaveRun(t.Context(), first, more...))

	snap, err := s.Runs(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.Run{first, second}, snap.Runs)
	require.EqualValues(t, 3, snap.AsOf)
}

func runHistory(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, aEvents := liveRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	b, bEvents := liveRun(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	require.NoError(t, s.SaveRun(t.Context(), a, aEvents[:1]...))
	require.NoError(t, s.SaveRun(t.Context(), b, bEvents[:1]...))
	require.NoError(t, s.SaveRun(t.Context(), a, aEvents[1:]...))
	require.NoError(t, s.SaveRun(t.Context(), b, bEvents[1:]...))

	all, err := s.RunHistory(t.Context(), a.ID(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, []feed.Entry{{Seq: 1, Event: aEvents[0]}, {Seq: 3, Event: aEvents[1]}}, all)

	rest, err := s.RunHistory(t.Context(), a.ID(), 1, 10)
	require.NoError(t, err)
	require.Equal(t, []feed.Entry{{Seq: 3, Event: aEvents[1]}}, rest)

	limited, err := s.RunHistory(t.Context(), b.ID(), 0, 1)
	require.NoError(t, err)
	require.Equal(t, []feed.Entry{{Seq: 2, Event: bEvents[0]}}, limited)
}

func runWithoutEvents(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r, _ := startRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")

	require.NoError(t, s.SaveRun(t.Context(), r))

	snap, err := s.Runs(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Run{r}, snap.Runs)
	require.Zero(t, snap.AsOf)
}

func emptyHistory(t *testing.T, newStore StoreFactory) {
	history, err := newStore(t).RunHistory(t.Context(), "6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", 0, 10)

	require.NoError(t, err)
	require.Empty(t, history)
}

func everyEvent(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	var personaEvents, runEvents []domain.Event
	for _, e := range SampleEvents(t) {
		if _, ok := domain.RunOf(e); ok {
			runEvents = append(runEvents, e)
		} else {
			personaEvents = append(personaEvents, e)
		}
	}
	require.NoError(t, s.Save(t.Context(), team(t, 1)[0], personaEvents...))
	require.NoError(t, s.SaveRun(t.Context(), SampleRun(t), runEvents...))

	got, err := s.After(t.Context(), 0, 1000)

	require.NoError(t, err)
	require.Len(t, got, len(personaEvents)+len(runEvents))
	for i, e := range append(personaEvents, runEvents...) {
		require.Equal(t, e, got[i].Event, e.EventName())
	}
}
