package thread_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func (r *rig) addCustom(t *testing.T, id, name string, role domain.Role, brief string) domain.Persona {
	t.Helper()
	pid, err := domain.ParsePersonaID(id)
	require.NoError(t, err)
	n, err := domain.ParseName(name)
	require.NoError(t, err)
	p := domain.NewPersona(pid, n, role)
	b, err := domain.ParsePersonaBrief(brief)
	require.NoError(t, err)
	p, _, err = p.SetBrief(b, (&env{}).Now())
	require.NoError(t, err)
	require.NoError(t, r.store.Save(t.Context(), p))
	return p
}

func (f *fakeRuns) startedInputs() []run.StartInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]run.StartInput(nil), f.started...)
}

func TestSend_TheFirstPromptIsExactlyTheOwnersTextForAPackPersonaAndForOneTheOwnerAdded(t *testing.T) {
	r := newRig(t)
	r.addCustom(t, "celeste", "Celeste", domain.RolePM, "Be brief.")

	for _, id := range []string{"erlich", "celeste"} {
		_, err := r.svc.Send(t.Context(), id, "hello there")
		require.NoError(t, err)
	}

	until(t, func() bool { return len(r.runs.startedInputs()) == 2 })
	for _, in := range r.runs.startedInputs() {
		require.Equal(t, "hello there", in.Prompt, "who the persona is reaches the run as its appended system prompt, not in the owner's message")
	}
}

type swappingRuns struct {
	*fakeRuns
	store *memory.Store
	swap  func(domain.Persona) domain.Persona
	calls int
}

func (s *swappingRuns) Start(ctx context.Context, in run.StartInput) (run.RunView, error) {
	s.calls++
	if s.calls == 1 {
		id := domain.PersonaID(in.PersonaID)
		if _, err := s.store.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) { return s.swap(p), nil, nil }); err != nil {
			return run.RunView{}, err
		}
		return run.RunView{}, run.ErrPersonaChanged
	}
	return s.fakeRuns.Start(ctx, in)
}

func TestSend_APersonaThatChangedBetweenTheReadAndTheStartIsReadAgainAndStartedWithWhatItIsNow(t *testing.T) {
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	runs := &swappingRuns{fakeRuns: newFakeRuns(), store: store, swap: func(p domain.Persona) domain.Persona {
		changed, _ := p.ChangeRole(domain.RolePM, (&env{}).Now())
		return changed
	}}
	svc := thread.New(runs, store, &env{}).WithModels(func(role domain.Role) string { return "model-of-" + role.String() })
	svc.Start()
	t.Cleanup(svc.Close)
	host, err := store.Get(t.Context(), "erlich")
	require.NoError(t, err)
	require.Equal(t, domain.RoleHost, host.Role())

	sent, err := svc.Send(t.Context(), "erlich", "hello")

	require.NoError(t, err)
	require.False(t, sent.Queued)
	require.Equal(t, 2, runs.calls)
	started := runs.startedInputs()
	require.Len(t, started, 1)
	require.Equal(t, "model-of-pm", started[0].Model)
	require.Equal(t, domain.RolePM, started[0].Expect.Role)
}

func TestSend_APersonaThatKeepsChangingIsQueuedAndNotLostAfterThreeTries(t *testing.T) {
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	runs := &alwaysChanged{fakeRuns: newFakeRuns()}
	svc := thread.New(runs, store, &env{})

	sent, err := svc.Send(t.Context(), "erlich", "hello")

	require.NoError(t, err)
	require.True(t, sent.Queued)
	require.Equal(t, 3, runs.attempts)
}

type alwaysChanged struct {
	*fakeRuns
	attempts int
}

func (a *alwaysChanged) Start(context.Context, run.StartInput) (run.RunView, error) {
	a.attempts++
	return run.RunView{}, run.ErrPersonaChanged
}

func TestSend_ClearStopsThePersonasLiveChatAndStartsANewConversationWithoutSendingIt(t *testing.T) {
	r := newRig(t)
	r.addCustom(t, "celeste", "Celeste", domain.RolePM, "")
	first, err := r.svc.Send(t.Context(), "celeste", "remember plum")
	require.NoError(t, err)

	cleared, err := r.svc.Send(t.Context(), "celeste", "  /Clear")

	require.NoError(t, err)
	require.Equal(t, thread.Sent{}, cleared)
	require.Equal(t, []string{first.RunID}, r.runs.stopped)
	require.Equal(t, []string{"celeste"}, r.runs.renewed)
	require.Len(t, r.runs.startedInputs(), 1)
	require.Empty(t, r.runs.sentTexts())
	require.Empty(t, r.queued(t, "celeste"))
	_, err = r.svc.Send(t.Context(), "celeste", "/clear")
	require.NoError(t, err)
	require.Len(t, r.runs.stopped, 1, "with no live chat nothing is stopped")
	require.Equal(t, []string{"celeste", "celeste"}, r.runs.renewed)
}

func TestSend_ClearLeavesARunThatIsNotTheChatAloneAndSaysThePersonaIsBusy(t *testing.T) {
	r := newRig(t)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "task-run", State: "live"}})

	_, err := r.svc.Send(t.Context(), "erlich", "/clear")

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.runs.stopped)
	require.Empty(t, r.runs.renewed)
}

func TestSend_ResumeIsRefusedBeforeAnythingAndEveryOtherSlashCommandIsSentAsTyped(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Send(t.Context(), "erlich", "/resume abc")

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "New conversation")
	require.Empty(t, r.runs.startedInputs())
	require.Empty(t, r.queued(t, "erlich"))
	_, err = r.svc.Send(t.Context(), "erlich", "/compact")
	require.NoError(t, err)
	_, err = r.svc.Send(t.Context(), "erlich", "/review the diff")
	require.NoError(t, err)
	require.Equal(t, []string{"/compact"}, r.runs.startedTexts())
	require.Len(t, r.runs.sentTexts(), 1)
	require.Contains(t, r.runs.sentTexts()[0], "/review the diff")
}

func TestSend_AnIdleChatFromBeforeTheTeamChangedEndsAndTheMessageStartsANewSession(t *testing.T) {
	r := newRig(t)
	first, err := r.svc.Send(t.Context(), "erlich", "hello")
	require.NoError(t, err)
	r.svc.TeamChanged()

	second, err := r.svc.Send(t.Context(), "erlich", "who can build this?")

	require.NoError(t, err)
	require.False(t, second.Queued)
	require.NotEqual(t, first.RunID, second.RunID)
	require.Equal(t, []string{first.RunID}, r.runs.stopped)
	require.Equal(t, "who can build this?", r.runs.started[1].Prompt)
	require.Empty(t, r.runs.sent)
}

func TestSend_AChatIsKeptWhileItRepliesOrWhenItStartedAfterTheTeamChanged(t *testing.T) {
	r := newRig(t)
	for name, live := range map[domain.PersonaID]run.LiveRun{
		"erlich":  {RunView: run.RunView{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", State: "live", TurnRunning: true}, Chat: true, TakesMessages: true},
		"richard": {RunView: run.RunView{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2", State: "live", StartedAt: r.clock.Now().Add(time.Hour)}, Chat: true, TakesMessages: true},
		"dinesh":  {RunView: run.RunView{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa3", State: "live"}, TakesMessages: true},
	} {
		r.runs.live[name] = live
		r.svc.TeamChanged()

		sent, err := r.svc.Send(t.Context(), name.String(), "one more thing")

		require.NoError(t, err)
		require.Equal(t, live.ID, sent.RunID, name)
	}
	require.Empty(t, r.runs.stopped)
	require.Empty(t, r.runs.started)
}

func TestSend_AChatWithSomethingRunningInTheBackgroundIsNotRestartedForANewTeam(t *testing.T) {
	r := newRig(t)
	live := run.LiveRun{RunView: run.RunView{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", State: "live"}, Chat: true, TakesMessages: true, Background: []domain.BackgroundWork{{ID: "b1"}}}
	r.runs.live["erlich"] = live
	r.svc.TeamChanged()

	sent, err := r.svc.Send(t.Context(), "erlich", "is the server up?")

	require.NoError(t, err)
	require.Equal(t, live.ID, sent.RunID)
	require.Empty(t, r.runs.stopped)
}
