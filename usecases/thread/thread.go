package thread

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	defaultTick   = 2 * time.Second
	startAttempts = 3
)

type Runs interface {
	Start(ctx context.Context, in run.StartInput) (run.RunView, error)
	Send(ctx context.Context, runID string, text string) error
	LiveOf(ctx context.Context, persona domain.PersonaID) (run.LiveRun, bool, error)
	PersonaOf(ctx context.Context, run domain.RunID) (domain.PersonaID, error)
	Stop(ctx context.Context, runID string) error
	NewConversation(ctx context.Context, personaID string) error
}

type Personas interface {
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
	Snapshot(ctx context.Context) (roster.Snapshot, error)
	UpdatePersona(ctx context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error)
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
	NewID() string
}

type Service struct {
	runs      Runs
	personas  Personas
	env       Environment
	model     func(domain.Role) string
	window    func(domain.Role) int
	reader    Reader
	goals     Goals
	tasks     Tasks
	rooms     Rooms
	asks      Asks
	shares    Shares
	schedules Schedules
	turnsMu   sync.Mutex
	turns     map[domain.PersonaID]turn
	tickEvery time.Duration
	log       *slog.Logger
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	mu        sync.Mutex
	delivery  sync.Map
	derivedMu sync.Mutex
	// shortcut: every run of a persona whose thread was read stays cached until restart, add a size cap if a long-lived engine grows too large
	derived map[string]runItems
	firsts  map[string]uint64
	started bool
	closed  bool
	running bool
	again   bool

	teamChanged time.Time
}

func New(runs Runs, personas Personas, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{runs: runs, personas: personas, env: env, tickEvery: defaultTick, log: slog.New(slog.DiscardHandler), ctx: ctx, cancel: cancel, derived: map[string]runItems{}, firsts: map[string]uint64{}, turns: map[domain.PersonaID]turn{}}
}

func (s *Service) WithModels(model func(domain.Role) string) *Service {
	s.model = model
	return s
}

func (s *Service) WithWindows(window func(domain.Role) int) *Service {
	s.window = window
	return s
}

func (s *Service) windowOf(role domain.Role) int {
	if s.window == nil {
		return 0
	}
	return s.window(role)
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) WithTick(every time.Duration) *Service {
	s.tickEvery = every
	return s
}

type Sent struct {
	MessageID  string
	RunID      string
	Queued     bool
	DuringTurn bool
}

func (s *Service) Send(ctx context.Context, personaID, text string) (Sent, error) {
	return s.send(ctx, personaID, text, byOwner)
}

func (s *Service) send(ctx context.Context, personaID, text string, by speaker) (Sent, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return Sent{}, err
	}
	prompt, err := domain.ParsePrompt(text)
	if err != nil {
		return Sent{}, err
	}
	known, err := s.personas.Get(ctx, id)
	if err != nil {
		return Sent{}, err
	}
	if known.Dismissed() {
		return Sent{}, notOnTheFloor(known)
	}
	if domain.SlashCommandOf(prompt.String()) == domain.SlashClear {
		return Sent{}, s.startOver(ctx, id)
	}
	if err := domain.CheckRegularMessage(prompt.String()); err != nil {
		return Sent{}, err
	}
	defer s.lockDelivery(id)()
	persona, err := s.personas.Get(ctx, id)
	if err != nil {
		return Sent{}, err
	}
	if persona.Dismissed() {
		return Sent{}, notOnTheFloor(persona)
	}
	message, err := domain.ParseMessageID(s.env.NewID())
	if err != nil {
		return Sent{}, err
	}
	if len(persona.Queued()) == 0 {
		sent, delivered, err := s.deliverNow(ctx, persona, message, prompt, by)
		if err != nil {
			return Sent{}, err
		}
		if delivered {
			return sent, nil
		}
	}
	if err := s.enqueue(ctx, id, message, prompt); err != nil {
		return Sent{}, err
	}
	s.Kick()
	return Sent{MessageID: message.String(), Queued: true}, nil
}

func (s *Service) Offer(ctx context.Context, id domain.PersonaID, text string) (domain.RunID, bool, error) {
	prompt, err := domain.ParsePrompt(text)
	if err != nil {
		return "", false, err
	}
	defer s.lockDelivery(id)()
	persona, err := s.personas.Get(ctx, id)
	if err != nil {
		return "", false, err
	}
	if persona.Dismissed() || len(persona.Queued()) > 0 {
		return "", false, nil
	}
	live, held, err := s.runs.LiveOf(ctx, id)
	if err != nil {
		return "", false, err
	}
	if held && (!live.Chat || live.TurnRunning) {
		return "", false, nil
	}
	message, err := domain.ParseMessageID(s.env.NewID())
	if err != nil {
		return "", false, err
	}
	sent, delivered, err := s.deliverNow(ctx, persona, message, prompt, byEngine)
	return domain.RunID(sent.RunID), delivered, err
}

func (s *Service) startOver(ctx context.Context, persona domain.PersonaID) error {
	live, held, err := s.runs.LiveOf(ctx, persona)
	if err != nil {
		return err
	}
	if held && live.Chat && live.ID != "" {
		if err := s.runs.Stop(ctx, live.ID); err != nil {
			return err
		}
	}
	return s.runs.NewConversation(ctx, persona.String())
}

func (s *Service) lockDelivery(persona domain.PersonaID) (unlock func()) {
	lock, _ := s.delivery.LoadOrStore(persona, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) deliverNow(ctx context.Context, persona domain.Persona, message domain.MessageID, prompt domain.Prompt, by speaker) (Sent, bool, error) {
	sent, delivered, err := s.hand(ctx, persona, message, prompt)
	if delivered {
		if EngineWrote(prompt.String()) {
			by = byEngine
		}
		s.noteTurn(persona.ID(), sent.RunID, sent.DuringTurn, by)
	}
	return sent, delivered, err
}

func (s *Service) hand(ctx context.Context, persona domain.Persona, message domain.MessageID, prompt domain.Prompt) (Sent, bool, error) {
	live, held, err := s.runs.LiveOf(ctx, persona.ID())
	if err != nil {
		return Sent{}, false, err
	}
	if held && s.knowsAnOldTeam(live) {
		if err := s.runs.Stop(ctx, live.ID); err != nil {
			return Sent{}, false, err
		}
		held = false
	}
	if !held {
		return s.startConversation(ctx, persona, message, prompt)
	}
	if !live.TakesMessages || live.State != string(domain.RunStateLive) {
		return Sent{}, false, nil
	}
	err = s.runs.Send(ctx, live.ID, prompt.String())
	switch {
	case errors.Is(err, domain.ErrConflict), errors.Is(err, run.ErrSessionClosed):
		return Sent{}, false, nil
	case err != nil:
		return Sent{}, false, err
	}
	return Sent{MessageID: message.String(), RunID: live.ID, DuringTurn: live.TurnRunning}, true, nil
}

func (s *Service) TeamChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.teamChanged = s.env.Now()
}

func (s *Service) knowsAnOldTeam(live run.LiveRun) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idle := live.Chat && !live.TurnRunning && live.State == string(domain.RunStateLive)
	return idle && len(live.Background) == 0 && live.StartedAt.Before(s.teamChanged)
}

func (s *Service) startConversation(ctx context.Context, persona domain.Persona, message domain.MessageID, prompt domain.Prompt) (Sent, bool, error) {
	for range startAttempts {
		view, err := s.runs.Start(ctx, s.startInput(persona, prompt))
		switch {
		case errors.Is(err, run.ErrPersonaChanged):
			fresh, readErr := s.personas.Get(ctx, persona.ID())
			if readErr != nil {
				return Sent{}, false, readErr
			}
			persona = fresh
		case err != nil && busy(err):
			return Sent{}, false, nil
		case err != nil:
			return Sent{}, false, err
		default:
			return Sent{MessageID: message.String(), RunID: view.ID}, true, nil
		}
	}
	return Sent{}, false, nil
}

func (s *Service) startInput(p domain.Persona, prompt domain.Prompt) run.StartInput {
	return run.StartInput{
		PersonaID: p.ID().String(), Prompt: prompt.String(), Model: s.modelOf(p), Autocompact: s.windowOf(p.Role()),
		Expect: &run.Basis{Role: p.Role(), Conversation: p.Conversation()},
	}
}

func (s *Service) enqueue(ctx context.Context, persona domain.PersonaID, message domain.MessageID, prompt domain.Prompt) error {
	_, err := s.personas.UpdatePersona(ctx, persona, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		queued, events := p.Enqueue(message, prompt, s.env.Now())
		return queued, events, nil
	})
	return err
}

func (s *Service) modelOf(p domain.Persona) string {
	if s.model == nil {
		return ""
	}
	return s.model(p.Role())
}

func busy(err error) bool {
	return errors.Is(err, run.ErrPersonaBusy) || errors.Is(err, run.ErrRunBusy) || errors.Is(err, run.ErrLanePaused) || errors.Is(err, run.ErrShuttingDown)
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

func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.wg.Wait()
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

func (s *Service) RunEnded(domain.RunID, domain.Outcome) { s.Kick() }

func (s *Service) LaneOpened() { s.Kick() }

func (s *Service) passes() {
	for {
		s.drainAll(s.ctx)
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

func (s *Service) drainAll(ctx context.Context) {
	snap, err := s.personas.Snapshot(ctx)
	if err != nil {
		s.log.Warn("thread: the roster could not be read", "error", err)
		return
	}
	for _, p := range snap.Personas {
		if len(p.Queued()) > 0 && ctx.Err() == nil {
			s.drain(ctx, p.ID())
		}
	}
}

func (s *Service) drain(ctx context.Context, id domain.PersonaID) {
	defer s.lockDelivery(id)()
	for ctx.Err() == nil {
		persona, err := s.personas.Get(ctx, id)
		if err != nil || len(persona.Queued()) == 0 {
			return
		}
		next := persona.Queued()[0]
		sent, delivered, err := s.deliverNow(ctx, persona, next.ID, next.Text, byOwner)
		if err != nil {
			s.log.Warn("thread: a queued message could not be delivered", "persona", id.String(), "error", err)
			return
		}
		if !delivered {
			return
		}
		runID, err := domain.ParseRunID(sent.RunID)
		if err != nil {
			return
		}
		if _, err := s.personas.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			return p.Deliver(next.ID, runID, s.env.Now())
		}); err != nil {
			s.log.Error("thread: a delivered message could not be taken off the queue, it may be sent again", "persona", id.String(), "error", err)
			return
		}
	}
}

func notOnTheFloor(p domain.Persona) error {
	return &roster.RefusedError{Reason: p.Name().String() + " is not on the floor. Hire them back to talk to them."}
}
