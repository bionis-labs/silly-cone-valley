package schedule

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	defaultTick      = 30 * time.Second
	firstBackoff     = 30 * time.Second
	longestBackoff   = 5 * time.Minute
	maxReasonRunes   = 200
	maxResumes       = 3
	needsYouAfter    = 3
	busyRetryAfter   = 2 * time.Second
	roomReadGrace    = 2 * time.Minute
	roomsUnreadable  = "the war rooms could not be read, trying again"
	asksUnreadable   = "the open questions could not be read, trying again"
	WaitingForAnswer = "waiting for your answer to a question"
)

type fault struct {
	until  time.Time
	delay  time.Duration
	reason string
	verb   string
	count  int
}

type Service struct {
	reader      Reader
	runs        Runs
	starter     Starter
	rooms       Rooms
	asks        Asks
	reviews     ReviewWaits
	env         Environment
	maxAttempts int
	tickEvery   time.Duration
	log         *slog.Logger
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	mu          sync.Mutex
	started     bool
	closed      bool
	running     bool
	again       bool
	retrying    bool
	faults      map[domain.TaskID]fault
	resumes     map[domain.TaskID]int
	roomFaults  map[domain.TaskID]time.Time
	before      func(context.Context)
}

func New(reader Reader, runs Runs, starter Starter, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{reader: reader, runs: runs, starter: starter, env: env, tickEvery: defaultTick, log: slog.New(slog.DiscardHandler), ctx: ctx, cancel: cancel, faults: map[domain.TaskID]fault{}, resumes: map[domain.TaskID]int{}, roomFaults: map[domain.TaskID]time.Time{}}
}

func (s *Service) WithRooms(rooms Rooms) *Service {
	s.rooms = rooms
	return s
}

func (s *Service) WithAsks(asks Asks) *Service {
	s.asks = asks
	return s
}

func (s *Service) WithReviews(reviews ReviewWaits) *Service {
	s.reviews = reviews
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) BeforePass(do func(context.Context)) *Service {
	s.before = do
	return s
}

func (s *Service) WithTick(every time.Duration) *Service {
	s.tickEvery = every
	return s
}

func (s *Service) spentAttempts(ctx context.Context, t domain.Task) int {
	waits := t.State() == domain.TaskStateReady || t.State() == domain.TaskStateChangesRequested
	if s.maxAttempts == 0 || t.Attempts() < s.maxAttempts || !waits {
		return t.Attempts()
	}
	spent, err := task.SpentAttempts(ctx, s.reader, t)
	if err != nil {
		s.log.WarnContext(ctx, "schedule: the history of a task could not be read, so its merge conflicts count as attempts", "task", t.ID().String(), "error", err)
		return t.Attempts()
	}
	return spent
}

func (s *Service) WithMaxAttempts(n int) *Service {
	s.maxAttempts = n
	return s
}

func (s *Service) Start() {
	s.mu.Lock()
	if s.started || s.closed {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.wg.Go(s.tick)
	s.mu.Unlock()
	s.Kick()
}

func (s *Service) tick() {
	for {
		select {
		case <-s.env.After(s.tickEvery):
			s.Kick()
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Service) Kick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started || s.closed {
		return
	}
	if s.running {
		s.again = true
		return
	}
	s.running = true
	s.wg.Go(s.passes)
}

func (s *Service) Settled(context.Context, domain.Task) { s.Kick() }

func (s *Service) Integrated(context.Context, domain.Task, domain.Goal) { s.Kick() }

func (s *Service) passes() {
	for {
		s.pass(s.ctx)
		s.mu.Lock()
		more := s.again && !s.closed
		s.again = false
		s.running = more
		s.mu.Unlock()
		if !more {
			return
		}
	}
}

func (s *Service) pass(ctx context.Context) {
	if s.before != nil {
		s.before(ctx)
	}
	snapshot, limits, err := s.view(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.WarnContext(ctx, "schedule: the board could not be read", "error", err)
		}
		return
	}
	for _, start := range Decide(snapshot, limits) {
		verb, err := s.begin(ctx, start)
		switch {
		case err == nil:
			s.forget(start.Task)
		case ctx.Err() != nil || noRoom(err):
			if start.Resume && errors.Is(err, run.ErrRunBusy) {
				s.retrySoon()
			}
			if errors.Is(err, run.ErrBeingUpdated) {
				continue
			}
			return
		default:
			s.fail(ctx, start.Task, verb, err)
		}
	}
}

func (s *Service) begin(ctx context.Context, start Start) (verb string, err error) {
	if !start.Resume {
		_, err = s.starter.Start(ctx, work.StartInput{TaskID: start.Task.String(), PersonaID: start.Persona.String()})
		return "start", err
	}
	_, err = s.starter.Resume(ctx, start.Task.String())
	if err == nil || !noRoom(err) {
		s.mu.Lock()
		s.resumes[start.Task]++
		s.mu.Unlock()
	}
	return "resume", err
}

func (s *Service) retrySoon() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.retrying || s.closed {
		return
	}
	s.retrying = true
	s.wg.Go(func() {
		select {
		case <-s.env.After(busyRetryAfter):
		case <-s.ctx.Done():
		}
		s.mu.Lock()
		s.retrying = false
		s.mu.Unlock()
		s.Kick()
	})
}

func noRoom(err error) bool {
	return errors.Is(err, run.ErrLanePaused) || errors.Is(err, run.ErrRunBusy) || errors.Is(err, run.ErrShuttingDown)
}

func (s *Service) Reasons(ctx context.Context) map[domain.TaskID]Reason {
	reasons, _ := s.reasons(ctx)
	return reasons
}

func (s *Service) reasons(ctx context.Context) (map[domain.TaskID]Reason, Snapshot) {
	snapshot, limits, err := s.view(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "schedule: the board could not be read", "error", err)
		return map[domain.TaskID]Reason{}, Snapshot{}
	}
	reasons := Reasons(snapshot, limits)
	if s.reviews != nil {
		for id, role := range s.reviews.WaitingForReviewer() {
			reasons[id] = unstaffed(role)
		}
	}
	return reasons, snapshot
}

func (s *Service) absentReviewers() map[domain.TaskID]bool {
	absent := map[domain.TaskID]bool{}
	if s.reviews != nil {
		for id := range s.reviews.WaitingForReviewer() {
			absent[id] = true
		}
	}
	return absent
}

func (s *Service) Waits(ctx context.Context) (map[domain.TaskID]Reason, []HireNeed) {
	reasons, snapshot := s.reasons(ctx)
	return reasons, Needs(snapshot, reasons)
}

func (s *Service) Waiting(ctx context.Context) map[domain.TaskID]string {
	out := map[domain.TaskID]string{}
	for id, reason := range s.Reasons(ctx) {
		out[id] = reason.Text
	}
	return out
}

func (s *Service) Drain() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.wg.Wait()
}

func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) view(ctx context.Context) (Snapshot, Limits, error) {
	board, err := s.reader.Board(ctx)
	if err != nil {
		return Snapshot{}, Limits{}, err
	}
	roster, err := s.reader.Snapshot(ctx)
	if err != nil {
		return Snapshot{}, Limits{}, err
	}
	live := s.runs.Live()
	now := s.env.Now()
	stopped, err := s.runs.Stopped(ctx)
	if err != nil {
		return Snapshot{}, Limits{}, err
	}
	rooms, roomsErr := s.roomFacts(ctx, board.Tasks, now)
	snapshot := Snapshot{LiveRuns: live.Count, WaitingRooms: rooms.waiting, LaneOpen: !s.runs.Lane().Paused, Unusable: s.runs.RuntimeRefusal()}
	if roomsErr != nil {
		s.log.WarnContext(ctx, "schedule: the war rooms could not be read, nothing starts", "error", roomsErr)
		snapshot.Unusable = cmp.Or(snapshot.Unusable, roomsUnreadable)
	}
	asked, asksErr := s.askHolds(ctx)
	if asksErr != nil {
		s.log.WarnContext(ctx, "schedule: the open questions could not be read, nothing starts", "error", asksErr)
		snapshot.Unusable = cmp.Or(snapshot.Unusable, asksUnreadable)
	}
	absent := s.absentReviewers()
	working := map[domain.PersonaID]bool{}
	startable := map[domain.TaskID]bool{}
	stoppedTasks := map[domain.TaskID]bool{}
	active := map[domain.TaskID]bool{}
	verifying := 0
	for i, t := range board.Tasks {
		switch t.State() {
		case domain.TaskStateActive:
			working[t.Persona()] = true
			active[t.ID()] = true
			if slices.Contains(stopped, t.Run()) {
				stoppedTasks[t.ID()] = true
			}
		case domain.TaskStateVerifying:
			if t.Stalled() == "" && !absent[t.ID()] {
				verifying++
			}
		case domain.TaskStateReady, domain.TaskStateChangesRequested:
			startable[t.ID()] = true
		}
		snapshot.Tasks = append(snapshot.Tasks, Task{
			ID: t.ID(), Title: t.Contract().Title().String(), Goal: t.GoalID(), State: t.State(), Deps: t.Deps(), Role: t.Role(), Priority: t.Priority(),
			Persona: t.Persona(), Blocker: t.Blocker(), Attempts: s.spentAttempts(ctx, t), Position: i, Held: s.heldFor(t.ID(), asked, now), Room: rooms.holds[t.ID()],
			Unmerged: t.State() == domain.TaskStateChangesRequested && t.MergeReport() != "", RunStopped: stoppedTasks[t.ID()], Resumes: s.resumesOf(t.ID()),
		})
	}
	for id := range stoppedTasks {
		startable[id] = true
	}
	s.prune(startable, active)
	reviewing, hosting, idleHosts := 0, 0, 0
	staffing(&snapshot, roster)
	for _, p := range roster.Personas {
		inRun := slices.Contains(live.Personas, p.ID())
		if inRun && p.Role() == domain.RoleReviewer {
			reviewing++
		}
		if inRun && p.Role() == domain.RoleHost {
			hosting++
		}
		if !inRun && p.Role() == domain.RoleHost {
			idleHosts++
		}
		snapshot.Personas = append(snapshot.Personas, Persona{ID: p.ID(), Name: p.Name().String(), Role: p.Role(), Busy: inRun || slices.Contains(live.Updating, p.Runtime()) || working[p.ID()] || rooms.partied[p.ID()] || p.ChangeWaits()})
	}
	snapshot.WaitingReviews = max(0, verifying-reviewing)
	planningFacts(&snapshot, board.Goals, hosting, idleHosts)
	return snapshot, Limits{Cap: live.Limit, MaxAttempts: s.maxAttempts, MaxResumes: maxResumes}, nil
}

func planningFacts(snapshot *Snapshot, goals []domain.Goal, hosting, idleHosts int) {
	planning := 0
	for _, g := range goals {
		if g.State() == domain.GoalStatePlanning && g.Problem() == "" {
			planning++
		}
		snapshot.Goals = append(snapshot.Goals, Goal{ID: g.ID(), State: g.State(), Tasks: g.Tasks()})
	}
	snapshot.WaitingHosts = min(max(0, planning-hosting), idleHosts)
}

func staffing(snapshot *Snapshot, roster roster.Snapshot) {
	for _, p := range roster.Dismissed {
		snapshot.Gone = append(snapshot.Gone, Persona{ID: p.ID(), Name: p.Name().String(), Role: p.Role()})
	}
	for _, c := range domain.Hirable(roster.Personas, roster.Dismissed) {
		snapshot.Candidates = append(snapshot.Candidates, Persona{ID: c.Persona.ID(), Name: c.Persona.Name().String(), Role: c.Persona.Role()})
	}
	snapshot.OfficeFull = len(roster.Personas) >= domain.MaxPersonas
}

func (s *Service) askHolds(ctx context.Context) (domain.AskHolds, error) {
	if s.asks == nil {
		return domain.AskHolds{}, nil
	}
	return s.asks.Holds(ctx)
}

func (s *Service) heldFor(id domain.TaskID, asked domain.AskHolds, now time.Time) Reason {
	if asked.Task(id) {
		return because(WaitingForAnswer)
	}
	return s.held(id, now)
}

func (s *Service) held(id domain.TaskID, now time.Time) Reason {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, failed := s.faults[id]
	if !failed || !now.Before(f.until) {
		return Reason{}
	}
	wait := f.until.Sub(now).Round(time.Second)
	if f.verb == "start" && f.count >= needsYouAfter {
		return ownerMust(fmt.Sprintf("needs you: could not start after %d tries: %s (trying again in %s)", f.count, f.reason, wait))
	}
	return because(fmt.Sprintf("could not %s: %s (trying again in %s)", f.verb, f.reason, wait))
}

func (s *Service) resumesOf(id domain.TaskID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resumes[id]
}

func (s *Service) prune(startable, active map[domain.TaskID]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.faults {
		if !startable[id] {
			delete(s.faults, id)
		}
	}
	for id := range s.resumes {
		if !active[id] {
			delete(s.resumes, id)
		}
	}
	for id := range s.roomFaults {
		if !startable[id] {
			delete(s.roomFaults, id)
		}
	}
}

func (s *Service) forget(id domain.TaskID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.faults, id)
}

func (s *Service) fail(ctx context.Context, id domain.TaskID, verb string, cause error) {
	s.mu.Lock()
	delay, count := firstBackoff, 1
	if previous, failedBefore := s.faults[id]; failedBefore {
		delay, count = min(previous.delay*2, longestBackoff), previous.count+1
	}
	reason, _, _ := strings.Cut(cause.Error(), "\n")
	reason = domain.ClipRunes(reason, maxReasonRunes)
	s.faults[id] = fault{until: s.env.Now().Add(delay), delay: delay, reason: reason, verb: verb, count: count}
	s.mu.Unlock()
	s.log.WarnContext(ctx, "schedule: a task could not be started or resumed, trying again later", "task", id.String(), "verb", verb, "delay", delay, "error", cause)
}

type roomFacts struct {
	holds   map[domain.TaskID]domain.RoomHold
	partied map[domain.PersonaID]bool
	waiting int
}

func (s *Service) roomFacts(ctx context.Context, tasks []domain.Task, now time.Time) (roomFacts, error) {
	facts := roomFacts{holds: map[domain.TaskID]domain.RoomHold{}, partied: map[domain.PersonaID]bool{}}
	if s.rooms == nil {
		return facts, nil
	}
	live, err := s.rooms.Find(ctx, room.Filter{States: []domain.RoomState{domain.RoomStateOpen, domain.RoomStateDeciding}})
	if err != nil {
		return roomFacts{}, fmt.Errorf("schedule: read the open war rooms: %w", err)
	}
	for _, r := range live.Rooms {
		for _, party := range r.Parties() {
			facts.partied[party] = true
		}
		if !s.rooms.Turning(r.ID()) {
			facts.waiting++
		}
	}
	for _, t := range tasks {
		if !t.InGoal() || t.State() != domain.TaskStateReady && t.State() != domain.TaskStateChangesRequested {
			continue
		}
		found, err := s.rooms.Find(ctx, room.Filter{Task: t.ID()})
		if err != nil {
			s.log.WarnContext(ctx, "schedule: the war rooms of a task could not be read", "task", t.ID().String(), "error", err)
			facts.holds[t.ID()] = s.unreadable(t.ID(), now)
			continue
		}
		s.readable(t.ID())
		facts.holds[t.ID()] = domain.HoldOfTask(found.Rooms, t)
	}
	return facts, nil
}

func (s *Service) unreadable(id domain.TaskID, now time.Time) domain.RoomHold {
	s.mu.Lock()
	defer s.mu.Unlock()
	since, failing := s.roomFaults[id]
	if !failing {
		s.roomFaults[id], since = now, now
	}
	if now.Sub(since) >= roomReadGrace {
		return domain.RoomHold{Kind: domain.RoomHoldNeed, Reason: "needs you: its war rooms could not be read"}
	}
	return domain.RoomHold{Kind: domain.RoomHoldWait, Reason: "its war rooms could not be read, trying again"}
}

func (s *Service) readable(id domain.TaskID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.roomFaults, id)
}
