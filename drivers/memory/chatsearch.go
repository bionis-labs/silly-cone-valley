package memory

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
)

func (s *Store) ChatLines(_ context.Context, terms []string, before uint64, visit func(chatsearch.Line) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	from := uint64(len(s.events))
	if before != 0 {
		from = min(from, before-1)
	}
	for seq := from; seq > 0; seq-- {
		line, said := s.chatLine(seq)
		if said && hasEveryTerm(line.Text, terms) && !visit(line) {
			return nil
		}
	}
	return nil
}

func (s *Store) ChatAround(_ context.Context, seq uint64, each int) ([]chatsearch.Line, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	anchor, said := s.chatLine(seq)
	if !said || anchor.Run == "" {
		return nil, fmt.Errorf("%w: message %d", domain.ErrNotFound, seq)
	}
	var earlier, later []chatsearch.Line
	for at := seq - 1; at > 0 && len(earlier) < each; at-- {
		if line, said := s.chatLine(at); said && line.Run == anchor.Run {
			earlier = append(earlier, line)
		}
	}
	for at := seq + 1; at <= uint64(len(s.events)) && len(later) < each; at++ {
		if line, said := s.chatLine(at); said && line.Run == anchor.Run {
			later = append(later, line)
		}
	}
	slices.Reverse(earlier)
	return append(append(earlier, anchor), later...), nil
}

func (s *Store) chatLine(seq uint64) (chatsearch.Line, bool) {
	if seq == 0 || seq > uint64(len(s.events)) {
		return chatsearch.Line{}, false
	}
	line := chatsearch.Line{Seq: seq, At: s.events[seq-1].OccurredAt()}
	switch e := s.events[seq-1].(type) {
	case domain.RunMessage:
		line.Run, line.Owner, line.Text = e.RunID, e.Role == domain.RoleOwner, e.Text
		if r, found := s.runs[e.RunID]; found {
			line.Persona, line.Workspace = r.PersonaID(), r.Workspace().String()
		}
	case domain.RoomSaid:
		line.Run, line.Persona, line.Room, line.Owner, line.Text = e.Run, e.Persona, e.RoomID, e.Part == domain.RoomPartOwner, e.Text
	default:
		return chatsearch.Line{}, false
	}
	return line, true
}

func hasEveryTerm(text string, terms []string) bool {
	words := chatsearch.Words([]rune(text))
	for _, term := range terms {
		folded := chatsearch.Fold(term)
		if !slices.ContainsFunc(words, func(w chatsearch.Word) bool { return strings.HasPrefix(chatsearch.Fold(w.Text), folded) }) {
			return false
		}
	}
	return true
}
