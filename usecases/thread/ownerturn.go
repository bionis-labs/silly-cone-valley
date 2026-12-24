package thread

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type speaker int

const (
	byOwner speaker = iota
	byOwnersAnswer
	byEngine
)

type turn struct {
	owner      bool
	engineRun  string
	ownerWaits string
}

func (s *Service) OwnerAsked(persona domain.PersonaID) bool {
	defer s.lockDelivery(persona)()
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	return s.turns[persona].owner
}

func (s *Service) noteTurn(persona domain.PersonaID, run string, during bool, by speaker) {
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	t := s.turns[persona]
	switch by {
	case byOwnersAnswer:
		t.owner = true
	case byOwner:
		switch {
		case !during && t.engineRun != run:
			t.owner, t.ownerWaits = true, ""
		case !t.owner:
			t.ownerWaits = run
		}
	case byEngine:
		t.owner, t.engineRun = false, run
		if !during {
			t.ownerWaits = ""
		}
	}
	s.turns[persona] = t
}

func (s *Service) TurnEnded(run domain.RunID) {
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	for persona, t := range s.turns {
		if t.engineRun == run.String() {
			t.engineRun = ""
		}
		if t.ownerWaits == run.String() {
			t.owner, t.ownerWaits = true, ""
		}
		s.turns[persona] = t
	}
}

func (s *Service) SendToRun(ctx context.Context, runID, text string) error {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return err
	}
	persona, err := s.runs.PersonaOf(ctx, id)
	if err != nil {
		return err
	}
	return s.intoRun(ctx, persona, runID, text, byOwner)
}

func (s *Service) Answer(ctx context.Context, persona domain.PersonaID, run domain.RunID, text string, owners bool) (domain.RunID, error) {
	by := byEngine
	if owners {
		by = byOwnersAnswer
	}
	switch {
	case run != "":
		return run, s.intoRun(ctx, persona, run.String(), text, by)
	case owners:
		sent, err := s.send(ctx, persona.String(), text, by)
		return domain.RunID(sent.RunID), err
	}
	chat, delivered, err := s.Offer(ctx, persona, text)
	if err == nil && !delivered {
		err = fmt.Errorf("%w: the conversation cannot take a colleague's answer yet", domain.ErrConflict)
	}
	return chat, err
}

func (s *Service) intoRun(ctx context.Context, persona domain.PersonaID, runID, text string, by speaker) error {
	defer s.lockDelivery(persona)()
	live, held, err := s.runs.LiveOf(ctx, persona)
	if err != nil {
		return err
	}
	if err := s.runs.Send(ctx, runID, text); err != nil {
		return err
	}
	if held && live.Chat && live.ID == runID {
		if engineWrote(text) {
			by = byEngine
		}
		s.noteTurn(persona, runID, live.TurnRunning, by)
	}
	return nil
}
