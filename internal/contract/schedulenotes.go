package contract

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func ScheduleNotes(t *testing.T, newStore StoreFactory) {
	t.Helper()
	s := newStore(t)
	note := func(id domain.ScheduleID, persona domain.PersonaID, change domain.ScheduleChange) domain.ScheduleNote {
		return domain.ScheduleNote{ScheduleID: id, Persona: persona, Run: "aaaaaaaa-aaaa-4aaa-8aaa-000000000001", Change: change, Name: "Errors", Was: "Every minute", At: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)}
	}
	saved := func(id domain.ScheduleID) {
		schedule, events := newSchedule(t, id, sampleScheduleInput())
		require.NoError(t, s.SaveSchedule(t.Context(), schedule, events...))
	}

	saved(scheduleOne)
	require.NoError(t, s.NoteSchedule(t.Context(), note(scheduleOne, "erlich", domain.ScheduleMade)))
	saved(scheduleTwo)
	require.NoError(t, s.NoteSchedule(t.Context(), note(scheduleTwo, "erlich", domain.ScheduleMade)))
	first, err := s.ScheduleNotes(t.Context(), "erlich")
	require.NoError(t, err)
	require.Len(t, first, 2)
	require.Equal(t, note(scheduleOne, "erlich", domain.ScheduleMade), first[0].ScheduleNote)
	require.Positive(t, first[0].Seq)
	require.Greater(t, first[1].Seq, first[0].Seq, "a note stands after the events so far")

	require.NoError(t, s.RemoveSchedule(t.Context(), scheduleOne, domain.ScheduleRemoved{ScheduleID: scheduleOne, At: time.Date(2026, 11, 25, 13, 0, 0, 0, time.UTC)}))
	require.NoError(t, s.NoteSchedule(t.Context(), note(scheduleOne, "erlich", domain.ScheduleRemoval)))

	moved, err := s.ScheduleNotes(t.Context(), "erlich")
	require.NoError(t, err)
	require.Len(t, moved, 2, "one note a schedule, at its newest change")
	require.Equal(t, scheduleOne, moved[1].ScheduleID)
	require.Equal(t, domain.ScheduleRemoval, moved[1].Change)
	require.Greater(t, moved[1].Seq, moved[0].Seq)
	others, err := s.ScheduleNotes(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Empty(t, others)
}
