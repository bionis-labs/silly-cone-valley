package thread_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type fakeRuns struct {
	mu       sync.Mutex
	live     map[domain.PersonaID]run.LiveRun
	started  []run.StartInput
	sent     []string
	stopped  []string
	renewed  []string
	startErr error
	sendErr  error
	next     int
}

func newFakeRuns() *fakeRuns { return &fakeRuns{live: map[domain.PersonaID]run.LiveRun{}} }

func (f *fakeRuns) Start(_ context.Context, in run.StartInput) (run.RunView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return run.RunView{}, f.startErr
	}
	f.next++
	id := fmt.Sprintf("aaaaaaaa-aaaa-4aaa-8aaa-%012d", f.next)
	f.started = append(f.started, in)
	f.live[domain.PersonaID(in.PersonaID)] = run.LiveRun{RunView: run.RunView{ID: id, PersonaID: in.PersonaID, State: "live"}, Chat: true, TakesMessages: true}
	return run.RunView{ID: id, PersonaID: in.PersonaID, State: "starting"}, nil
}

func (f *fakeRuns) Send(_ context.Context, runID, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, runID+": "+text)
	return nil
}

func (f *fakeRuns) PersonaOf(_ context.Context, id domain.RunID) (domain.PersonaID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for persona, l := range f.live {
		if l.ID == id.String() {
			return persona, nil
		}
	}
	return "", domain.NotFound("run", id)
}

func (f *fakeRuns) Stop(_ context.Context, runID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, runID)
	for persona, l := range f.live {
		if l.ID == runID {
			delete(f.live, persona)
		}
	}
	return nil
}

func (f *fakeRuns) NewConversation(_ context.Context, personaID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, busy := f.live[domain.PersonaID(personaID)]; busy {
		return domain.ErrConflict
	}
	f.renewed = append(f.renewed, personaID)
	return nil
}

func (f *fakeRuns) LiveOf(_ context.Context, persona domain.PersonaID) (run.LiveRun, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.live[persona]
	return l, ok, nil
}

func (f *fakeRuns) hold(persona domain.PersonaID, l run.LiveRun) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l.PersonaID = persona.String()
	l.TakesMessages = l.TakesMessages || l.Chat
	f.live[persona] = l
}

func (f *fakeRuns) release(persona domain.PersonaID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.live, persona)
}

func (f *fakeRuns) startedTexts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.started {
		out = append(out, s.Prompt)
	}
	return out
}

func (f *fakeRuns) sentTexts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

type env struct {
	mu sync.Mutex
	n  int
	at time.Time
}

var startOfTime = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)

func (e *env) Now() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.at.IsZero() {
		return startOfTime
	}
	return e.at
}

func (e *env) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.at.IsZero() {
		e.at = startOfTime
	}
	e.at = e.at.Add(d)
}

func (e *env) After(time.Duration) <-chan time.Time { return make(chan time.Time) }
func (e *env) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

type rig struct {
	clock *env
	svc   *thread.Service
	runs  *fakeRuns
	store *memory.Store
}

func newRig(t *testing.T) *rig {
	t.Helper()
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	runs := newFakeRuns()
	clock := &env{}
	svc := thread.New(runs, store, clock).WithModels(func(role domain.Role) string { return "model-of-" + role.String() })
	svc.Start()
	t.Cleanup(svc.Close)
	return &rig{svc: svc, runs: runs, store: store, clock: clock}
}

func (r *rig) queued(t *testing.T, persona string) []string {
	t.Helper()
	p, err := r.store.Get(t.Context(), domain.PersonaID(persona))
	require.NoError(t, err)
	var out []string
	for _, m := range p.Queued() {
		out = append(out, m.Text.String())
	}
	return out
}

func until(t *testing.T, ok func() bool) {
	t.Helper()
	eventually.Until(t, ok, 5*time.Second, 5*time.Millisecond)
}

func TestSend_AnIdlePersonaStartsAChatRunWithItsRolesModel(t *testing.T) {
	r := newRig(t)

	sent, err := r.svc.Send(t.Context(), "erlich", "hello")

	require.NoError(t, err)
	require.False(t, sent.Queued)
	require.NotEmpty(t, sent.RunID)
	require.Equal(t, []string{"hello"}, r.runs.startedTexts())
	require.Equal(t, "model-of-host", r.runs.started[0].Model)
	require.Empty(t, r.queued(t, "erlich"))
}

func TestSend_ALiveChatRunReceivesTheMessageAndSaysWhenItArrivesDuringATurn(t *testing.T) {
	r := newRig(t)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", State: "live"}, Chat: true})

	idle, err := r.svc.Send(t.Context(), "erlich", "first")
	require.NoError(t, err)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", State: "live", TurnRunning: true}, Chat: true})
	behind, err := r.svc.Send(t.Context(), "erlich", "second")
	require.NoError(t, err)

	require.False(t, idle.Queued)
	require.False(t, idle.DuringTurn)
	require.False(t, behind.Queued, "a message sent while a turn runs goes into the run, not onto the queue")
	require.True(t, behind.DuringTurn)
	require.Equal(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", behind.RunID)
	require.Equal(t, []string{"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb: first", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb: second"}, r.runs.sentTexts())
	require.Empty(t, r.runs.startedTexts())
}

func TestSend_ALiveTaskRunReceivesTheMessageAtOnceWhileItWorks(t *testing.T) {
	r := newRig(t)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", State: "live", TurnRunning: true}, TakesMessages: true})

	sent, err := r.svc.Send(t.Context(), "erlich", "use the v2 endpoint")

	require.NoError(t, err)
	require.False(t, sent.Queued)
	require.True(t, sent.DuringTurn)
	require.Equal(t, "dddddddd-dddd-4ddd-8ddd-dddddddddddd", sent.RunID)
	require.Equal(t, []string{"dddddddd-dddd-4ddd-8ddd-dddddddddddd: use the v2 endpoint"}, r.runs.sentTexts())
	require.Empty(t, r.queued(t, "erlich"))
}

func TestSend_ARunThatIsEndingOrHasNoSessionLeftQueuesTheMessageInsteadOfFailing(t *testing.T) {
	for name, refusal := range map[string]error{
		"ending":         fmt.Errorf("%w: the run is ending", domain.ErrConflict),
		"session closed": run.ErrSessionClosed,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", State: "live", TurnRunning: true}, TakesMessages: true})
			r.runs.sendErr = refusal

			sent, err := r.svc.Send(t.Context(), "erlich", "use the v2 endpoint")

			require.NoError(t, err)
			require.True(t, sent.Queued)
			require.Empty(t, sent.RunID)
			require.Equal(t, []string{"use the v2 endpoint"}, r.queued(t, "erlich"))
		})
	}
}

func TestSend_APersonaBusyWithARunThatTakesNoMessagesKeepsTheMessageAndDeliversItWhenTheRunEnds(t *testing.T) {
	r := newRig(t)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", State: "live", TurnRunning: true}})

	sent, err := r.svc.Send(t.Context(), "erlich", "while you plan, the logo")

	require.NoError(t, err)
	require.True(t, sent.Queued)
	require.Empty(t, sent.RunID, "a message waiting for the persona has no run yet")
	require.Equal(t, []string{"while you plan, the logo"}, r.queued(t, "erlich"))
	require.Empty(t, r.runs.startedTexts())

	r.runs.release("erlich")
	r.svc.RunEnded("cccccccc-cccc-4ccc-8ccc-cccccccccccc", domain.OutcomeStopped)

	until(t, func() bool { return len(r.queued(t, "erlich")) == 0 })
	require.Equal(t, []string{"while you plan, the logo"}, r.runs.startedTexts())
}

func TestSend_MessagesKeepTheirOrderAndNothingOvertakesTheQueue(t *testing.T) {
	r := newRig(t)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", State: "live"}})
	for _, text := range []string{"one", "two"} {
		_, err := r.svc.Send(t.Context(), "erlich", text)
		require.NoError(t, err)
	}
	until(t, r.svc.Idle)
	r.runs.release("erlich")

	third, err := r.svc.Send(t.Context(), "erlich", "three")

	require.NoError(t, err)
	require.True(t, third.Queued, "the persona is free, but earlier messages are still waiting")
	r.svc.Kick()
	until(t, func() bool { return len(r.queued(t, "erlich")) == 0 })
	require.Equal(t, []string{"one"}, r.runs.startedTexts())
	chat := r.runs.sentTexts()
	require.Len(t, chat, 2)
	require.Contains(t, chat[0], "two")
	require.Contains(t, chat[1], "three")
}

func TestSend_ABusyLaneOrPersonaQueuesTheMessageInsteadOfFailing(t *testing.T) {
	r := newRig(t)
	r.runs.startErr = fmt.Errorf("%w: %w", run.ErrLanePaused, domain.ErrConflict)

	sent, err := r.svc.Send(t.Context(), "erlich", "hello")

	require.NoError(t, err)
	require.True(t, sent.Queued)
	require.Equal(t, []string{"hello"}, r.queued(t, "erlich"))

	r.runs.mu.Lock()
	r.runs.startErr = nil
	r.runs.mu.Unlock()
	r.svc.LaneOpened()
	until(t, func() bool { return len(r.queued(t, "erlich")) == 0 })
	require.Equal(t, []string{"hello"}, r.runs.startedTexts())
}

type slowStartRuns struct {
	*fakeRuns
	slow    domain.PersonaID
	entered chan struct{}
	release chan struct{}
}

func (f *slowStartRuns) Start(ctx context.Context, in run.StartInput) (run.RunView, error) {
	if in.PersonaID == f.slow.String() {
		close(f.entered)
		<-f.release
	}
	return f.fakeRuns.Start(ctx, in)
}

func TestSend_ASlowStartForOnePersonaDoesNotHoldUpASendToAnother(t *testing.T) {
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	runs := &slowStartRuns{fakeRuns: newFakeRuns(), slow: "richard", entered: make(chan struct{}), release: make(chan struct{})}
	runs.hold("gilfoyle", run.LiveRun{RunView: run.RunView{ID: "aaaaaaaa-aaaa-4aaa-8aaa-000000000009", State: "live"}, Chat: true})
	svc := thread.New(runs, store, &env{})
	slowSend := make(chan error, 1)
	go func() {
		_, err := svc.Send(context.Background(), "richard", "start a chat")
		slowSend <- err
	}()
	<-runs.entered
	fastSend := make(chan error, 1)
	go func() {
		_, err := svc.Send(context.Background(), "gilfoyle", "into a live chat")
		fastSend <- err
	}()

	eventually.Until(t, func() bool { return len(runs.sentTexts()) == 1 }, 5*time.Second, time.Millisecond)

	close(runs.release)
	require.NoError(t, <-fastSend)
	require.NoError(t, <-slowSend)
}

func TestSend_APersonaThatDoesNotExistLeavesNoDeliveryLockBehind(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Send(t.Context(), "nobody", "hi")

	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Zero(t, r.svc.DeliveryLockCount())
}

func TestSend_RefusesAnUnknownPersonaAnEmptyMessageAndOtherStartErrors(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Send(t.Context(), "nobody", "hi")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.Send(t.Context(), "erlich", "   ")
	require.ErrorIs(t, err, domain.ErrInvalid)
	r.runs.startErr = fmt.Errorf("the sandbox is gone")
	_, err = r.svc.Send(t.Context(), "erlich", "hi")
	require.ErrorContains(t, err, "the sandbox is gone")
	require.Empty(t, r.queued(t, "erlich"), "an error that is not about being busy does not queue")
}

type fakeReader struct {
	runs   []run.RunView
	events map[string][]feed.Entry
	cards  []thread.GoalCard
}

func (f fakeReader) History(_ context.Context, persona domain.PersonaID, cursor uint64, limit int) (run.HistoryView, error) {
	return historyOf(f.runs, persona, cursor, limit), nil
}

func historyOf(runs []run.RunView, persona domain.PersonaID, cursor uint64, limit int) run.HistoryView {
	var page run.HistoryView
	var last int
	end := len(runs)
	if cursor != 0 {
		end = min(end, int(cursor)-1)
	}
	for i := end - 1; i >= 0; i-- {
		if runs[i].PersonaID != persona.String() {
			continue
		}
		if len(page.Runs) == limit {
			page.Next = uint64(last)
			break
		}
		page.Runs = append(page.Runs, runs[i])
		last = i + 1
	}
	return page
}

func (f fakeReader) Detail(_ context.Context, id string, after uint64, limit int) (run.RunDetail, error) {
	var page []feed.Entry
	more := false
	for _, e := range f.events[id] {
		if e.Seq <= after {
			continue
		}
		if len(page) == limit {
			more = true
			break
		}
		page = append(page, e)
	}
	return run.RunDetail{Events: page, More: more}, nil
}

func (f fakeReader) Cards(context.Context) ([]thread.GoalCard, error) { return f.cards, nil }

func said(seq uint64, runID string, role domain.MessageRole, text string) feed.Entry {
	return feed.Entry{Seq: seq, Event: domain.RunMessage{RunID: domain.RunID(runID), Role: role, Text: text}}
}

func TestThread_OneConversationAcrossRunsWithGoalCardsInOrderAndQueuedMessagesLast(t *testing.T) {
	r := newRig(t)
	first, second := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	reader := fakeReader{
		runs: []run.RunView{{ID: first, PersonaID: "erlich"}, {ID: second, PersonaID: "erlich"}, {ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", PersonaID: "dinesh"}},
		events: map[string][]feed.Entry{
			first:                                  {said(1, first, domain.RoleOwner, "hello"), said(2, first, domain.RoleAssistant, "hi"), {Seq: 3, Event: domain.RunHibernated{RunID: domain.RunID(first)}}},
			second:                                 {said(6, second, domain.RoleOwner, "and now?"), said(7, second, domain.RoleAssistant, "now we plan")},
			"cccccccc-cccc-4ccc-8ccc-cccccccccccc": {said(4, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", domain.RoleOwner, "not erlich's")},
		},
		cards: []thread.GoalCard{{Seq: 4, Goal: goal.GoalView{ID: "g1", Brief: "ship the logo", State: "planning"}}},
	}
	r.svc.WithReader(reader, reader)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: second, State: "live", TurnRunning: true}, Chat: true})
	_, err := r.svc.Send(t.Context(), "erlich", "hold this one")
	require.NoError(t, err)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.True(t, view.Live)
	require.True(t, view.TurnRunning)
	var got []string
	for _, item := range view.Items {
		text := item.Text
		if item.Goal != nil {
			text = item.Goal.Brief
		}
		got = append(got, item.Kind+": "+text)
	}
	require.Equal(t, []string{"owner: hello", "persona: hi", "goal: ship the logo", "owner: and now?", "persona: now we plan"}, got[:5])
	require.Len(t, got, 5, "the message sent into the live chat run is in its history, not in the queue")

	dinesh, err := r.svc.Thread(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Len(t, dinesh.Items, 1, "a builder's thread has no goal cards")
}

func TestThread_ARunWithMoreEventsThanOnePageStillShowsItsLastMessageAndContextSize(t *testing.T) {
	r := newRig(t)
	id := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	events := []feed.Entry{said(1, id, domain.RoleOwner, "first words")}
	for seq := uint64(2); seq <= 2500; seq++ {
		events = append(events, feed.Entry{Seq: seq, Event: domain.RunHibernated{}})
	}
	events = append(events,
		said(2501, id, domain.RoleAssistant, "the latest answer"),
		feed.Entry{Seq: 2502, Event: domain.RunTurnCompleted{Context: 91000}},
	)
	reader := fakeReader{runs: []run.RunView{{ID: id, PersonaID: "erlich"}}, events: map[string][]feed.Entry{id: events}}
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	var texts []string
	for _, item := range view.Items {
		texts = append(texts, item.Text)
	}
	require.Equal(t, []string{"first words", "the latest answer"}, texts)
	require.Equal(t, 91000, view.Context)
}

func TestThread_AMessageWaitingForTheHostShowsAsQueuedAfterTheRest(t *testing.T) {
	r := newRig(t)
	r.svc.WithReader(fakeReader{}, fakeReader{})
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", State: "live", TurnRunning: true}})
	_, err := r.svc.Send(t.Context(), "erlich", "while you plan")
	require.NoError(t, err)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Equal(t, []thread.Item{{Kind: thread.ItemQueued, At: time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC), MessageID: view.Items[0].MessageID, Text: "while you plan"}}, view.Items)
	require.NotEmpty(t, view.Items[0].MessageID)
	require.False(t, view.Chat, "the live run is a goal's, not a chat")
}

func TestThread_ThePromptsTheEngineWritesAreNotShownAsOwnerMessages(t *testing.T) {
	r := newRig(t)
	run1 := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	reader := fakeReader{
		runs: []run.RunView{{ID: run1, PersonaID: "erlich"}},
		events: map[string][]feed.Entry{run1: {
			said(1, run1, domain.RoleOwner, goal.PromptMarker+"\nYou are the host of a software team."), said(2, run1, domain.RoleAssistant, "planned"),
			said(3, run1, domain.RoleOwner, work.PromptMarker+"\nYou are working on a task."), said(4, run1, domain.RoleOwner, review.PromptMarker+"\nYou are the reviewer."),
			said(5, run1, domain.RoleOwner, handoff.PromptMarker+"\nA goal you planned has finished."),
		}},
	}
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Equal(t, []string{thread.ItemPersona}, kinds(view.Items))
}

func kinds(items []thread.Item) []string {
	var out []string
	for _, item := range items {
		out = append(out, item.Kind)
	}
	return out
}

type fakeTasks struct {
	cards map[domain.Role][]thread.TaskCard
}

func (f fakeTasks) Cards(_ context.Context, _ domain.PersonaID, role domain.Role) ([]thread.TaskCard, error) {
	return f.cards[role], nil
}

func TestThread_ABuildersTaskCardSitsBetweenItsMessagesAndTheHostGetsNone(t *testing.T) {
	r := newRig(t)
	run1 := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	reader := fakeReader{
		runs:   []run.RunView{{ID: run1, PersonaID: "dinesh"}},
		events: map[string][]feed.Entry{run1: {said(1, run1, domain.RoleAssistant, "started"), said(5, run1, domain.RoleOwner, "what did you change?")}},
	}
	card := thread.TaskCard{Seq: 3, Task: "t1", Title: "Build alpha", State: "done", Attempts: 2, Verdict: "pass"}
	r.svc.WithReader(reader, reader).WithTasks(fakeTasks{cards: map[domain.Role][]thread.TaskCard{domain.RoleBuilder: {card}, domain.RoleHost: {card}}})

	builder, err := r.svc.Thread(t.Context(), "dinesh")
	require.NoError(t, err)
	host, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)

	require.Equal(t, []string{thread.ItemPersona, thread.ItemTask, thread.ItemOwner}, kinds(builder.Items))
	require.Equal(t, card, *builder.Items[1].Task)
	require.Empty(t, host.Items)
}

func TestThread_TheContextSizeIsTheLatestTurnsAndACompactionIsAQuietLineInOrder(t *testing.T) {
	r := newRig(t)
	r.svc.WithWindows(func(role domain.Role) int {
		if role == domain.RoleBuilder {
			return 200000
		}
		return 0
	})
	run1, run2 := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	turn := func(seq uint64, runID string, context int) feed.Entry {
		return feed.Entry{Seq: seq, Event: domain.RunTurnCompleted{RunID: domain.RunID(runID), Context: context}}
	}
	reader := fakeReader{
		runs: []run.RunView{{ID: run1, PersonaID: "dinesh"}, {ID: run2, PersonaID: "dinesh"}},
		events: map[string][]feed.Entry{
			run1: {turn(2, run1, 150000), {Seq: 3, Event: domain.RunCompacted{RunID: domain.RunID(run1), Result: domain.CompactionDone, PreTokens: 150000}}},
			run2: {turn(5, run2, 30000), said(6, run2, domain.RoleAssistant, "ok")},
		},
	}
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "dinesh")

	require.NoError(t, err)
	require.Equal(t, 30000, view.Context)
	require.Equal(t, 200000, view.Window)
	require.Equal(t, []string{thread.ItemCompact, thread.ItemPersona}, kinds(view.Items))
	host, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	require.Zero(t, host.Window, "the host uses the CLI's own window")
}

func TestThread_AHostsLedeRunIsNotPartOfItsThreadNorItsContextMeter(t *testing.T) {
	r := newRig(t)
	talk := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	lede := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	reader := fakeReader{
		runs: []run.RunView{{ID: talk, PersonaID: "erlich", Workspace: "/data/ws/chat-" + talk}, {ID: lede, PersonaID: "erlich", Workspace: "/data/ws/" + standup.LedeScratch + lede}},
		events: map[string][]feed.Entry{
			talk: {said(1, talk, domain.RoleAssistant, "hello")},
			lede: {said(2, lede, domain.RoleOwner, standup.LedePromptMarker+"\nWrite a lede."), said(3, lede, domain.RoleAssistant, "A quiet day.")},
		},
	}
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Len(t, view.Items, 1)
	require.Equal(t, "hello", view.Items[0].Text)
}

func TestThread_ARoomTurnRunIsNotPartOfAnyThreadNorItsContextMeter(t *testing.T) {
	r := newRig(t)
	talk := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	turn := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	reader := fakeReader{
		runs: []run.RunView{{ID: talk, PersonaID: "dinesh", Workspace: "/data/ws/chat-" + talk}, {ID: turn, PersonaID: "dinesh", Workspace: "/data/ws/" + room.FolderPrefix + "6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b-2"}},
		events: map[string][]feed.Entry{
			talk: {said(1, talk, domain.RoleAssistant, "hello")},
			turn: {said(2, turn, domain.RoleOwner, room.PromptMarker+" War room, turn 2 of 8."), said(3, turn, domain.RoleAssistant, "room_say answered: Recorded.")},
		},
	}
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "dinesh")

	require.NoError(t, err)
	require.Len(t, view.Items, 1)
	require.Equal(t, "hello", view.Items[0].Text)
}
