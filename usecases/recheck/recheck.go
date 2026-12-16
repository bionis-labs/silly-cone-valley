package recheck

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const tickEvery = 30 * time.Second

var backoff = []time.Duration{5 * time.Minute, 10 * time.Minute, 20 * time.Minute}

type Board interface {
	Board(ctx context.Context) (task.Snapshot, error)
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
}

type Queue interface {
	Queue(id domain.TaskID)
}

type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type waiting struct {
	commit domain.GitHash
	tries  int
	next   time.Time
}

type Service struct {
	board     Board
	verify    Queue
	integrate Queue
	clock     Clock
	log       *slog.Logger
	mu        sync.Mutex
	waits     map[domain.TaskID]waiting
	startOnce sync.Once
	stopOnce  sync.Once
	ctx       context.Context
	cancel    context.CancelFunc
	stopped   bool
	wg        sync.WaitGroup
}

func New(board Board, verify, integrate Queue, clock Clock) *Service {
	return &Service{board: board, verify: verify, integrate: integrate, clock: clock, log: slog.New(slog.DiscardHandler), waits: map[domain.TaskID]waiting{}}
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) Start() {
	s.startOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		s.mu.Lock()
		s.ctx, s.cancel = ctx, cancel
		s.mu.Unlock()
		s.wg.Go(func() {
			for {
				select {
				case <-s.clock.After(tickEvery):
					s.tick(ctx)
				case <-ctx.Done():
					return
				}
			}
		})
	})
}

func (s *Service) Close() {
	s.stopOnce.Do(func() {
		s.startOnce.Do(func() {})
		s.mu.Lock()
		s.stopped = true
		cancel := s.cancel
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		s.wg.Wait()
	})
}

func (s *Service) LaneOpened() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || s.ctx == nil {
		return
	}
	ctx := s.ctx
	s.wg.Go(func() { s.requeueStalled(ctx) })
}

func (s *Service) requeueStalled(ctx context.Context) {
	board, err := s.board.Board(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "recheck: the stalled checks could not be looked up when the lane opened", "error", err)
		return
	}
	now := s.clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range board.Tasks {
		queue := s.queueFor(t)
		if queue == nil {
			continue
		}
		s.waits[t.ID()] = waiting{commit: t.Submitted().Commit(), next: now.Add(backoff[0])}
		queue.Queue(t.ID())
	}
}

func (s *Service) queueFor(t domain.Task) Queue {
	switch {
	case t.Stalled() == "":
		return nil
	case t.State() == domain.TaskStateVerifying:
		return s.verify
	case t.State() == domain.TaskStateVerified && t.InGoal():
		return s.integrate
	}
	return nil
}

func (s *Service) Recheck(ctx context.Context, id string) (task.TaskView, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return task.TaskView{}, err
	}
	t, err := s.board.GetTask(ctx, taskID)
	if err != nil {
		return task.TaskView{}, err
	}
	queue := s.queueFor(t)
	if queue == nil {
		return task.TaskView{}, fmt.Errorf("%w: this task has no stalled check to run again", domain.ErrConflict)
	}
	s.mu.Lock()
	s.waits[t.ID()] = waiting{commit: t.Submitted().Commit(), next: s.clock.Now().Add(backoff[0])}
	s.mu.Unlock()
	queue.Queue(t.ID())
	return task.ViewOfTask(t), nil
}

func (s *Service) tick(ctx context.Context) {
	board, err := s.board.Board(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "recheck: the stalled checks could not be looked up", "error", err)
		return
	}
	now := s.clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	stalled := map[domain.TaskID]waiting{}
	for _, t := range board.Tasks {
		queue := s.queueFor(t)
		if queue == nil {
			continue
		}
		w, known := s.waits[t.ID()]
		if !known || w.commit != t.Submitted().Commit() {
			stalled[t.ID()] = waiting{commit: t.Submitted().Commit(), next: now.Add(backoff[0])}
			continue
		}
		if w.tries < len(backoff) && !now.Before(w.next) {
			queue.Queue(t.ID())
			w.tries++
			if w.tries < len(backoff) {
				w.next = now.Add(backoff[w.tries])
			}
		}
		stalled[t.ID()] = w
	}
	s.waits = stalled
}
