package memory

import (
	"cmp"
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Store) NoteSchedule(_ context.Context, note domain.ScheduleNote) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scheduleNotes = append(slices.DeleteFunc(s.scheduleNotes, func(c domain.ScheduleCard) bool { return c.ScheduleID == note.ScheduleID }),
		domain.ScheduleCard{ScheduleNote: note, Seq: uint64(len(s.events))})
	return nil
}

func (s *Store) ScheduleNotes(_ context.Context, persona domain.PersonaID) ([]domain.ScheduleCard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.ScheduleCard
	for _, card := range s.scheduleNotes {
		if card.Persona == persona {
			out = append(out, card)
		}
	}
	slices.SortFunc(out, func(a, b domain.ScheduleCard) int {
		return cmp.Or(cmp.Compare(a.Seq, b.Seq), cmp.Compare(a.ScheduleID, b.ScheduleID))
	})
	return out, nil
}
