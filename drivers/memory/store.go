package memory

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

const subscriberBuffer = 64

type Store struct {
	mu            sync.Mutex
	personas      map[domain.PersonaID]domain.Persona
	order         []domain.PersonaID
	events        []domain.Event
	chain         []chainLink
	runs          map[domain.RunID]domain.Run
	runOrder      []domain.RunID
	work          workState
	subs          map[*subscriber]struct{}
	ledger        map[string]idempotency.Entry
	firstRun      domain.FirstRun
	owner         domain.Owner
	snoozes       domain.Snoozes
	schedules     []domain.Schedule
	scheduleNotes []domain.ScheduleCard
	rooms         map[domain.RoomID]domain.Room
	roomList      []domain.RoomID
	proposals     map[domain.ProposalID]domain.NoteProposal
	proposalList  []domain.ProposalID
	asks          map[domain.AskID]domain.Ask
	askList       []domain.AskID
	askSeq        map[domain.AskID]uint64
	handedSeq     map[domain.AskID]uint64
	shares        map[domain.ShareID]domain.Share
	shareList     []domain.ShareID
	shareSeq      map[domain.ShareID]uint64
	progress      progressState
	confirms      []domain.Confirmation
	confirmKeys   map[string]domain.ConfirmationID
}

type subscriber struct {
	ch   chan feed.Entry
	once sync.Once
}

func (s *subscriber) close() { s.once.Do(func() { close(s.ch) }) }

func NewStore() *Store {
	return &Store{
		personas:    map[domain.PersonaID]domain.Persona{},
		runs:        map[domain.RunID]domain.Run{},
		work:        newWorkState(),
		subs:        map[*subscriber]struct{}{},
		ledger:      map[string]idempotency.Entry{},
		rooms:       map[domain.RoomID]domain.Room{},
		proposals:   map[domain.ProposalID]domain.NoteProposal{},
		asks:        map[domain.AskID]domain.Ask{},
		askSeq:      map[domain.AskID]uint64{},
		handedSeq:   map[domain.AskID]uint64{},
		shares:      map[domain.ShareID]domain.Share{},
		shareSeq:    map[domain.ShareID]uint64{},
		confirmKeys: map[string]domain.ConfirmationID{},
		progress:    newProgressState(),
	}
}

func (s *Store) Snapshot(context.Context) (roster.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := roster.Snapshot{AsOf: uint64(len(s.events)), Personas: make([]domain.Persona, 0, len(s.order))}
	for _, id := range s.order {
		snap.Everyone = append(snap.Everyone, s.personas[id])
		if p := s.personas[id]; p.Dismissed() {
			snap.Dismissed = append(snap.Dismissed, p)
		} else {
			snap.Personas = append(snap.Personas, p)
		}
	}
	return snap, nil
}

func (s *Store) AppendSettingsChanged(_ context.Context, change domain.SettingsChanged) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.record([]domain.Event{change})
	return nil
}

func (s *Store) Get(_ context.Context, id domain.PersonaID) (domain.Persona, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.personas[id]
	if !ok {
		return domain.Persona{}, domain.NotFound("persona", id)
	}
	return p, nil
}

func (s *Store) UpdatePersona(_ context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.personas[id]
	if !ok {
		return domain.Persona{}, domain.NotFound("persona", id)
	}
	next, events, err := change(current)
	if err != nil {
		return current, err
	}
	if err := s.refuseSharedDesk(next); err != nil {
		return current, err
	}
	s.personas[id] = next
	s.record(events)
	return next, nil
}

func (s *Store) UpdatePersonas(_ context.Context, ids []domain.PersonaID, change func([]domain.Persona) ([]domain.Persona, []domain.Event, error)) ([]domain.Persona, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := make([]domain.Persona, 0, len(ids))
	for _, id := range ids {
		p, ok := s.personas[id]
		if !ok {
			return nil, domain.NotFound("persona", id)
		}
		current = append(current, p)
	}
	next, events, err := change(current)
	if err != nil {
		return current, err
	}
	for _, p := range next {
		if _, existing := s.personas[p.ID()]; existing && !slices.Contains(ids, p.ID()) {
			return current, fmt.Errorf("memory: %s exists and was not read, so it cannot be overwritten: %w", p.ID(), domain.ErrConflict)
		}
	}
	if err := s.refuseSharedDesk(next...); err != nil {
		return current, err
	}
	for _, p := range next {
		if _, exists := s.personas[p.ID()]; !exists {
			s.order = append(s.order, p.ID())
		}
		s.personas[p.ID()] = p
	}
	s.record(events)
	return next, nil
}

func (s *Store) Save(_ context.Context, p domain.Persona, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refuseSharedDesk(p); err != nil {
		return err
	}
	if _, exists := s.personas[p.ID()]; !exists {
		s.order = append(s.order, p.ID())
	}
	s.personas[p.ID()] = p
	s.record(events)
	return nil
}

func (s *Store) Seed(_ context.Context, personas []domain.Persona, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refuseSharedDesk(personas...); err != nil {
		return err
	}
	for _, p := range personas {
		if _, exists := s.personas[p.ID()]; !exists {
			s.order = append(s.order, p.ID())
		}
		s.personas[p.ID()] = p
	}
	s.record(events)
	return nil
}

func (s *Store) refuseSharedDesk(incoming ...domain.Persona) error {
	holders := map[domain.DeskID]domain.PersonaID{}
	replaced := map[domain.PersonaID]bool{}
	for _, p := range incoming {
		replaced[p.ID()] = true
		if p.Desk() == "" || p.Dismissed() {
			continue
		}
		if _, twice := holders[p.Desk()]; twice {
			return fmt.Errorf("memory: two personas hold the desk %s: %w", p.Desk(), domain.ErrConflict)
		}
		holders[p.Desk()] = p.ID()
	}
	for id, other := range s.personas {
		if _, held := holders[other.Desk()]; held && other.Desk() != "" && !other.Dismissed() && !replaced[id] {
			return fmt.Errorf("memory: %s already holds the desk %s: %w", id, other.Desk(), domain.ErrConflict)
		}
	}
	return nil
}

func (s *Store) record(events []domain.Event) {
	for _, e := range events {
		prev := s.chainTail()
		s.events = append(s.events, e)
		if id, scoped := domain.TaskOf(e); scoped {
			if _, changes := domain.StateAfter(e); changes {
				s.work.stateSince[id] = e.OccurredAt()
			}
		}
		if state, changes := domain.GoalStateAfter(e); changes {
			if id, scoped := domain.GoalOf(e); scoped && s.work.goalSince[id].state != state {
				s.work.goalSince[id] = goalMark{state: state, at: e.OccurredAt()}
			}
		}
		if mark, changes := domain.ProgressAfter(e); changes {
			s.keepProgress(mark)
		}
		s.chain = append(s.chain, chainLink{seq: uint64(len(s.events)), prev: prev, hash: linkHash(prev, e)})
		s.publish(feed.Entry{Seq: uint64(len(s.events)), Event: e})
	}
}

func (s *Store) publish(e feed.Entry) {
	for sub := range s.subs {
		select {
		case sub.ch <- e:
		default:
			delete(s.subs, sub)
			sub.close()
		}
	}
}

func (s *Store) After(_ context.Context, seq uint64, limit int) ([]feed.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []feed.Entry
	for i := seq; i < uint64(len(s.events)) && len(out) < limit; i++ {
		out = append(out, feed.Entry{Seq: i + 1, Event: s.events[i]})
	}
	return out, nil
}

func (s *Store) Subscribe(ctx context.Context) (<-chan feed.Entry, error) {
	sub := &subscriber{ch: make(chan feed.Entry, subscriberBuffer)}
	s.mu.Lock()
	s.subs[sub] = struct{}{}
	s.mu.Unlock()
	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		delete(s.subs, sub)
		s.mu.Unlock()
		sub.close()
	})
	return sub.ch, nil
}

func (s *Store) Lookup(_ context.Context, key string) (idempotency.Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.ledger[key]
	return entry, ok, nil
}

func (s *Store) Record(_ context.Context, key string, digest domain.ArgsDigest, result []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ledger[key] = idempotency.Entry{Result: result, Digest: digest}
	return nil
}
