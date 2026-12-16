package room

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	WaitRuntime = "claude"
	WaitPaused  = "paused"
	WaitPersona = "persona"
	WaitSlots   = "slots"
	WaitAnswer  = "answer"
)

type loop struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
	waits  map[int]string
	runs   map[int]domain.RunID
}

var errTurnGone = errors.New("room: the turn is no longer next")

type ending int

const (
	endedBySaying ending = iota
	endedByRun
	endedByCancel
	endedByRoom
)

func (s *Service) start(id domain.RoomID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.loops[id] != nil {
		return
	}
	ctx, cancel := context.WithCancelCause(s.root)
	l := &loop{cancel: cancel, done: make(chan struct{}), waits: map[int]string{}, runs: map[int]domain.RunID{}}
	s.loops[id] = l
	s.loopsEnd.Go(func() {
		defer func() {
			close(l.done)
			cancel(nil)
			s.mu.Lock()
			if s.loops[id] == l {
				delete(s.loops, id)
			}
			s.mu.Unlock()
		}()
		s.drive(ctx, id, l)
	})
}

func (s *Service) stop(ctx context.Context, id domain.RoomID) {
	s.mu.Lock()
	l := s.loops[id]
	s.mu.Unlock()
	if l == nil {
		return
	}
	l.cancel(errRoomEnded)
	select {
	case <-l.done:
	case <-ctx.Done():
	}
}

func (s *Service) pause(ctx context.Context) {
	select {
	case <-s.env.After(s.settings.PollEvery):
	case <-ctx.Done():
	}
}

func (s *Service) drive(ctx context.Context, id domain.RoomID, l *loop) {
	for ctx.Err() == nil {
		r, err := s.repo.GetRoom(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return
		}
		if err != nil {
			s.settings.Logger.Warn("room: a war room could not be read", "room", id.String(), "error", err)
			s.pause(ctx)
			continue
		}
		if !r.State().Live() {
			if r.State() == domain.RoomStateDecided && r.Decision().By == domain.RoomByEngine {
				s.announce(context.WithoutCancel(ctx), r)
			}
			return
		}
		turns := r.Next()
		if len(turns) == 0 {
			return
		}
		var turning sync.WaitGroup
		for _, t := range turns {
			turning.Go(func() { s.play(ctx, id, l, t) })
		}
		turning.Wait()
	}
}

func stillNext(r domain.Room, number int) bool {
	return r.State().Live() && slices.ContainsFunc(r.Next(), func(t domain.RoomTurn) bool { return t.Number == number })
}

func (s *Service) play(ctx context.Context, id domain.RoomID, l *loop, turn domain.RoomTurn) {
	for ctx.Err() == nil {
		people, err := s.people(ctx)
		switch {
		case err != nil:
			s.settings.Logger.Warn("room: the roster could not be read for a turn", "room", id.String(), "turn", turn.Number, "error", err)
			s.pause(ctx)
			continue
		case people.byID[turn.Speaker].ID() == "":
			s.escalateRoom(ctx, id, people.leftText(turn.Speaker))
			return
		}
		sess := newSession(id, turn, people.byID[turn.Speaker])
		runID, err := s.startTurn(ctx, l, people, sess)
		switch {
		case err == nil:
		case ctx.Err() != nil, errors.Is(err, run.ErrShuttingDown), errors.Is(err, errTurnGone):
			return
		case errors.Is(err, domain.ErrInvalid):
			s.escalate(ctx, sess, fmt.Sprintf("The turn of %s could not be started: %s", sess.speaker.Name(), domain.OneLine(err.Error())))
			return
		default:
			if !s.failed(ctx, sess, "", "the turn could not start: "+domain.OneLine(err.Error())) {
				return
			}
			continue
		}
		result := s.await(ctx, sess)
		accepted := sess.seal()
		s.finish(l, sess, runID)
		if !s.settle(ctx, sess, runID, accepted, result) {
			return
		}
	}
}

func (s *Service) settle(ctx context.Context, sess *session, runID domain.RunID, accepted bool, result ending) bool {
	switch {
	case accepted, ctx.Err() != nil, result == endedByRoom:
		return false
	case sess.breakerReason() != "":
		s.escalate(ctx, sess, fmt.Sprintf("%s was stopped by a circuit breaker in turn %d: %s", sess.speaker.Name(), sess.turn.Number, sess.breakerReason()))
		return false
	case result == endedByRun && s.runs.Paused():
		return true
	case s.waitedIn(ctx, sess, runID):
		return true
	}
	return s.failed(ctx, sess, runID, "the turn ended without its tool call")
}

func (s *Service) failed(ctx context.Context, sess *session, runID domain.RunID, reason string) bool {
	n := sess.turn.Number
	updated, err := s.repo.UpdateRoom(context.WithoutCancel(ctx), sess.room, func(r domain.Room) (domain.Room, []domain.Event, error) {
		return r.FailTurn(n, runID, reason, sess.speaker.Name().String(), s.env.Now())
	})
	if err != nil {
		if !errors.Is(err, domain.ErrConflict) {
			s.settings.Logger.Warn("room: a failed turn could not be recorded", "room", sess.room.String(), "turn", n, "error", err)
			s.pause(ctx)
		}
		return false
	}
	return updated.State().Live()
}

func (s *Service) escalate(ctx context.Context, sess *session, reason string) {
	s.escalateRoom(ctx, sess.room, reason)
}

func (s *Service) escalateRoom(ctx context.Context, id domain.RoomID, reason string) {
	_, err := s.repo.UpdateRoom(context.WithoutCancel(ctx), id, func(r domain.Room) (domain.Room, []domain.Event, error) {
		return r.Escalate(reason, s.env.Now())
	})
	if err != nil && !errors.Is(err, domain.ErrConflict) {
		s.settings.Logger.Warn("room: a war room could not be sent to the owner", "room", id.String(), "error", err)
		s.pause(ctx)
	}
}

func (c crowd) leftText(id domain.PersonaID) string {
	if name, ok := c.gone[id]; ok {
		return name + " was sent home, so this war room needs you."
	}
	return id.String() + " is no longer on the roster, so this war room needs you."
}

func (s *Service) startTurn(ctx context.Context, l *loop, people crowd, sess *session) (domain.RunID, error) {
	n := sess.turn.Number
	defer s.setWait(l, n, "")
	for {
		woken := s.waiter()
		room, err := s.repo.GetRoom(ctx, sess.room)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return "", errTurnGone
		case err == nil && !stillNext(room, n):
			return "", errTurnGone
		}
		kind := ""
		if err == nil && s.held(ctx, sess) {
			kind = WaitAnswer
		} else if err == nil {
			var id domain.RunID
			if id, err = s.tryStart(ctx, l, room, people, sess); err == nil {
				return id, nil
			}
			if kind = waitOf(err); kind == "" {
				return "", err
			}
		} else {
			s.settings.Logger.Warn("room: a war room could not be read before a turn", "room", sess.room.String(), "turn", n, "error", err)
		}
		s.setWait(l, n, kind)
		select {
		case <-woken:
		case <-s.env.After(s.settings.PollEvery):
		case <-ctx.Done():
			return "", context.Cause(ctx)
		}
	}
}

func (s *Service) held(ctx context.Context, sess *session) bool {
	if s.asks == nil {
		return false
	}
	holds, err := s.asks.Holds(ctx)
	if err != nil {
		s.settings.Logger.Warn("room: the open questions could not be read, the turn waits", "room", sess.room.String(), "turn", sess.turn.Number, "error", err)
		return true
	}
	return holds.Turn(sess.room, sess.speaker.ID())
}

func (s *Service) waitedIn(ctx context.Context, sess *session, runID domain.RunID) bool {
	if s.asks == nil {
		return false
	}
	waited, err := s.asks.WaitedIn(ctx, runID)
	if err != nil {
		s.settings.Logger.Warn("room: whether the turn waited for an answer could not be read, the turn waits", "room", sess.room.String(), "turn", sess.turn.Number, "error", err)
		return true
	}
	return waited
}

func waitOf(err error) string {
	switch {
	case errors.Is(err, run.ErrRuntimeUnusable):
		return WaitRuntime
	case errors.Is(err, run.ErrLanePaused):
		return WaitPaused
	case errors.Is(err, run.ErrPersonaBusy):
		return WaitPersona
	case errors.Is(err, run.ErrRunBusy):
		return WaitSlots
	}
	return ""
}

func toolOf(t domain.RoomTurn) Tool {
	if t.Part == domain.RoomPartSummary || t.Part == domain.RoomPartProposal {
		return ToolModerate
	}
	return ToolSay
}

func (s *Service) tryStart(ctx context.Context, l *loop, room domain.Room, people crowd, sess *session) (domain.RunID, error) {
	if err := s.runs.CanStart(ctx, sess.speaker.ID()); err != nil {
		return "", err
	}
	id, err := domain.ParseRunID(s.env.NewID())
	if err != nil {
		return "", err
	}
	parties := room.Parties()
	folder := FolderPrefix + room.ID().String() + "-" + strconv.Itoa(sess.turn.Number)
	files, folderTaken := s.copyOther(ctx, room, s.checkoutFor(ctx, room, sess.turn, folder))
	sess.setFiles(files)
	prompt := BuildPrompt(PacketInput{Room: room, Turn: sess.turn, Roles: [2]domain.Role{people.byID[parties[0]].Role(), people.byID[parties[1]].Role()}, Files: files.dir != "", Copies: len(files.copies) > 0, CopiesRefused: folderTaken})
	s.mu.Lock()
	s.live[id] = sess
	s.mu.Unlock()
	err = s.runs.Start(ctx, StartTurn{
		RunID: id, Persona: sess.speaker, Tier: sess.turn.Tier, Folder: folder, Dir: files.dir,
		Prompt: prompt, Tool: toolOf(sess.turn), Agent: s,
	})
	if err != nil {
		s.mu.Lock()
		delete(s.live, id)
		s.mu.Unlock()
		s.runs.Close(id)
		s.discardDir(sess)
		return "", err
	}
	s.mu.Lock()
	l.runs[sess.turn.Number] = id
	s.mu.Unlock()
	return id, nil
}

func (s *Service) await(ctx context.Context, sess *session) ending {
	for {
		select {
		case <-sess.done:
			return endedBySaying
		case <-sess.ended:
			return endedByRun
		case <-ctx.Done():
			return endedByCancel
		case <-s.env.After(s.settings.PollEvery):
		}
		if r, err := s.repo.GetRoom(ctx, sess.room); err == nil && !stillNext(r, sess.turn.Number) {
			return endedByRoom
		}
	}
}

func (s *Service) finish(l *loop, sess *session, id domain.RunID) {
	turn := sess.turn.Number
	ctx, cancel := context.WithTimeout(context.Background(), stopGrace)
	defer cancel()
	if err := s.runs.Stop(ctx, id); err != nil && !errors.Is(err, domain.ErrConflict) && !errors.Is(err, domain.ErrNotFound) {
		s.settings.Logger.Warn("room: the run of a turn could not be stopped", "run", id.String(), "error", err)
	}
	s.runs.Close(id)
	s.discardDir(sess)
	s.mu.Lock()
	delete(s.live, id)
	delete(l.runs, turn)
	s.mu.Unlock()
}

func (s *Service) setWait(l *loop, turn int, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == "" {
		delete(l.waits, turn)
		return
	}
	l.waits[turn] = kind
}

func (s *Service) waitingOf(id domain.RoomID) (waiting string, turnRun domain.RunID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.loops[id]
	if l == nil {
		return "", ""
	}
	if turns := slices.Sorted(maps.Keys(l.waits)); len(turns) > 0 {
		waiting = l.waits[turns[0]]
	}
	if turns := slices.Sorted(maps.Keys(l.runs)); len(turns) > 0 {
		turnRun = l.runs[turns[0]]
	}
	return waiting, turnRun
}

func (s *Service) wake() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.woken)
	s.woken = make(chan struct{})
}

func (s *Service) waiter() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.woken
}
