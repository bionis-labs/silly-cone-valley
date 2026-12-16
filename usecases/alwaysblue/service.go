package alwaysblue

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Store interface {
	Load(ctx context.Context) (domain.Board, error)
	Save(ctx context.Context, board domain.Board) error
}

type People interface {
	Known(ctx context.Context, id domain.PersonaID) (bool, error)
}

type GameInput struct {
	ID      string
	Players []string
	Catches []domain.CatchInput
}

type Service struct {
	mu     sync.Mutex
	store  Store
	people People
	now    func() time.Time
	log    *slog.Logger
	board  domain.Board
	loaded bool
}

func New(store Store, people People, now func() time.Time) *Service {
	return &Service{store: store, people: people, now: now, log: slog.New(slog.DiscardHandler)}
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) Record(ctx context.Context, in GameInput) (bool, error) {
	game, err := domain.ParseGame(in.ID, in.Players, in.Catches)
	if err != nil {
		return false, err
	}
	if err := s.requireKnown(ctx, game.Players()); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	board, err := s.current(ctx)
	if err != nil {
		return false, err
	}
	next, got, err := board.Record(game, s.now())
	if err != nil {
		return false, err
	}
	if !got.New {
		return false, nil
	}
	if err := s.store.Save(ctx, next); err != nil {
		return false, fmt.Errorf("alwaysblue: save the board: %w", err)
	}
	s.board = next
	if len(got.Evicted) > 0 {
		s.log.InfoContext(ctx, "alwaysblue: the board is full, the weakest records were dropped", "game", game.ID().String(), "evicted", got.Evicted)
	}
	return true, nil
}

func (s *Service) Snapshot(ctx context.Context) (domain.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current(ctx)
}

func (s *Service) Reset(ctx context.Context) (domain.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	empty := domain.EmptyBoard()
	if err := s.store.Save(ctx, empty); err != nil {
		return domain.Board{}, fmt.Errorf("alwaysblue: save the empty board: %w", err)
	}
	s.board, s.loaded = empty, true
	return empty, nil
}

func (s *Service) current(ctx context.Context) (domain.Board, error) {
	if s.loaded {
		return s.board, nil
	}
	board, err := s.store.Load(ctx)
	if err != nil {
		return domain.Board{}, fmt.Errorf("alwaysblue: load the board: %w", err)
	}
	s.board, s.loaded = board, true
	return board, nil
}

func (s *Service) requireKnown(ctx context.Context, players []domain.PersonaID) error {
	for _, id := range players {
		known, err := s.people.Known(ctx, id)
		if err != nil {
			return fmt.Errorf("alwaysblue: look up %s: %w", id, err)
		}
		if !known {
			return &domain.ValidationError{Field: "players", Reason: fmt.Sprintf("%s is not on the floor", id)}
		}
	}
	return nil
}
