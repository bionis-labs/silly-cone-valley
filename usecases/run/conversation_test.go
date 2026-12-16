package run_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (r *rig) conversationOf(t *testing.T, persona string) domain.SessionID {
	t.Helper()
	p, err := r.store.Get(t.Context(), domain.PersonaID(persona))
	require.NoError(t, err)
	return p.Conversation()
}

func (r *rig) finishFirstTurn(t *testing.T, persona string) (run.RunView, *fakeSession) {
	t.Helper()
	view, s := r.goLive(t, persona)
	s.emit(run.Context{Tokens: 1000}, run.TurnCompleted{TerminalReason: "completed"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return !v.TurnRunning })
	return view, s
}

func TestConversation_APersonasFirstRunOpensASessionAndTheNextRunResumesItInAnotherFolder(t *testing.T) {
	r := newRig(t)

	first, firstSession := r.finishFirstTurn(t, "dinesh")

	require.False(t, firstSession.spec.Resume, "the first process of a conversation opens the session")
	require.NotEmpty(t, firstSession.spec.Session)
	require.NotEqual(t, first.ID, firstSession.spec.Session, "the session is the persona's, not the run's")
	eventually.Until(t, func() bool { return r.conversationOf(t, "dinesh").String() == firstSession.spec.Session }, 5*time.Second, 5*time.Millisecond)

	require.NoError(t, r.svc.Stop(t.Context(), first.ID))
	second, secondSession := r.start(t, "dinesh", "next task")

	require.True(t, secondSession.spec.Resume, "later processes resume the conversation")
	require.Equal(t, firstSession.spec.Session, secondSession.spec.Session)
	require.NotEqual(t, first.ID, second.ID)
	require.Equal(t, second.ID, secondSession.spec.ID, "the engine still keys the run by its own id")
	require.NotEqual(t, firstSession.spec.Dir, secondSession.spec.Dir)
}

func TestConversation_ARunThatNeverCompletedATurnLeavesNothingToResume(t *testing.T) {
	r := newRig(t)
	first, firstSession := r.start(t, "dinesh", "hello")
	firstSession.crash(1)
	r.waitFor(t, first.ID, func(v run.RunView) bool { return v.State == "ended" })
	require.Empty(t, r.conversationOf(t, "dinesh"))

	_, secondSession := r.start(t, "dinesh", "again")

	require.False(t, secondSession.spec.Resume)
	require.NotEqual(t, firstSession.spec.Session, secondSession.spec.Session)
}

func TestConversation_AFirstTurnThatFailedBeforeTheModelAnsweredMakesNoSessionToResume(t *testing.T) {
	r := newRig(t)
	view, s := r.goLive(t, "dinesh")
	s.emit(run.TurnCompleted{IsError: true, TerminalReason: "error"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return !v.TurnRunning })

	require.Empty(t, r.conversationOf(t, "dinesh"))
}

func TestConversation_ARunCutOffAfterTheModelAnsweredOnceStillLeavesTheConversationToResume(t *testing.T) {
	r := newRig(t)
	view, s := r.goLive(t, "dinesh")
	s.emit(run.Context{Tokens: 1000})
	eventually.Until(t, func() bool { return r.conversationOf(t, "dinesh") != "" }, 5*time.Second, 5*time.Millisecond)

	require.NoError(t, r.svc.Stop(t.Context(), view.ID))
	_, next := r.start(t, "dinesh", "what did you do?")

	require.True(t, next.spec.Resume, "a builder stopped by the engine right after it submitted is still remembered")
	require.Equal(t, s.spec.Session, next.spec.Session)
}

func TestConversation_PersonasKeepSeparateSessions(t *testing.T) {
	r := newRig(t)

	_, dinesh := r.finishFirstTurn(t, "dinesh")
	_, gilfoyle := r.finishFirstTurn(t, "gilfoyle")

	require.NotEqual(t, dinesh.spec.Session, gilfoyle.spec.Session)
	eventually.Until(t, func() bool { return r.conversationOf(t, "gilfoyle").String() == gilfoyle.spec.Session }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, dinesh.spec.Session, r.conversationOf(t, "dinesh").String())
}

func TestNewConversation_TheNextRunOpensAFreshSessionAndTheOldOneIsLeftAlone(t *testing.T) {
	r := newRig(t)
	first, firstSession := r.finishFirstTurn(t, "erlich")
	eventually.Until(t, func() bool { return r.conversationOf(t, "erlich") != "" }, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, r.svc.Stop(t.Context(), first.ID))

	require.NoError(t, r.svc.NewConversation(t.Context(), "erlich"))
	require.Empty(t, r.conversationOf(t, "erlich"))
	_, secondSession := r.start(t, "erlich", "fresh start")

	require.False(t, secondSession.spec.Resume)
	require.NotEqual(t, firstSession.spec.Session, secondSession.spec.Session)
	require.NoError(t, r.svc.NewConversation(t.Context(), "bighead"), "a persona with no conversation has nothing to end")
}

func TestNewConversation_RefusesWhileThePersonaHasALiveRun(t *testing.T) {
	r := newRig(t)
	r.finishFirstTurn(t, "erlich")
	eventually.Until(t, func() bool { return r.conversationOf(t, "erlich") != "" }, 5*time.Second, 5*time.Millisecond)
	before := r.conversationOf(t, "erlich")

	err := r.svc.NewConversation(t.Context(), "erlich")

	require.ErrorIs(t, err, run.ErrPersonaBusy)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, before, r.conversationOf(t, "erlich"))
	require.ErrorIs(t, r.svc.NewConversation(t.Context(), "nobody-here"), domain.ErrNotFound)
}

func TestTurn_TheConversationSizeOfTheLastCallIsKeptWithTheTurnAndCompactionIsRecorded(t *testing.T) {
	r := newRig(t)
	view, s := r.goLive(t, "dinesh")

	s.emit(run.Context{Tokens: 40000}, run.Context{Tokens: 52000}, run.Status{Kind: run.StatusCompacted, Tokens: 150000, Detail: "auto"}, run.TurnCompleted{TerminalReason: "completed"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return !v.TurnRunning })

	var context int
	for _, e := range eventsOf[domain.RunTurnCompleted](r.history(t, view.ID)) {
		context = e.Context
	}
	require.Equal(t, 52000, context)
	compacted := eventsOf[domain.RunCompacted](r.history(t, view.ID))
	require.Len(t, compacted, 1)
	require.Equal(t, domain.RunCompacted{RunScope: compacted[0].RunScope, Result: domain.CompactionDone, PreTokens: 150000, Detail: "auto", At: compacted[0].At}, compacted[0])
}

func TestConversation_WhenBuildersStartEachTaskFreshTheirChatStillContinuesTheLatestTask(t *testing.T) {
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	rt, env := &fakeRuntime{}, newManualEnv()
	svc := run.New(store, rt, &fakeWorkspaces{}, env).WithSettings(run.Settings{StartGap: time.Nanosecond, StopGrace: 2 * time.Second, FreshTasks: func(role domain.Role) bool { return role == domain.RoleBuilder }})
	t.Cleanup(func() {
		rt.mu.Lock()
		for _, s := range rt.sessions {
			s.crash(0)
		}
		rt.mu.Unlock()
		svc.Wait()
	})
	startTask := func(dir string) *fakeSession {
		_, err := svc.StartIn(t.Context(), run.StartInRequest{RunID: env.NewID(), PersonaID: "dinesh", Workspace: "/data/ws/" + dir, Prompt: "task"})
		require.NoError(t, err)
		s := rt.last()
		s.emit(run.SessionStarted{SessionID: s.spec.ID, Tools: []string{"Read"}, PermissionMode: "default"}, run.Context{Tokens: 1000})
		held := func() bool {
			p, _ := store.Get(t.Context(), "dinesh")
			return p.Conversation().String() == s.spec.Session
		}
		eventually.Until(t, held, 5*time.Second, 5*time.Millisecond)
		require.NoError(t, svc.Stop(t.Context(), s.spec.ID))
		return s
	}

	first := startTask("one")
	second := startTask("two")
	chat, err := startOwned(t.Context(), svc, env, &fakeWorkspaces{}, run.StartInput{PersonaID: "dinesh", Prompt: "what did you just change?"})
	require.NoError(t, err)
	chatSession := rt.last()

	require.False(t, first.spec.Resume)
	require.False(t, second.spec.Resume, "a builder's next task starts a fresh conversation")
	require.NotEqual(t, first.spec.Session, second.spec.Session)
	require.True(t, chatSession.spec.Resume, "the owner's chat continues the latest task's conversation")
	require.Equal(t, second.spec.Session, chatSession.spec.Session)
	require.NotEmpty(t, chat.ID)
}

func TestCompaction_ABuildersConversationIsCompactedAfterItsTaskRunEndsAndTheSlotIsHeldUntilThen(t *testing.T) {
	b := startCompactingBuilder(t)

	require.NoError(t, b.svc.Stop(t.Context(), b.runID.String()))

	require.Equal(t, []run.CompactSpec{{Kind: domain.RuntimeClaude, Session: b.session.spec.Session, Dir: "/data/ws/task", Model: "haiku"}}, b.rt.compacted)
	history, err := b.store.RunHistory(t.Context(), b.runID, 0, 100)
	require.NoError(t, err)
	var compactions []domain.RunCompacted
	for _, e := range history {
		if c, ok := e.Event.(domain.RunCompacted); ok {
			compactions = append(compactions, c)
		}
	}
	require.Len(t, compactions, 1)
	require.Equal(t, domain.CompactionDone, compactions[0].Result)
	require.Equal(t, 60000, compactions[0].PreTokens)
}

func TestCompaction_ATaskInAWorktreeOrAFolderRootIsCompactedWhereItRanAndInPlaceForAFolder(t *testing.T) {
	for workspace, inPlace := range map[string]bool{"/repo/.scv/worktrees/t1": false, "/home/me/notes": true} {
		b := startCompactingBuilderIn(t, workspace, run.TaskRun{Regular: true, ForTask: true, InPlace: inPlace})

		require.NoError(t, b.svc.Stop(t.Context(), b.runID.String()))

		require.Equal(t, []run.CompactSpec{{Kind: domain.RuntimeClaude, Session: b.session.spec.Session, Dir: workspace, Model: "haiku", InPlace: inPlace}}, b.rt.compacted)
	}
}

type compactingBuilder struct {
	svc     *run.Service
	rt      *fakeRuntime
	store   *memory.Store
	session *fakeSession
	runID   domain.RunID
}

func startCompactingBuilder(t *testing.T) *compactingBuilder {
	t.Helper()
	return startCompactingBuilderIn(t, "/data/ws/task", run.TaskRun{})
}

func startCompactingBuilderIn(t *testing.T, workspace string, task run.TaskRun) *compactingBuilder {
	t.Helper()
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	rt, env := &fakeRuntime{}, newManualEnv()
	svc := run.New(store, rt, &fakeWorkspaces{}, env).WithSettings(run.Settings{StartGap: time.Nanosecond, StopGrace: 2 * time.Second, CompactTasks: func(role domain.Role) bool { return role == domain.RoleBuilder }})
	t.Cleanup(func() {
		rt.mu.Lock()
		for _, s := range rt.sessions {
			s.crash(0)
		}
		rt.mu.Unlock()
		svc.Wait()
	})
	id := env.NewID()
	_, err := svc.StartIn(t.Context(), run.StartInRequest{RunID: id, PersonaID: "dinesh", Workspace: workspace, Prompt: "task", Task: task})
	require.NoError(t, err)
	s := rt.last()
	s.emit(run.SessionStarted{SessionID: s.spec.ID, Tools: []string{"Read"}, PermissionMode: "default"}, run.Context{Tokens: 60000})
	eventually.Until(t, func() bool {
		p, _ := store.Get(t.Context(), "dinesh")
		return p.Conversation().String() == s.spec.Session
	}, 5*time.Second, 5*time.Millisecond)
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	return &compactingBuilder{svc: svc, rt: rt, store: store, session: s, runID: runID}
}

func (b *compactingBuilder) compactions() int {
	b.rt.mu.Lock()
	defer b.rt.mu.Unlock()
	return len(b.rt.compacted)
}

func TestCompaction_ADrainedBuilderIsNotCompactedItsTaskContinuesOnTheSameConversation(t *testing.T) {
	b := startCompactingBuilder(t)

	require.NoError(t, b.svc.Drain(t.Context()))
	b.svc.Wait()

	r, err := b.store.GetRun(t.Context(), b.runID)
	require.NoError(t, err)
	require.Equal(t, domain.RunStateHibernated, r.State())
	require.Zero(t, b.compactions())
}

func TestCompaction_ADrainAbortsACompactionThatIsRunningAndRecordsItFailed(t *testing.T) {
	b := startCompactingBuilder(t)
	b.rt.compactStarted, b.rt.compactRelease = make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(b.rt.compactRelease) })
	stopped := make(chan error, 1)
	go func() { stopped <- b.svc.Stop(context.Background(), b.runID.String()) }()
	<-b.rt.compactStarted
	deadline, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	require.NoError(t, b.svc.Drain(deadline))

	require.NoError(t, <-stopped)
	waitReturns(t, b.svc)
	history, err := b.store.RunHistory(t.Context(), b.runID, 0, 100)
	require.NoError(t, err)
	var results []string
	for _, e := range history {
		if c, ok := e.Event.(domain.RunCompacted); ok {
			results = append(results, c.Result)
		}
	}
	require.Equal(t, []string{domain.CompactionFailed}, results)
}

func TestCompaction_AMessageSentWhileAnEndedTaskRunIsCompactedReturnsAtOnceSoTheThreadCanQueueIt(t *testing.T) {
	b := startCompactingBuilder(t)
	b.rt.compactStarted, b.rt.compactRelease = make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(b.rt.compactRelease) })
	go func() { _ = b.svc.Stop(context.Background(), b.runID.String()) }()
	<-b.rt.compactStarted
	deadline, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := b.svc.Send(deadline, b.runID.String(), "one more thing before you go")

	require.ErrorIs(t, err, run.ErrSessionClosed)
	require.NoError(t, deadline.Err(), "the send did not wait for the compaction to end")
}

func TestCompaction_ABuilderWhoseProcessCrashedIsNotCompacted(t *testing.T) {
	b := startCompactingBuilder(t)

	b.session.crash(1)
	b.svc.Wait()

	r, err := b.store.GetRun(t.Context(), b.runID)
	require.NoError(t, err)
	require.Equal(t, domain.RunStateInterrupted, r.State())
	require.Zero(t, b.compactions())
}

func TestCompaction_AChatRunAndAFailedCompactionNeverBlockAnything(t *testing.T) {
	r := newRig(t)
	chat, s := r.finishFirstTurn(t, "dinesh")
	require.NoError(t, r.svc.Stop(t.Context(), chat.ID))
	require.Empty(t, r.rt.compacted, "an owner's chat is not compacted; the settings here do not ask for it either")
	require.NotEmpty(t, s.spec.Session)
}

func (r *rig) processesStarted() int {
	r.rt.mu.Lock()
	defer r.rt.mu.Unlock()
	return len(r.rt.sessions)
}

func TestWhileIdle_HoldsThePersonasSlotSoNoRunStartsInsideItAndFreesItAfterwards(t *testing.T) {
	r := newRig(t)
	var startedInside error

	idle, err := r.svc.WhileIdle("erlich", func() error {
		_, startedInside = r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "too early"})
		return nil
	})

	require.NoError(t, err)
	require.True(t, idle)
	require.ErrorIs(t, startedInside, run.ErrPersonaBusy)
	require.Zero(t, r.processesStarted(), "no process was started for the early message")
	r.start(t, "erlich", "now")
	require.Equal(t, 1, r.processesStarted())
}

func TestWhileIdle_DoesNothingForAPersonaWithALiveRun(t *testing.T) {
	r := newRig(t)
	r.goLive(t, "erlich")
	called := false

	idle, err := r.svc.WhileIdle("erlich", func() error {
		called = true
		return nil
	})

	require.NoError(t, err)
	require.False(t, idle)
	require.False(t, called)
}

func TestWhileIdle_FreesTheSlotWhenTheFunctionFails(t *testing.T) {
	r := newRig(t)
	failure := errors.New("the write failed")

	idle, err := r.svc.WhileIdle("erlich", func() error { return failure })

	require.True(t, idle)
	require.ErrorIs(t, err, failure)
	r.start(t, "erlich", "still possible")
}
