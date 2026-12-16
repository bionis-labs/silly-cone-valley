package memory_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
)

func switchedOff(t *testing.T) (*memory.Service, *notes) {
	t.Helper()
	store := memorydriver.NewStore()
	for _, p := range domain.Cast() {
		if p.ID() == "gilfoyle" {
			quiet, _, err := p.SetNotesEnabled(false, day)
			require.NoError(t, err)
			p = quiet
		}
		require.NoError(t, store.Save(t.Context(), p))
	}
	n := &notes{saved: map[domain.PersonaID][]memory.Note{"gilfoyle": {{Title: "Old", Text: "Kept.", At: day}}}, runs: map[domain.PersonaID][]domain.RunID{}}
	return memory.New(n, log{}, store, func() time.Time { return day }), n
}

func TestRemember_RefusesWhenTheOwnerSwitchedNotesOffAndSaysWhatToDo(t *testing.T) {
	svc, n := switchedOff(t)

	_, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "Reviews", "Ask for a failing test.")

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Carry on without a note")
	require.Len(t, n.saved["gilfoyle"], 1, "nothing new was saved")
	require.Empty(t, n.runs["gilfoyle"])
}

func TestRemember_ASwitchedOffPersonaDoesNotStopAnyoneElseSavingAndStillReadsTheirNotes(t *testing.T) {
	svc, n := switchedOff(t)

	_, err := svc.Remember(t.Context(), "dinesh", chatRun, "Cache keys", "Hash the whole request.")
	require.NoError(t, err)
	require.Len(t, n.saved["dinesh"], 1)

	recalled, err := svc.Recall(t.Context(), "gilfoyle", "gilfoyle", "")
	require.NoError(t, err)
	require.Len(t, recalled.Notes, 1, "notes already saved stay readable")
}

func TestNotesEnabled_ReadsTheSwitchAndTreatsAnUnknownPersonaAsOn(t *testing.T) {
	svc, _ := switchedOff(t)

	require.False(t, svc.NotesEnabled(t.Context(), "gilfoyle"))
	require.True(t, svc.NotesEnabled(t.Context(), "dinesh"))
	require.True(t, svc.NotesEnabled(t.Context(), "nobody"), "the refusal of Remember is the guard, so a read that fails does not hide the tool")
}
