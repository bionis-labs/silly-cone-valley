package room

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type session struct {
	room     domain.RoomID
	turn     domain.RoomTurn
	speaker  domain.Persona
	done     chan struct{}
	ended    chan struct{}
	endOnce  sync.Once
	mu       sync.Mutex
	accepted bool
	closed   bool
	breaker  string
	files    turnFiles
}

type turnFiles struct {
	repository domain.Repository
	dir        string
	commit     domain.GitHash
	tip        domain.GitHash
	copies     []string
}

func newSession(room domain.RoomID, turn domain.RoomTurn, speaker domain.Persona) *session {
	return &session{room: room, turn: turn, speaker: speaker, done: make(chan struct{}), ended: make(chan struct{})}
}

func (c *session) setFiles(files turnFiles) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files = files
}

func (c *session) filesOf() turnFiles {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.files
}

func (c *session) checkout() string { return c.filesOf().dir }

func (c *session) end() { c.endOnce.Do(func() { close(c.ended) }) }

func (c *session) seal() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return c.accepted
}

func (c *session) breakerReason() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.breaker
}

func (c *session) refuses() error {
	switch {
	case c.accepted:
		return fmt.Errorf("%w: your turn is already recorded, there is no second call", domain.ErrConflict)
	case c.closed:
		return fmt.Errorf("%w: your turn is over", domain.ErrConflict)
	case c.breaker != "":
		return fmt.Errorf("%w: a circuit breaker stopped this turn: %s", domain.ErrConflict, c.breaker)
	}
	return nil
}

func (c *session) markBreaker(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.breaker = reason
}

func (s *Service) sessionOf(id domain.RunID) (*session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.live[id]
	return sess, ok
}

func (s *Service) RoomOfRun(id domain.RunID) (domain.RoomID, bool) {
	sess, ok := s.sessionOf(id)
	if !ok {
		return "", false
	}
	return sess.room, true
}

func (s *Service) liveSession(id domain.RunID) (*session, error) {
	sess, ok := s.sessionOf(id)
	if !ok {
		return nil, fmt.Errorf("%w: run %s is not taking a turn in a war room", domain.ErrNotFound, id)
	}
	return sess, nil
}

func (s *Service) accept(sess *session, err error) error {
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			sess.end()
		}
		return err
	}
	sess.accepted = true
	close(sess.done)
	return nil
}

func (s *Service) Say(ctx context.Context, id domain.RunID, in SayInput) (Ack, error) {
	sess, err := s.liveSession(id)
	if err != nil {
		return Ack{}, err
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if err := sess.refuses(); err != nil {
		return Ack{}, err
	}
	if err := s.checkRefs(ctx, sess, in.Refs); err != nil {
		return Ack{}, err
	}
	_, err = s.repo.UpdateRoom(context.WithoutCancel(ctx), sess.room, func(r domain.Room) (domain.Room, []domain.Event, error) {
		return r.Say(domain.RoomSay{
			Turn: sess.turn.Number, Persona: sess.speaker.ID(), Name: sess.speaker.Name().String(), Run: id,
			Stance: domain.RoomStance(in.Stance), Text: in.Text, Refs: in.Refs,
		}, s.env.Now())
	})
	if err := s.accept(sess, err); err != nil {
		return Ack{}, err
	}
	return Ack{Turn: sess.turn.Number, Note: "Recorded as turn " + strconv.Itoa(sess.turn.Number) + ". Stop working: the room goes on without you."}, nil
}

func (s *Service) Moderate(ctx context.Context, id domain.RunID, in ModerateInput) (Ack, error) {
	sess, err := s.liveSession(id)
	if err != nil {
		return Ack{}, err
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if err := sess.refuses(); err != nil {
		return Ack{}, err
	}
	moderation, err := moderationOf(sess, id, in)
	if err != nil {
		return Ack{}, err
	}
	_, err = s.repo.UpdateRoom(context.WithoutCancel(ctx), sess.room, func(r domain.Room) (domain.Room, []domain.Event, error) {
		return r.Moderate(moderation, s.env.Now())
	})
	if err := s.accept(sess, err); err != nil {
		return Ack{}, err
	}
	return Ack{Turn: sess.turn.Number, Note: "Recorded as turn " + strconv.Itoa(sess.turn.Number) + ". Stop working: the room goes on without you."}, nil
}

func moderationOf(sess *session, id domain.RunID, in ModerateInput) (domain.RoomModeration, error) {
	action := domain.RoomAction(in.Action)
	out := domain.RoomModeration{Turn: sess.turn.Number, Persona: sess.speaker.ID(), Run: id, Action: action, Text: in.Text, Rationale: in.Rationale}
	if action != domain.RoomActionPropose {
		if strings.TrimSpace(in.Decision) != "" {
			return out, fmt.Errorf("%w: decision is only for the action propose", domain.ErrInvalid)
		}
		return out, nil
	}
	if strings.TrimSpace(in.Text) != "" {
		return out, fmt.Errorf("%w: a proposal puts its words in decision, not in text", domain.ErrInvalid)
	}
	out.Text = in.Decision
	return out, nil
}

func (s *Service) Context(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	if sess, ok := s.sessionOf(id); ok {
		reopened, err := s.runs.Reopen(ctx, id, toolOf(sess.turn), s, sess.checkout() != "")
		return reopened, err == nil, err
	}
	return run.TaskRun{}, false, nil
}

func (s *Service) RunEnded(id domain.RunID, _ domain.Outcome) {
	if sess, ok := s.sessionOf(id); ok {
		sess.end()
	}
	s.wake()
}

func (s *Service) RunInterrupted(id domain.RunID, _ domain.InterruptReason) {
	if sess, ok := s.sessionOf(id); ok {
		sess.end()
	}
	s.wake()
}

func (s *Service) RunBreakerTripped(id domain.RunID, trip domain.BreakerTrip) {
	if sess, ok := s.sessionOf(id); ok && trip.Action != domain.BreakerSteer {
		sess.markBreaker(trip.Detail)
	}
}

func (s *Service) TurnCompleted(id domain.RunID) {
	if sess, ok := s.sessionOf(id); ok {
		sess.end()
	}
}

func (s *Service) LaneOpened() { s.wake() }
