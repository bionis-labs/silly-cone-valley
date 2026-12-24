package asks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

const (
	RecentShown = 20
	followRetry = 5 * time.Second
)

type GoesTo string

const (
	GoesToRun          GoesTo = "run"
	GoesToNextRun      GoesTo = "next_run"
	GoesToConversation GoesTo = "conversation"
	GoesToHire         GoesTo = "waits_for_hire"
)

type Service struct {
	repo     Repository
	env      Environment
	places   Places
	to       Recipients
	events   Events
	observer Observer
	log      *slog.Logger

	delivering sync.Mutex
	routing    sync.Mutex
	readingMu  sync.Mutex
	reading    map[domain.AskID]*reading
	mu         sync.Mutex
	root       context.Context
	cancel     context.CancelFunc
	loops      sync.WaitGroup
	closed     bool
}

func New(repo Repository, env Environment, places Places, to Recipients) *Service {
	root, cancel := context.WithCancel(context.Background())
	return &Service{repo: repo, env: env, places: places, to: to, log: slog.New(slog.DiscardHandler), reading: map[domain.AskID]*reading{}, root: root, cancel: cancel}
}

func (s *Service) WithEvents(events Events) *Service {
	s.events = events
	return s
}

func (s *Service) WithObserver(observer Observer) *Service {
	s.observer = observer
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) zone() *time.Location { return s.env.Now().Location() }

func (s *Service) changed() {
	if s.observer != nil {
		s.observer.AsksChanged()
	}
}

func (s *Service) Ask(ctx context.Context, run domain.RunID, in domain.AskInput) (string, error) {
	ctx = context.WithoutCancel(ctx)
	parsed, err := domain.ParseAsk(in)
	if err != nil {
		return "", err
	}
	origin, err := s.places.OriginOf(ctx, run)
	if err != nil {
		return "", err
	}
	snap, err := s.repo.Asks(ctx, 0)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(snap.Open, func(a domain.Ask) bool { return a.Same(origin, parsed) })
	if i >= 0 && (!parsed.Blocking || snap.Open[i].Blocking()) {
		return snap.Open[i].RepeatText(s.zone()), nil
	}
	if err := s.checkColleague(ctx, origin, parsed, snap.Open); err != nil {
		return "", err
	}
	if i >= 0 {
		open := snap.Open[i]
		if _, err := s.repo.UpdateAsk(ctx, open.ID(), func(a domain.Ask) (domain.Ask, []domain.Event, error) {
			return a.Withdraw(run, origin.Persona, domain.AskRaisedToWait, s.env.Now())
		}); err != nil {
			return "", err
		}
	}
	id, err := domain.ParseAskID(s.env.NewID())
	if err != nil {
		return "", err
	}
	a, events, err := domain.OpenAsk(id, origin, parsed, s.env.Now())
	if err != nil {
		return "", err
	}
	if err := s.repo.AddAsk(ctx, a, events...); err != nil {
		return "", err
	}
	s.changed()
	if a.ForColleague() {
		s.background(func(ctx context.Context) { s.routeLogged(ctx) })
	}
	return a.AskedText(s.zone()), nil
}

func (s *Service) Withdraw(ctx context.Context, run domain.RunID, id, reason string) (string, error) {
	ctx = context.WithoutCancel(ctx)
	askID, err := domain.ParseAskID(id)
	if err != nil {
		return "", err
	}
	origin, err := s.places.OriginOf(ctx, run)
	if err != nil {
		return "", err
	}
	withdrawn, err := s.repo.UpdateAsk(ctx, askID, func(a domain.Ask) (domain.Ask, []domain.Event, error) {
		return a.Withdraw(run, origin.Persona, reason, s.env.Now())
	})
	if err != nil {
		return "", err
	}
	s.changed()
	return withdrawn.WithdrawnText(), nil
}

func (s *Service) Answer(ctx context.Context, id string, answer domain.AskAnswer) (View, error) {
	return s.close(ctx, id, func(a domain.Ask) (domain.Ask, []domain.Event, error) { return a.Respond(answer, s.env.Now()) })
}

func (s *Service) Dismiss(ctx context.Context, id, note string) (View, error) {
	return s.close(ctx, id, func(a domain.Ask) (domain.Ask, []domain.Event, error) { return a.Dismiss(note, s.env.Now()) })
}

func (s *Service) close(ctx context.Context, id string, change func(domain.Ask) (domain.Ask, []domain.Event, error)) (View, error) {
	ctx = context.WithoutCancel(ctx)
	askID, err := domain.ParseAskID(id)
	if err != nil {
		return View{}, err
	}
	closed, err := s.repo.UpdateAsk(ctx, askID, change)
	if conflict, ok := errors.AsType[*domain.ConflictError](err); ok {
		return View{}, &RefusedError{Reason: conflict.Reason}
	}
	if err != nil {
		return View{}, err
	}
	s.changed()
	view := s.viewOf(ctx, closed)
	s.background(func(ctx context.Context) { s.deliver(ctx, closed) })
	return view, nil
}

type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return domain.ErrConflict.Error() + ": " + e.Reason }

func (e *RefusedError) Is(target error) bool { return target == domain.ErrConflict }

func (s *Service) background(do func(context.Context)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	root := s.root
	s.loops.Go(func() { do(root) })
}

func (s *Service) Holds(ctx context.Context) (domain.AskHolds, error) {
	snap, err := s.repo.Asks(ctx, 0)
	if err != nil {
		return domain.AskHolds{}, fmt.Errorf("asks: read the open questions: %w", err)
	}
	return domain.HoldsOf(snap.Open), nil
}

func (s *Service) WaitedIn(ctx context.Context, run domain.RunID) (bool, error) {
	origin, err := s.places.OriginOf(ctx, run)
	if err != nil {
		return false, fmt.Errorf("asks: read who ran %s: %w", run, err)
	}
	asked, err := s.repo.AskedBy(ctx, origin.Persona)
	if err != nil {
		return false, fmt.Errorf("asks: read the questions of %s: %w", origin.Persona, err)
	}
	return slices.ContainsFunc(asked, func(a Asked) bool { return a.Ask.WaitedIn(run) }), nil
}

type View struct {
	Ask    domain.Ask
	Place  string
	GoesTo GoesTo
	Waits  Wait
	Busy   []Busy
}

type Listing struct {
	AsOf         uint64
	Open         [][]View
	PastDeadline [][]View
	Recent       []View
}

func (s *Service) Get(ctx context.Context, id string) (View, error) {
	askID, err := domain.ParseAskID(id)
	if err != nil {
		return View{}, err
	}
	a, err := s.repo.GetAsk(ctx, askID)
	if err != nil {
		return View{}, err
	}
	return s.viewOf(ctx, a), nil
}

func (s *Service) List(ctx context.Context) (Listing, error) {
	snap, err := s.repo.Asks(ctx, RecentShown)
	if err != nil {
		return Listing{}, err
	}
	now := s.env.Now()
	out := Listing{AsOf: snap.AsOf}
	var open, late []View
	for _, a := range snap.Open {
		if a.PastDeadline(now) {
			late = append(late, s.viewOf(ctx, a))
		} else {
			open = append(open, s.viewOf(ctx, a))
		}
	}
	out.Open, out.PastDeadline = grouped(open), grouped(late)
	for _, a := range snap.Closed {
		out.Recent = append(out.Recent, s.viewOf(ctx, a))
	}
	return out, nil
}

func grouped(views []View) [][]View {
	var groups [][]View
	index := map[domain.PersonaID]int{}
	for _, v := range views {
		persona := v.Ask.PersonaID()
		i, ok := index[persona]
		if !ok {
			i = len(groups)
			index[persona] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], v)
	}
	for _, group := range groups {
		slices.SortStableFunc(group, func(x, y View) int { return blockingFirst(x.Ask, y.Ask) })
	}
	slices.SortStableFunc(groups, func(x, y []View) int { return blockingFirst(x[0].Ask, y[0].Ask) })
	return groups
}

func blockingFirst(x, y domain.Ask) int {
	switch {
	case x.Blocking() == y.Blocking():
		return 0
	case x.Blocking():
		return -1
	}
	return 1
}

func (s *Service) viewOf(ctx context.Context, a domain.Ask) View {
	v := View{Ask: a}
	standing, err := s.places.Standing(ctx, a.Origin())
	if err != nil {
		s.log.WarnContext(ctx, "asks: where a question came from could not be read", "ask", a.ID().String(), "error", err)
	}
	v.Place = standing.Title
	v.Waits, v.Busy = s.waitOf(ctx, a)
	if a.Open() || a.AwaitsDelivery() {
		target, err := s.targetOf(ctx, a, standing)
		if err == nil {
			v.GoesTo = target.goesTo()
		}
	}
	return v
}

type target struct {
	route domain.AskRoute
	run   domain.RunID
	wait  bool
	hire  bool
}

func (t target) goesTo() GoesTo {
	switch {
	case t.hire:
		return GoesToHire
	case t.route == domain.AskRouteRun:
		return GoesToRun
	case t.route == domain.AskRouteConversation:
		return GoesToConversation
	}
	return GoesToNextRun
}

func (s *Service) targetOf(ctx context.Context, a domain.Ask, standing Standing) (target, error) {
	onFloor, err := s.to.OnFloor(ctx, a.PersonaID())
	if err != nil {
		return target{}, err
	}
	if !onFloor {
		return target{wait: true, hire: true}, nil
	}
	origin := a.Origin()
	live, held, err := s.to.LiveOf(ctx, a.PersonaID())
	if err != nil {
		return target{}, err
	}
	running := held && live.State == string(domain.RunStateLive)
	asking := running && live.ID == origin.Run.String()
	if asking && !a.AnsweredInTheNextRun() {
		return target{route: domain.AskRouteRun, run: origin.Run}, nil
	}
	if origin.In == domain.AskedInConversation || !standing.Open {
		return target{route: domain.AskRouteConversation}, nil
	}
	if running && !asking {
		liveID := domain.RunID(live.ID)
		next, err := s.places.OriginOf(ctx, liveID)
		if err == nil && sameWork(origin, next) {
			return target{route: domain.AskRouteNextRun, run: liveID}, nil
		}
	}
	return target{route: domain.AskRouteNextRun, wait: true}, nil
}

func sameWork(asked, next domain.AskOrigin) bool {
	if asked.Persona != next.Persona {
		return false
	}
	switch asked.In {
	case domain.AskedInTask, domain.AskedInResearch:
		return (next.In == domain.AskedInTask || next.In == domain.AskedInResearch) && next.Task == asked.Task
	case domain.AskedInReview:
		return next.In == domain.AskedInReview && next.Task == asked.Task
	case domain.AskedInRoom:
		return next.In == domain.AskedInRoom && next.Room == asked.Room
	case domain.AskedInPlanning:
		return next.In == domain.AskedInPlanning && next.Goal == asked.Goal
	}
	return false
}

func (s *Service) Deliver(ctx context.Context) error {
	waiting, err := s.repo.Undelivered(ctx)
	if err != nil {
		return err
	}
	for _, a := range waiting {
		s.deliver(ctx, a)
	}
	return s.route(ctx)
}

func (s *Service) deliver(ctx context.Context, a domain.Ask) {
	if !a.AwaitsDelivery() {
		return
	}
	s.delivering.Lock()
	defer s.delivering.Unlock()
	current, err := s.repo.GetAsk(ctx, a.ID())
	if err != nil {
		return
	}
	if !current.AwaitsDelivery() {
		s.forget(current.ID())
		return
	}
	if r, ok := s.readingOf(current.ID()); ok {
		switch {
		case r.read:
			s.record(ctx, current, r.run, r.route)
			return
		case !r.gone:
			return
		}
		s.forget(current.ID())
	}
	standing, err := s.places.Standing(ctx, current.Origin())
	if err != nil {
		s.log.WarnContext(ctx, "asks: where a question came from could not be read, its answer waits", "ask", current.ID().String(), "error", err)
		return
	}
	t, err := s.targetOf(ctx, current, standing)
	if err != nil || t.wait {
		if err != nil {
			s.log.WarnContext(ctx, "asks: where an answer goes could not be worked out, it waits", "ask", current.ID().String(), "error", err)
		}
		return
	}
	text := current.AnswerText(domain.AskPlace{In: current.Origin().In, Title: standing.Title, By: s.nameOf(ctx, current.AnsweredBy())}, s.zone())
	byOwner := current.State() == domain.AskStateAnswered && current.AnsweredBy() == ""
	if t.route == domain.AskRouteConversation {
		chat, err := s.to.SendToConversation(ctx, current.PersonaID(), text, byOwner)
		if err != nil {
			s.log.WarnContext(ctx, "asks: an answer could not be sent to the conversation, it waits", "ask", current.ID().String(), "error", err)
			return
		}
		s.record(ctx, current, chat, t.route)
		return
	}
	s.track(current, t.run, t.route)
	if err := s.to.SendToRun(ctx, current.PersonaID(), t.run, text, byOwner); err != nil {
		s.forget(current.ID())
		s.log.InfoContext(ctx, "asks: an answer could not be sent into the run, it waits", "ask", current.ID().String(), "run", t.run.String(), "error", err)
	}
}

func (s *Service) record(ctx context.Context, a domain.Ask, run domain.RunID, route domain.AskRoute) {
	_, err := s.repo.UpdateAsk(ctx, a.ID(), func(current domain.Ask) (domain.Ask, []domain.Event, error) {
		return current.Deliver(run, route, s.env.Now())
	})
	if err != nil {
		s.log.WarnContext(ctx, "asks: an answer was sent but its delivery could not be recorded, it may be sent again", "ask", a.ID().String(), "error", err)
		return
	}
	s.forget(a.ID())
}

func (s *Service) Recover(ctx context.Context) error {
	snap, err := s.repo.Asks(ctx, 0)
	if err != nil {
		return err
	}
	if err := s.Deliver(ctx); err != nil {
		return err
	}
	s.follow(snap.AsOf)
	return nil
}

func (s *Service) follow(after uint64) {
	if s.events == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	root, kick := s.root, make(chan struct{}, 1)
	s.loops.Go(func() {
		for {
			select {
			case <-kick:
				if err := s.Deliver(root); err != nil && root.Err() == nil {
					s.log.WarnContext(root, "asks: the answers waiting for delivery could not be read", "error", err)
				}
			case <-root.Done():
				return
			}
		}
	})
	s.loops.Go(func() {
		for root.Err() == nil {
			err := s.events.Stream(root, after, func(e feed.Entry) error {
				if s.saw(e.Event) || wakesDelivery(e.Event) {
					select {
					case kick <- struct{}{}:
					default:
					}
				}
				after = e.Seq
				return nil
			})
			if root.Err() != nil {
				return
			}
			s.log.Warn("asks: the event log could not be followed, starting again", "error", err)
			select {
			case <-s.env.After(followRetry):
			case <-root.Done():
				return
			}
		}
	})
}

func wakesDelivery(e domain.Event) bool {
	switch e.(type) {
	case domain.RunInitValidated, domain.RunResumed, domain.RunEnded, domain.RunTurnCompleted, domain.RunHibernated, domain.RunInterrupted,
		domain.PersonaCreated, domain.PersonaRehired, domain.PersonaDismissed, domain.PersonaRoleChanged,
		domain.AskOpened, domain.AskAnswered, domain.AskDismissed:
		return true
	}
	if _, ok := domain.TaskOf(e); ok {
		return true
	}
	if _, ok := domain.GoalOf(e); ok {
		return true
	}
	_, ok := domain.RoomOf(e)
	return ok
}

func (s *Service) Drain() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.loops.Wait()
}
