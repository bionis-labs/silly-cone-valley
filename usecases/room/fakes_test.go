package room_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var start = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)

const (
	hostID   = "erlich"
	partyA   = "dinesh"
	partyB   = "gilfoyle"
	reviewer = "laurie"
)

type testEnv struct {
	clock *fakeclock.Clock
	mu    sync.Mutex
	n     int
}

func (e *testEnv) Now() time.Time                         { return e.clock.Now() }
func (e *testEnv) After(d time.Duration) <-chan time.Time { return e.clock.After(d) }

func (e *testEnv) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

type fakeRoster struct {
	mu       sync.Mutex
	personas []domain.Persona
	gone     []domain.Persona
}

func (f *fakeRoster) Snapshot(context.Context) (roster.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return roster.Snapshot{Personas: slices.Clone(f.personas), Dismissed: slices.Clone(f.gone)}, nil
}

func (f *fakeRoster) add(p domain.Persona) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.personas = append(f.personas, p)
}

func (f *fakeRoster) sendHome(id domain.PersonaID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.personas, func(p domain.Persona) bool { return p.ID() == id })
	away, _ := f.personas[i].GoHome(time.Now())
	f.gone = append(f.gone, away)
	f.personas = slices.Delete(f.personas, i, i+1)
}

func persona(id, name string, role domain.Role) domain.Persona {
	n, err := domain.ParseName(name)
	if err != nil {
		panic(err)
	}
	return domain.NewPersona(domain.PersonaID(id), n, role)
}

func crew() []domain.Persona {
	return []domain.Persona{
		persona(hostID, "Erlich", domain.RoleHost), persona(partyA, "Dinesh", domain.RoleBuilder),
		persona(partyB, "Gilfoyle", domain.RoleBuilder), persona(reviewer, "Laurie", domain.RoleReviewer),
	}
}

type turnRun struct {
	Req     room.StartTurn
	Stopped bool
	Closed  bool
}

type fakeRuns struct {
	mu      sync.Mutex
	svc     *room.Service
	paused  bool
	refuse  error
	started []*turnRun
	busy    map[domain.PersonaID]domain.RunID
	script  func(c *call)
	scripts sync.WaitGroup
	ctx     context.Context

	startErr  error
	stopHold  chan struct{}
	stopCalls chan struct{}
}

type call struct {
	r    *fakeRuns
	Req  room.StartTurn
	Turn int
	Done <-chan struct{}
}

func newFakeRuns(ctx context.Context) *fakeRuns {
	return &fakeRuns{busy: map[domain.PersonaID]domain.RunID{}, ctx: ctx}
}

func (f *fakeRuns) setScript(script func(c *call)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script = script
}

func (f *fakeRuns) CanStart(_ context.Context, p domain.PersonaID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.admit(p)
}

func (f *fakeRuns) admit(p domain.PersonaID) error {
	switch {
	case f.refuse != nil:
		return f.refuse
	case f.paused:
		return fmt.Errorf("%w: new runs are paused", run.ErrLanePaused)
	case f.busy[p] != "":
		return fmt.Errorf("%w: %s already has a live run", run.ErrPersonaBusy, p)
	}
	return nil
}

func (f *fakeRuns) Start(_ context.Context, req room.StartTurn) error {
	f.mu.Lock()
	if err := f.admit(req.Persona.ID()); err != nil {
		f.mu.Unlock()
		return err
	}
	if f.startErr != nil {
		f.mu.Unlock()
		return f.startErr
	}
	f.busy[req.Persona.ID()] = req.RunID
	tr := &turnRun{Req: req}
	f.started = append(f.started, tr)
	script := f.script
	f.mu.Unlock()
	if script == nil {
		return nil
	}
	turn := turnOf(req.Folder)
	done := make(chan struct{})
	f.scripts.Go(func() {
		script(&call{r: f, Req: req, Turn: turn, Done: done})
	})
	return nil
}

func turnOf(folder string) int {
	n, _ := strconv.Atoi(folder[strings.LastIndex(folder, "-")+1:])
	return n
}

func (f *fakeRuns) Reopen(context.Context, domain.RunID, room.Tool, room.Agent, bool) (run.TaskRun, error) {
	return run.TaskRun{Tools: []string{}}, nil
}

func (f *fakeRuns) Stop(_ context.Context, id domain.RunID) error {
	if f.stopCalls != nil {
		select {
		case f.stopCalls <- struct{}{}:
		default:
		}
	}
	if f.stopHold != nil {
		<-f.stopHold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tr := range f.started {
		if tr.Req.RunID == id {
			tr.Stopped = true
			if f.busy[tr.Req.Persona.ID()] == id {
				delete(f.busy, tr.Req.Persona.ID())
			}
		}
	}
	return nil
}

func (f *fakeRuns) Close(id domain.RunID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tr := range f.started {
		if tr.Req.RunID == id {
			tr.Closed = true
		}
	}
}

func (f *fakeRuns) Paused() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.paused
}

func (f *fakeRuns) setPaused(paused bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paused = paused
}

func (f *fakeRuns) runs() []*turnRun {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*turnRun(nil), f.started...)
}

func (f *fakeRuns) turnsStarted() []int {
	var turns []int
	for _, r := range f.runs() {
		turns = append(turns, turnOf(r.Req.Folder))
	}
	return turns
}

func (f *fakeRuns) stopped(id domain.RunID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tr := range f.started {
		if tr.Req.RunID == id {
			return tr.Stopped
		}
	}
	return false
}

func (c *call) say(stance, text string) (room.Ack, error) {
	return c.r.svc.Say(context.Background(), c.Req.RunID, room.SayInput{Stance: stance, Text: text})
}

func (c *call) moderate(in room.ModerateInput) (room.Ack, error) {
	return c.r.svc.Moderate(context.Background(), c.Req.RunID, in)
}

func (c *call) endWithoutTool() { c.r.svc.TurnCompleted(c.Req.RunID) }

func (c *call) waitUntilStopped() {
	for !c.r.stopped(c.Req.RunID) {
		select {
		case <-c.r.ctx.Done():
			return
		case <-time.After(2 * time.Millisecond):
		}
	}
}

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

func goodTurn(c *call) {
	switch c.Turn {
	case 3:
		_, _ = c.moderate(room.ModerateInput{Action: "summary", Text: "Both parties want the same outcome by different routes."})
	case 6:
		_, _ = c.moderate(room.ModerateInput{Action: "propose", Decision: "Use the shared helper.", Rationale: "Turn 1 and turn 2 both accept the helper."})
	case 7, 8:
		_, _ = c.say("agree", "That works for me.")
	default:
		_, _ = c.say("propose", "I propose the shared helper.")
	}
}

type rig struct {
	t     *testing.T
	svc   *room.Service
	store *memory.Store
	runs  *fakeRuns
	clock *fakeclock.Clock
	env   *testEnv
	ctx   context.Context
	board *board
	files *fakeFiles
	log   *eventLog
	crew  *fakeRoster

	mu      sync.Mutex
	decided []domain.Room
}

func newRig(t *testing.T) *rig {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r := &rig{t: t, store: memory.NewStore(), clock: fakeclock.New(start), ctx: ctx, crew: &fakeRoster{personas: crew()}}
	r.env = &testEnv{clock: r.clock}
	r.board, r.files, r.log = newBoard(), newFakeFiles(), &eventLog{}
	r.runs = newFakeRuns(ctx)
	r.svc = r.build(r.store)
	t.Cleanup(func() {
		cancel()
		r.svc.Drain()
		r.runs.scripts.Wait()
	})
	return r
}

func (r *rig) build(store room.Repository) *room.Service {
	svc := room.New(store, r.crew, r.runs, r.env).WithTasks(r.board).WithFiles(r.files).WithMaxAttempts(3).WithEvents(r.log).AfterDecided(func(_ context.Context, decided domain.Room) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.decided = append(r.decided, decided)
	})
	r.runs.svc = svc
	return svc
}

func (r *rig) restart() {
	r.t.Helper()
	r.svc.Drain()
	r.svc = r.build(r.store)
	require.NoError(r.t, r.svc.Recover(r.t.Context()))
}

func (r *rig) open(topic string) room.RoomView {
	r.t.Helper()
	view, err := r.svc.Open(r.t.Context(), room.OpenInput{PersonaIDs: []string{partyA, partyB}, Topic: topic})
	require.NoError(r.t, err)
	return view
}

func (r *rig) state(id string) room.RoomView {
	r.t.Helper()
	view, err := r.svc.Get(r.t.Context(), id)
	require.NoError(r.t, err)
	return view
}

func (r *rig) await(id string, state string) room.RoomView {
	r.t.Helper()
	var view room.RoomView
	eventually.Until(r.t, func() bool {
		view = r.state(id)
		return view.State == state
	}, 30*time.Second, 5*time.Millisecond, "the room reaches "+state)
	r.runs.scripts.Wait()
	return view
}

func (r *rig) eventNames(id string) []string {
	r.t.Helper()
	rid, err := domain.ParseRoomID(id)
	require.NoError(r.t, err)
	entries, err := r.store.RoomHistory(r.t.Context(), rid, 0, 1000)
	require.NoError(r.t, err)
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Event.EventName()
	}
	return names
}

func (r *rig) said(id string) []room.StatementView { return r.state(id).Said }

func (r *rig) announced() []domain.Room {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.Room(nil), r.decided...)
}

func (r *rig) awaitRuns(n int) {
	r.t.Helper()
	eventually.Until(r.t, func() bool { return len(r.runs.runs()) >= n }, 30*time.Second, 2*time.Millisecond, fmt.Sprintf("%d runs have started", n))
}

var _ room.Runs = (*fakeRuns)(nil)

type flakyRepo struct {
	room.Repository
	mu       sync.Mutex
	failing  bool
	attempts int
}

func (f *flakyRepo) setFailing(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failing = on
}

func (f *flakyRepo) tries() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts
}

func (f *flakyRepo) UpdateRoom(ctx context.Context, id domain.RoomID, change func(domain.Room) (domain.Room, []domain.Event, error)) (domain.Room, error) {
	f.mu.Lock()
	f.attempts++
	failing := f.failing
	f.mu.Unlock()
	if failing {
		return domain.Room{}, errors.New("the disk is full")
	}
	return f.Repository.UpdateRoom(ctx, id, change)
}
