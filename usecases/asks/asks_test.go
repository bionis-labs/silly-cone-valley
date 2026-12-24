package asks_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var noon = time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

type clock struct {
	mu  sync.Mutex
	now time.Time
	n   int
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) NewID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", c.n)
}

func (c *clock) After(time.Duration) <-chan time.Time { return make(chan time.Time) }

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type places struct {
	mu       sync.Mutex
	origins  map[domain.RunID]domain.AskOrigin
	standing map[string]asks.Standing
	project  domain.ProjectID
}

func workKey(o domain.AskOrigin) string {
	return string(o.In) + ":" + o.Task.String() + o.Goal.String() + o.Room.String()
}

func (p *places) OriginOf(_ context.Context, id domain.RunID) (domain.AskOrigin, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.origins[id]
	if !ok {
		return domain.AskOrigin{}, domain.NotFound("run", id)
	}
	return o, nil
}

func (p *places) Standing(_ context.Context, o domain.AskOrigin) (asks.Standing, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.standing[workKey(o)], nil
}

func (p *places) set(o domain.AskOrigin, open bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.origins[o.Run] = o
	p.standing[workKey(o)] = asks.Standing{Title: "Add a cache", Open: open, Project: p.project}
}

type sent struct {
	run  string
	text string
}

type runs struct {
	mu      sync.Mutex
	live    map[domain.PersonaID]run.LiveRun
	sent    []sent
	refuse  error
	threads []sent
	handed  []sent
	onHand  func(domain.PersonaID)
	said    func(domain.Event)
	owners  []bool
}

func (r *runs) LiveOf(_ context.Context, persona domain.PersonaID) (run.LiveRun, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	live, ok := r.live[persona]
	return live, ok, nil
}

func (r *runs) SendToRun(_ context.Context, persona domain.PersonaID, id domain.RunID, text string, byOwner bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuse != nil {
		return r.refuse
	}
	r.said(domain.RunMessage{RunScope: domain.RunScope{RunID: id}, Role: domain.RoleOwner, Text: text, At: noon})
	r.sent = append(r.sent, sent{id.String(), text})
	r.owners = append(r.owners, byOwner)
	return nil
}

func (r *runs) setLive(persona domain.PersonaID, id domain.RunID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == "" {
		delete(r.live, persona)
		return
	}
	r.live[persona] = run.LiveRun{RunView: run.RunView{ID: id.String(), PersonaID: persona.String(), State: string(domain.RunStateLive)}}
}

func (r *runs) saidByOwner() []bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]bool(nil), r.owners...)
}

func (r *runs) inbox() []sent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sent(nil), r.sent...)
}

func (r *runs) SendToConversation(_ context.Context, persona domain.PersonaID, text string, byOwner bool) (domain.RunID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.threads = append(r.threads, sent{persona.String(), text})
	r.owners = append(r.owners, byOwner)
	return domain.RunID("chat-" + persona.String()), nil
}

type recipients struct {
	*runs
	personas *personas
}

func (r recipients) OnFloor(ctx context.Context, id domain.PersonaID) (bool, error) {
	persona, err := r.personas.Get(ctx, id)
	return !persona.Dismissed(), err
}

func (r recipients) Colleague(ctx context.Context, id domain.PersonaID) (asks.Colleague, error) {
	p, err := r.personas.Get(ctx, id)
	return asks.Colleague{ID: p.ID(), Name: p.Name().String(), Role: p.Role()}, err
}

func (r recipients) Colleagues(_ context.Context, role domain.Role) ([]asks.Colleague, error) {
	r.personas.mu.Lock()
	defer r.personas.mu.Unlock()
	var out []asks.Colleague
	for _, p := range domain.Cast() {
		if p.Role() == role && !r.personas.dismissed[p.ID()] {
			out = append(out, asks.Colleague{ID: p.ID(), Name: p.Name().String(), Role: p.Role(), Free: !r.personas.busy[p.ID()], Projects: r.personas.worked[p.ID()], IdleSince: r.personas.idle[p.ID()], Doing: r.personas.doing[p.ID()], Project: "Portfolio"})
		}
	}
	return out, nil
}

func (r recipients) Board(_ context.Context, marker string) (string, error) {
	if r.personas.board == "" {
		return "", nil
	}
	return strings.ReplaceAll(r.personas.board, "MARK", marker), nil
}

func (r recipients) HandTo(_ context.Context, persona domain.PersonaID, text string) (domain.RunID, bool, error) {
	r.mu.Lock()
	r.handed = append(r.handed, sent{persona.String(), text})
	onHand := r.onHand
	r.mu.Unlock()
	if onHand != nil {
		onHand(persona)
	}
	return domain.RunID("chat-" + persona.String()), true, nil
}

func (r *runs) handOffs() []sent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sent(nil), r.handed...)
}

func (r *runs) conversation() []sent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sent(nil), r.threads...)
}

type personas struct {
	mu        sync.Mutex
	dismissed map[domain.PersonaID]bool
	busy      map[domain.PersonaID]bool
	worked    map[domain.PersonaID][]domain.ProjectID
	idle      map[domain.PersonaID]time.Time
	doing     map[domain.PersonaID]string
	board     string
}

func (p *personas) set(id domain.PersonaID, dismissed, busy bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dismissed[id], p.busy[id] = dismissed, busy
}

func (p *personas) Get(_ context.Context, id domain.PersonaID) (domain.Persona, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, cast := range domain.Cast() {
		if cast.ID() == id {
			if p.dismissed[id] {
				gone, _ := cast.GoHome(noon)
				return gone, nil
			}
			return cast, nil
		}
	}
	return domain.Persona{}, domain.NotFound("persona", id)
}

type world struct {
	svc      *asks.Service
	store    *memorydriver.Store
	clock    *clock
	places   *places
	runs     *runs
	personas *personas
	changes  *counter
}

type counter struct {
	mu sync.Mutex
	n  int
}

func (c *counter) AsksChanged() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		store: memorydriver.NewStore(), clock: &clock{now: noon}, places: &places{origins: map[domain.RunID]domain.AskOrigin{}, standing: map[string]asks.Standing{}},
		runs: &runs{live: map[domain.PersonaID]run.LiveRun{}}, personas: &personas{dismissed: map[domain.PersonaID]bool{}, busy: map[domain.PersonaID]bool{}, worked: map[domain.PersonaID][]domain.ProjectID{}, idle: map[domain.PersonaID]time.Time{}, doing: map[domain.PersonaID]string{}}, changes: &counter{},
	}
	w.runs.said = func(e domain.Event) { require.NoError(t, w.store.Save(context.Background(), domain.Cast()[0], e)) }
	w.svc = asks.New(w.store, w.clock, w.places, recipients{w.runs, w.personas}).WithEvents(feed.New(w.store)).WithObserver(w.changes)
	t.Cleanup(w.svc.Drain)
	require.NoError(t, w.svc.Recover(t.Context()))
	return w
}

func (w *world) emit(t *testing.T, e domain.Event) {
	t.Helper()
	require.NoError(t, w.store.Save(t.Context(), domain.Cast()[0], e))
}

func (w *world) received(t *testing.T, id domain.RunID) {
	t.Helper()
	eventually.Until(t, func() bool {
		return slices.ContainsFunc(w.runs.inbox(), func(s sent) bool { return s.run == id.String() })
	}, 5*time.Second, 5*time.Millisecond, "the answer is sent into %s", id)
}

func (w *world) reads(t *testing.T, id domain.RunID) {
	t.Helper()
	w.received(t, id)
	w.emit(t, domain.ToolCompleted{RunScope: domain.RunScope{RunID: id}, ToolUseID: "t1", At: noon})
	w.emit(t, domain.ToolRequested{RunScope: domain.RunScope{RunID: id}, ToolUseID: "t2", Tool: "Read", At: noon})
}

func question(blocking bool) domain.AskInput {
	return domain.AskInput{Kind: domain.AskQuestion, Blocking: blocking, Body: domain.AskBody{Items: []domain.AskItem{{
		Header: "Database", Question: "Which one?", Recommended: []string{"SQLite"},
		Options: []domain.AskOption{{Label: "SQLite"}, {Label: "Postgres"}},
	}}}}
}

var postgres = domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"Postgres"}}}}

func (w *world) ask(t *testing.T, origin domain.AskOrigin, in domain.AskInput) domain.AskID {
	t.Helper()
	w.places.set(origin, true)
	text, err := w.svc.Ask(t.Context(), origin.Run, in)
	require.NoError(t, err)
	id, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(text, "Asked as question "), "Proposed as plan "), ".")
	return domain.AskID(id)
}

func (w *world) delivered(t *testing.T, id domain.AskID) domain.AskDelivery {
	t.Helper()
	var got domain.AskDelivery
	eventually.Until(t, func() bool {
		a, err := w.store.GetAsk(t.Context(), id)
		require.NoError(t, err)
		got = a.Delivery()
		return a.Delivered()
	}, 5*time.Second, 5*time.Millisecond, "the answer to %s is delivered", id)
	return got
}

var taskRun = domain.AskOrigin{Persona: "dinesh", Run: "run-1", In: domain.AskedInTask, Task: "task-1"}

func TestAnAnswerGoesIntoTheAskingRunWhileItIsLive(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	id := w.ask(t, taskRun, question(false))

	view, err := w.svc.Answer(t.Context(), id.String(), postgres)

	require.NoError(t, err)
	require.Equal(t, asks.GoesToRun, view.GoesTo)
	w.reads(t, "run-1")
	require.Equal(t, domain.AskDelivery{Run: "run-1", Route: domain.AskRouteRun, At: noon}, w.delivered(t, id))
	inbox := w.runs.inbox()
	require.Len(t, inbox, 1)
	require.Equal(t, "run-1", inbox[0].run)
	require.True(t, strings.HasPrefix(inbox[0].text, "Answer to question "+id.String()+" (you asked at 15:00 +00:00, in the task \"Add a cache\"):"), inbox[0].text)
}

func TestAnAnswerWaitsForTheNextRunOfOpenWork(t *testing.T) {
	w := newWorld(t)
	id := w.ask(t, taskRun, question(true))

	view, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	require.Equal(t, asks.GoesToNextRun, view.GoesTo)
	time.Sleep(20 * time.Millisecond)
	require.Empty(t, w.runs.inbox())

	next := domain.AskOrigin{Persona: "dinesh", Run: "run-2", In: domain.AskedInTask, Task: "task-1"}
	w.places.set(next, true)
	w.runs.setLive("dinesh", "run-2")
	w.emit(t, domain.RunInitValidated{RunScope: domain.RunScope{RunID: "run-2"}, At: noon})
	w.reads(t, "run-2")

	require.Equal(t, domain.AskRouteNextRun, w.delivered(t, id).Route)
	require.Equal(t, "run-2", w.runs.inbox()[0].run)
}

func TestARunOfOtherWorkDoesNotTakeTheAnswer(t *testing.T) {
	w := newWorld(t)
	id := w.ask(t, taskRun, question(false))
	other := domain.AskOrigin{Persona: "dinesh", Run: "run-9", In: domain.AskedInTask, Task: "task-2"}
	w.places.set(other, true)
	w.runs.setLive("dinesh", "run-9")

	_, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	require.NoError(t, w.svc.Deliver(t.Context()))

	require.Empty(t, w.runs.inbox())
	a, err := w.store.GetAsk(t.Context(), id)
	require.NoError(t, err)
	require.True(t, a.AwaitsDelivery())
}

func TestAnAnswerToFinishedWorkGoesToTheConversation(t *testing.T) {
	w := newWorld(t)
	id := w.ask(t, taskRun, question(false))
	w.places.set(taskRun, false)

	view, err := w.svc.Answer(t.Context(), id.String(), postgres)

	require.NoError(t, err)
	require.Equal(t, asks.GoesToConversation, view.GoesTo)
	require.Equal(t, domain.AskDelivery{Run: "chat-dinesh", Route: domain.AskRouteConversation, At: noon}, w.delivered(t, id))
	require.Len(t, w.runs.conversation(), 1)
}

func TestAChatQuestionGoesToTheConversationOnceTheChatEnded(t *testing.T) {
	w := newWorld(t)
	chat := domain.AskOrigin{Persona: "erlich", Run: "chat-1", In: domain.AskedInConversation}
	id := w.ask(t, chat, question(false))

	_, err := w.svc.Dismiss(t.Context(), id.String(), "Not now.")

	require.NoError(t, err)
	require.Equal(t, domain.AskRouteConversation, w.delivered(t, id).Route)
	got := w.runs.conversation()
	require.Equal(t, "erlich", got[0].run)
	require.Contains(t, got[0].text, "The owner dismissed your question "+id.String()+" without an answer.")
}

func TestAPersonaSentHomeGetsTheAnswerWhenHiredBack(t *testing.T) {
	w := newWorld(t)
	id := w.ask(t, taskRun, question(false))
	w.places.set(taskRun, false)
	w.personas.mu.Lock()
	w.personas.dismissed["dinesh"] = true
	w.personas.mu.Unlock()

	view, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	require.Equal(t, asks.GoesToHire, view.GoesTo)
	require.NoError(t, w.svc.Deliver(t.Context()))
	require.Empty(t, w.runs.conversation())

	w.personas.mu.Lock()
	delete(w.personas.dismissed, "dinesh")
	w.personas.mu.Unlock()
	w.emit(t, domain.PersonaRehired{PersonaID: "dinesh", At: noon})

	require.Equal(t, domain.AskRouteConversation, w.delivered(t, id).Route)
}

func TestACrashBetweenAnsweredAndDeliveredSendsTheAnswerAtStart(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	w.runs.mu.Lock()
	w.runs.refuse = fmt.Errorf("%w: the run is ending", domain.ErrConflict)
	w.runs.mu.Unlock()
	id := w.ask(t, taskRun, question(false))
	_, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)

	w.svc.Drain()
	w.runs.mu.Lock()
	w.runs.refuse = nil
	w.runs.mu.Unlock()
	restarted := asks.New(w.store, w.clock, w.places, recipients{w.runs, w.personas}).WithEvents(feed.New(w.store))
	t.Cleanup(restarted.Drain)
	require.NoError(t, restarted.Recover(t.Context()))
	w.reads(t, "run-1")

	require.Equal(t, domain.AskRouteRun, w.delivered(t, id).Route)
}

func TestTheSameAskTwiceIsOneAsk(t *testing.T) {
	w := newWorld(t)
	id := w.ask(t, taskRun, question(false))
	again := domain.AskOrigin{Persona: "dinesh", Run: "run-3", In: domain.AskedInTask, Task: "task-1"}
	w.places.set(again, true)

	text, err := w.svc.Ask(t.Context(), again.Run, question(false))

	require.NoError(t, err)
	require.True(t, strings.HasPrefix(text, "You already asked this as question "+id.String()+" at 15:00 +00:00. It is still open. Keep working"), text)
	snap, err := w.store.Asks(t.Context(), 0)
	require.NoError(t, err)
	require.Len(t, snap.Open, 1)

	other := domain.AskOrigin{Persona: "gilfoyle", Run: "run-4", In: domain.AskedInReview, Task: "task-1"}
	w.ask(t, other, question(false))
	snap, err = w.store.Asks(t.Context(), 0)
	require.NoError(t, err)
	require.Len(t, snap.Open, 2)
}

func TestTheSameQuestionFromAnotherTaskIsItsOwnAskAndItsAnswerGoesThere(t *testing.T) {
	w := newWorld(t)
	first := w.ask(t, taskRun, question(false))
	elsewhere := domain.AskOrigin{Persona: "dinesh", Run: "run-2", In: domain.AskedInTask, Task: "task-2"}

	second := w.ask(t, elsewhere, question(false))

	require.NotEqual(t, first, second)
	a, err := w.store.GetAsk(t.Context(), second)
	require.NoError(t, err)
	require.Equal(t, domain.TaskID("task-2"), a.Origin().Task)
}

func TestAskingAgainToWaitTurnsTheOpenAskIntoOneThatHoldsTheWork(t *testing.T) {
	w := newWorld(t)
	async := w.ask(t, reviewRun, question(false))

	text, err := w.svc.Ask(t.Context(), reviewRun.Run, question(true))

	require.NoError(t, err)
	require.True(t, strings.HasPrefix(text, "Asked as question "), text)
	require.Contains(t, text, "You chose to wait: end your turn now")
	holds, err := w.svc.Holds(t.Context())
	require.NoError(t, err)
	require.True(t, holds.Review("task-1"))
	snap, err := w.store.Asks(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, snap.Open, 1)
	require.True(t, snap.Open[0].Blocking())
	require.Equal(t, async, snap.Closed[0].ID())
	require.Equal(t, domain.AskStateWithdrawn, snap.Closed[0].State())
	require.Equal(t, domain.AskRaisedToWait, snap.Closed[0].Answer().Note)

	again, err := w.svc.Ask(t.Context(), reviewRun.Run, question(true))
	require.NoError(t, err)
	require.Equal(t, snap.Open[0].RepeatText(time.UTC), again)
	require.Contains(t, again, "You chose to wait for it")
	quieter, err := w.svc.Ask(t.Context(), reviewRun.Run, question(false))
	require.NoError(t, err)
	require.Equal(t, again, quieter, "asking again without waiting does not lift the wait")
}

var reviewRun = domain.AskOrigin{Persona: "gilfoyle", Run: "run-r1", In: domain.AskedInReview, Task: "task-1"}

func TestAFastAnswerToAQuestionAReviewerWaitsForGoesToTheNextReviewRun(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("gilfoyle", "run-r1")
	id := w.ask(t, reviewRun, question(true))

	view, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	require.NoError(t, w.svc.Deliver(t.Context()))

	require.Equal(t, asks.GoesToNextRun, view.GoesTo)
	require.Empty(t, w.runs.inbox(), "the reviewer was told to end its turn, and its run ends with it")
	waited, err := w.svc.WaitedIn(t.Context(), "run-r1")
	require.NoError(t, err)
	require.True(t, waited, "the run waited for its answer, so its end is no failure")

	next := domain.AskOrigin{Persona: "gilfoyle", Run: "run-r2", In: domain.AskedInReview, Task: "task-1"}
	w.places.set(next, true)
	w.runs.setLive("gilfoyle", "run-r2")
	w.emit(t, domain.RunInitValidated{RunScope: domain.RunScope{RunID: "run-r2"}, At: noon})
	w.reads(t, "run-r2")

	require.Equal(t, domain.AskDelivery{Run: "run-r2", Route: domain.AskRouteNextRun, At: noon}, w.delivered(t, id))
}

func TestARunWaitedOnlyForTheBlockingAsksItOpenedAndKept(t *testing.T) {
	w := newWorld(t)
	w.ask(t, taskRun, question(false))
	waited, err := w.svc.WaitedIn(t.Context(), taskRun.Run)
	require.NoError(t, err)
	require.False(t, waited)

	blocking := question(true)
	blocking.Body.Items[0].Question = "Blocking?"
	id := w.ask(t, taskRun, blocking)
	waited, err = w.svc.WaitedIn(t.Context(), taskRun.Run)
	require.NoError(t, err)
	require.True(t, waited)

	_, err = w.svc.Withdraw(t.Context(), taskRun.Run, id.String(), "Found it.")
	require.NoError(t, err)
	waited, err = w.svc.WaitedIn(t.Context(), taskRun.Run)
	require.NoError(t, err)
	require.False(t, waited)
}

func TestAPersonaWithdrawsFromAnyOfItsRunsButNotAnothersAsk(t *testing.T) {
	w := newWorld(t)
	id := w.ask(t, taskRun, question(true))
	chat := domain.AskOrigin{Persona: "dinesh", Run: "chat-2", In: domain.AskedInConversation}
	stranger := domain.AskOrigin{Persona: "gilfoyle", Run: "run-5", In: domain.AskedInReview, Task: "task-1"}
	w.places.set(chat, true)
	w.places.set(stranger, true)

	_, err := w.svc.Withdraw(t.Context(), stranger.Run, id.String(), "")
	require.ErrorIs(t, err, domain.ErrNotFound)
	holds, err := w.svc.Holds(t.Context())
	require.NoError(t, err)
	require.True(t, holds.Task("task-1"))

	text, err := w.svc.Withdraw(t.Context(), chat.Run, id.String(), "Found it.")
	require.NoError(t, err)
	require.Equal(t, "Withdrew question "+id.String()+". The owner no longer sees it.", text)
	holds, err = w.svc.Holds(t.Context())
	require.NoError(t, err)
	require.False(t, holds.Task("task-1"))
}

func TestTwoAnswersAtOnceLeaveOneAnswerAndOneDelivery(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	id := w.ask(t, taskRun, question(false))
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for range 8 {
		wg.Go(func() {
			if _, err := w.svc.Answer(t.Context(), id.String(), postgres); err == nil {
				mu.Lock()
				won++
				mu.Unlock()
			} else {
				require.ErrorIs(t, err, domain.ErrConflict)
			}
		})
	}
	wg.Wait()

	require.Equal(t, 1, won)
	w.reads(t, "run-1")
	w.delivered(t, id)
	require.NoError(t, w.svc.Deliver(t.Context()))
	require.Len(t, w.runs.inbox(), 1)
}

func TestTheListingGroupsOpenAsksByPersonaBlockingFirstAndSplitsThePastDeadline(t *testing.T) {
	w := newWorld(t)
	late := question(false)
	late.DecideByMinutes = 5
	late.Body.Items[0].Question = "Late?"
	first := w.ask(t, taskRun, question(false))
	w.ask(t, domain.AskOrigin{Persona: "gilfoyle", Run: "run-7", In: domain.AskedInReview, Task: "task-1"}, question(false))
	lateID := w.ask(t, taskRun, late)
	blocking := question(true)
	blocking.Body.Items[0].Question = "Blocking?"
	blockingID := w.ask(t, domain.AskOrigin{Persona: "dinesh", Run: "run-8", In: domain.AskedInTask, Task: "task-3"}, blocking)
	w.clock.advance(10 * time.Minute)

	listing, err := w.svc.List(t.Context())

	require.NoError(t, err)
	require.Len(t, listing.Open, 2)
	require.Equal(t, []domain.AskID{blockingID, first}, []domain.AskID{listing.Open[0][0].Ask.ID(), listing.Open[0][1].Ask.ID()})
	require.Equal(t, domain.PersonaID("gilfoyle"), listing.Open[1][0].Ask.PersonaID())
	require.Len(t, listing.PastDeadline, 1)
	require.Equal(t, lateID, listing.PastDeadline[0][0].Ask.ID())
}

func TestEveryChangeTellsTheObserver(t *testing.T) {
	w := newWorld(t)
	id := w.ask(t, taskRun, question(true))
	_, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	w.changes.mu.Lock()
	defer w.changes.mu.Unlock()
	require.Equal(t, 2, w.changes.n)
}

func (w *world) stillUndelivered(t *testing.T, id domain.AskID) {
	t.Helper()
	require.NoError(t, w.svc.Deliver(t.Context()))
	eventually.Never(t, func() bool {
		a, err := w.store.GetAsk(t.Context(), id)
		return err == nil && a.Delivered()
	}, 50*time.Millisecond, 5*time.Millisecond, "the answer to %s is not delivered yet", id)
}

func TestAnAnswerSentIntoARunIsDeliveredOnlyOnceTheRunTookAStepAfterIt(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	id := w.ask(t, taskRun, question(false))
	_, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	w.received(t, "run-1")

	w.emit(t, domain.ToolRequested{RunScope: domain.RunScope{RunID: "run-1"}, ToolUseID: "t1", Tool: "Edit", At: noon})
	w.stillUndelivered(t, id)
	w.emit(t, domain.ToolCompleted{RunScope: domain.RunScope{RunID: "run-1"}, ToolUseID: "t1", At: noon})
	w.stillUndelivered(t, id)
	w.emit(t, domain.ToolRequested{RunScope: domain.RunScope{RunID: "run-1"}, ToolUseID: "t2", Tool: "Edit", At: noon})

	require.Equal(t, domain.AskDelivery{Run: "run-1", Route: domain.AskRouteRun, At: noon}, w.delivered(t, id))
	require.Len(t, w.runs.inbox(), 1)
}

func TestAnAnswerARunHandedInBeforeReadingGoesToTheNextRunOfTheTask(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	id := w.ask(t, taskRun, question(false))
	_, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)
	w.received(t, "run-1")

	w.emit(t, domain.ToolRequested{RunScope: domain.RunScope{RunID: "run-1"}, ToolUseID: "t1", Tool: "mcp__scv__work_submit", At: noon})
	w.emit(t, domain.ToolCompleted{RunScope: domain.RunScope{RunID: "run-1"}, ToolUseID: "t1", At: noon})
	w.runs.setLive("dinesh", "")
	w.emit(t, domain.RunEnded{RunScope: domain.RunScope{RunID: "run-1"}, At: noon})
	w.stillUndelivered(t, id)

	next := domain.AskOrigin{Persona: "dinesh", Run: "run-2", In: domain.AskedInTask, Task: "task-1"}
	w.places.set(next, true)
	w.runs.setLive("dinesh", "run-2")
	w.emit(t, domain.RunInitValidated{RunScope: domain.RunScope{RunID: "run-2"}, At: noon})
	w.reads(t, "run-2")

	require.Equal(t, domain.AskDelivery{Run: "run-2", Route: domain.AskRouteNextRun, At: noon}, w.delivered(t, id))
	inbox := w.runs.inbox()
	require.Equal(t, []string{"run-1", "run-2"}, []string{inbox[0].run, inbox[1].run})
	require.Len(t, inbox, 2)
}

func TestTheEndOfATurnReadsAnAnswerOnlyInARunThatGoesOnAfterIt(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	task := w.ask(t, taskRun, question(false))
	_, err := w.svc.Answer(t.Context(), task.String(), postgres)
	require.NoError(t, err)
	w.received(t, "run-1")
	w.emit(t, domain.RunTurnCompleted{RunScope: domain.RunScope{RunID: "run-1"}, At: noon})
	require.Equal(t, domain.AskRouteRun, w.delivered(t, task).Route)

	w.runs.setLive("gilfoyle", "run-r1")
	review := w.ask(t, reviewRun, question(false))
	_, err = w.svc.Answer(t.Context(), review.String(), postgres)
	require.NoError(t, err)
	w.received(t, "run-r1")
	w.emit(t, domain.RunTurnCompleted{RunScope: domain.RunScope{RunID: "run-r1"}, At: noon})
	w.stillUndelivered(t, review)
	w.places.set(reviewRun, false)
	w.runs.setLive("gilfoyle", "")
	w.emit(t, domain.RunEnded{RunScope: domain.RunScope{RunID: "run-r1"}, At: noon})

	require.Equal(t, domain.AskRouteConversation, w.delivered(t, review).Route, "the review ended with its turn before it read the answer")
}
