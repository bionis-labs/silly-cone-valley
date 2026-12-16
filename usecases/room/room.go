package room

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultPollEvery = 2 * time.Second
	stopGrace        = 15 * time.Second
	historyPage      = 500

	closedByOwner = "you closed the war room"
)

var (
	ErrNoHost       = errors.New("room: no persona has the role host, so nobody can moderate a war room")
	errRoomEnded    = errors.New("room: the war room ended")
	errShuttingDown = errors.New("room: the engine is shutting down")
)

type Settings struct {
	PollEvery time.Duration
	Logger    *slog.Logger
}

type OpenInput struct {
	PersonaIDs []string
	Topic      string
}

type Service struct {
	repo     Repository
	roster   Roster
	runs     Runs
	env      Environment
	settings Settings
	decided  func(context.Context, domain.Room)
	change   func()
	board    Board
	files    Files
	events   Stream
	usage    RunUsage
	asks     Asks

	maxAttempts int

	mu        sync.Mutex
	root      context.Context
	stopAll   context.CancelCauseFunc
	closed    bool
	loops     map[domain.RoomID]*loop
	goalLocks map[domain.GoalID]*sync.Mutex
	live      map[domain.RunID]*session
	woken     chan struct{}
	loopsEnd  sync.WaitGroup
}

func New(repo Repository, roster Roster, runs Runs, env Environment) *Service {
	root, stop := context.WithCancelCause(context.Background())
	return &Service{
		repo: repo, roster: roster, runs: runs, env: env, root: root, stopAll: stop,
		settings: Settings{PollEvery: defaultPollEvery, Logger: slog.New(slog.DiscardHandler)},
		loops:    map[domain.RoomID]*loop{}, goalLocks: map[domain.GoalID]*sync.Mutex{}, live: map[domain.RunID]*session{}, woken: make(chan struct{}),
	}
}

func (s *Service) WithSettings(settings Settings) *Service {
	s.settings = Settings{
		PollEvery: cmp.Or(settings.PollEvery, defaultPollEvery),
		Logger:    cmp.Or(settings.Logger, slog.New(slog.DiscardHandler)),
	}
	return s
}

func (s *Service) AfterDecided(fn func(context.Context, domain.Room)) *Service {
	s.decided = fn
	return s
}

func (s *Service) AfterChange(fn func()) *Service {
	s.change = fn
	return s
}

func (s *Service) changed() {
	if s.change != nil {
		s.change()
	}
}

func (s *Service) WithTasks(board Board) *Service {
	s.board = board
	return s
}

func (s *Service) WithFiles(files Files) *Service {
	s.files = files
	return s
}

func (s *Service) WithEvents(events Stream) *Service {
	s.events = events
	return s
}

func (s *Service) WithAsks(asks Asks) *Service {
	s.asks = asks
	return s
}

func (s *Service) AsksChanged() { s.wake() }

func (s *Service) WithMaxAttempts(n int) *Service {
	s.maxAttempts = n
	return s
}

func (s *Service) Open(ctx context.Context, in OpenInput) (RoomView, error) {
	if len(in.PersonaIDs) != 2 {
		return RoomView{}, fmt.Errorf("%w: a war room needs exactly two personas", domain.ErrInvalid)
	}
	topic, err := domain.ParseRoomTopic(in.Topic)
	if err != nil {
		return RoomView{}, err
	}
	people, err := s.people(ctx)
	if err != nil {
		return RoomView{}, err
	}
	var parties [2]domain.PersonaID
	for i, raw := range in.PersonaIDs {
		id, err := domain.ParsePersonaID(raw)
		if err != nil {
			return RoomView{}, err
		}
		if _, found := people.byID[id]; !found {
			return RoomView{}, domain.NotFound("persona", id)
		}
		parties[i] = id
	}
	if people.host == "" {
		return RoomView{}, fmt.Errorf("%w: %v", domain.ErrConflict, ErrNoHost)
	}
	id, err := domain.ParseRoomID(s.env.NewID())
	if err != nil {
		return RoomView{}, err
	}
	opened, events, err := domain.OpenRoom(domain.RoomOpening{
		ID: id, Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: parties, Moderator: people.host, Topic: topic,
	}, s.env.Now())
	if err != nil {
		return RoomView{}, err
	}
	created, fresh, err := s.repo.OpenRoom(ctx, opened, events...)
	if err != nil {
		return RoomView{}, err
	}
	if fresh {
		s.start(created.ID())
	}
	return s.viewOf(created, people), nil
}

func (s *Service) Get(ctx context.Context, id string) (RoomView, error) {
	room, err := s.find(ctx, id)
	if err != nil {
		return RoomView{}, err
	}
	people, err := s.people(ctx)
	if err != nil {
		return RoomView{}, err
	}
	return s.viewOf(room, people), nil
}

func (s *Service) find(ctx context.Context, id string) (domain.Room, error) {
	parsed, err := domain.ParseRoomID(id)
	if err != nil {
		return domain.Room{}, err
	}
	return s.repo.GetRoom(ctx, parsed)
}

func (s *Service) Post(ctx context.Context, id, text string) (RoomView, error) {
	parsed, err := domain.ParseRoomID(id)
	if err != nil {
		return RoomView{}, err
	}
	posted, err := s.repo.UpdateRoom(ctx, parsed, func(r domain.Room) (domain.Room, []domain.Event, error) {
		return r.Post(text, s.env.Now())
	})
	if err != nil {
		return RoomView{}, err
	}
	return s.viewAfter(ctx, posted)
}

func (s *Service) Decide(ctx context.Context, id, decision string) (RoomView, error) {
	parsed, err := domain.ParseRoomID(id)
	if err != nil {
		return RoomView{}, err
	}
	decided, err := s.repo.UpdateRoom(ctx, parsed, func(r domain.Room) (domain.Room, []domain.Event, error) {
		return r.Decide(decision, s.env.Now())
	})
	if err != nil {
		return RoomView{}, err
	}
	s.stop(ctx, parsed)
	s.announce(context.WithoutCancel(ctx), decided)
	return s.viewAfter(ctx, decided)
}

func (s *Service) Close(ctx context.Context, id string) (RoomView, error) {
	parsed, err := domain.ParseRoomID(id)
	if err != nil {
		return RoomView{}, err
	}
	closed, err := s.repo.UpdateRoom(ctx, parsed, func(r domain.Room) (domain.Room, []domain.Event, error) {
		if r.State() == domain.RoomStateClosed {
			return r, nil, nil
		}
		return r.Close(domain.RoomByOwner, closedByOwner, s.env.Now())
	})
	if err != nil {
		return RoomView{}, err
	}
	s.stop(ctx, parsed)
	return s.viewAfter(ctx, closed)
}

func (s *Service) announce(ctx context.Context, r domain.Room) {
	if s.decided != nil {
		s.decided(ctx, r)
	}
}

func (s *Service) viewAfter(ctx context.Context, r domain.Room) (RoomView, error) {
	people, err := s.people(ctx)
	if err != nil {
		return RoomView{}, err
	}
	return s.viewOf(r, people), nil
}

type crowd struct {
	gone map[domain.PersonaID]string
	byID map[domain.PersonaID]domain.Persona
	list []domain.Persona
	host domain.PersonaID
}

func (s *Service) people(ctx context.Context) (crowd, error) {
	snap, err := s.roster.Snapshot(ctx)
	if err != nil {
		return crowd{}, fmt.Errorf("room: read the roster: %w", err)
	}
	people := crowd{byID: make(map[domain.PersonaID]domain.Persona, len(snap.Personas)), gone: make(map[domain.PersonaID]string, len(snap.Dismissed))}
	for _, p := range snap.Dismissed {
		people.gone[p.ID()] = p.Name().String()
	}
	for _, p := range snap.Personas {
		people.byID[p.ID()] = p
		people.list = append(people.list, p)
		if p.Role() == domain.RoleHost && people.host == "" {
			people.host = p.ID()
		}
	}
	return people, nil
}

func (s *Service) Recover(ctx context.Context) error {
	reconciled, err := s.reconcile(ctx, Filter{})
	s.follow(reconciled, err != nil)
	live, listErr := s.repo.Rooms(ctx, Filter{States: []domain.RoomState{domain.RoomStateOpen, domain.RoomStateDeciding}})
	if listErr != nil {
		return errors.Join(err, listErr)
	}
	for _, r := range live.Rooms {
		s.start(r.ID())
	}
	return err
}

func (s *Service) Drain() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.stopAll(errShuttingDown)
	s.loopsEnd.Wait()
}

func (s *Service) Rooms(ctx context.Context, f Filter) (List, error) {
	found, err := s.repo.Rooms(ctx, f)
	if err != nil {
		return List{}, err
	}
	rooms := found.Rooms
	people, err := s.people(ctx)
	if err != nil {
		return List{}, err
	}
	slices.Reverse(rooms)
	list := List{AsOf: found.AsOf, Rooms: make([]RoomView, len(rooms))}
	for i, r := range rooms {
		list.Rooms[i] = s.viewOf(r, people)
	}
	return list, nil
}
