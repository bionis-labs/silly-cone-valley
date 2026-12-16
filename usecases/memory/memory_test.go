package memory_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
)

type notes struct {
	saved map[domain.PersonaID][]memory.Note
	runs  map[domain.PersonaID][]domain.RunID
}

func (n *notes) Save(_ context.Context, p domain.PersonaID, run domain.RunID, note memory.Note) error {
	n.saved[p] = append(n.saved[p], note)
	n.runs[p] = append(n.runs[p], run)
	return nil
}
func (n *notes) List(_ context.Context, p domain.PersonaID) ([]memory.Note, error) {
	return append([]memory.Note(nil), n.saved[p]...), nil
}

type log map[domain.PersonaID][]memory.LogEntry

func (l log) Entries(_ context.Context, p domain.PersonaID, _ domain.Role) ([]memory.LogEntry, error) {
	return append([]memory.LogEntry(nil), l[p]...), nil
}

var day = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)

const chatRun domain.RunID = "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61"

func rig(t *testing.T) (*memory.Service, *notes, log) {
	t.Helper()
	store := memorydriver.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	n, l := &notes{saved: map[domain.PersonaID][]memory.Note{}, runs: map[domain.PersonaID][]domain.RunID{}}, log{}
	return memory.New(n, l, store, func() time.Time { return day }), n, l
}

func TestRecall_APersonaReadsItsOwnMemoryAndAnyOtherPersonasToo(t *testing.T) {
	svc, n, l := rig(t)
	n.saved["dinesh"] = []memory.Note{{Title: "Shapes", Text: "registry.go lists every shape on its own line", At: day}}
	l["dinesh"] = []memory.LogEntry{{At: day, Kind: "task", Subject: "Build the circle", Text: "submitted commit 3fa9c1e"}}

	own, err := svc.Recall(t.Context(), "dinesh", "", "")
	require.NoError(t, err)
	require.Len(t, own.Notes, 1)
	require.Len(t, own.Log, 1)
	for _, asker := range []domain.PersonaID{"erlich", "gilfoyle", "bighead"} {
		other, err := svc.Recall(t.Context(), asker, "dinesh", "")
		require.NoError(t, err, string(asker))
		require.Len(t, other.Log, 1)
		require.Len(t, other.Notes, 1)
	}
	_, err = svc.Recall(t.Context(), "dinesh", "nobody", "")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRecall_AQueryRanksByHowManyOfItsWordsMatchAndEmptyReturnsTheNewest(t *testing.T) {
	svc, n, l := rig(t)
	n.saved["dinesh"] = []memory.Note{
		{Title: "Tests", Text: "table tests are my habit", At: day},
		{Title: "Shapes", Text: "registry list of shapes and circle formulas", At: day.Add(-time.Hour)},
	}
	l["dinesh"] = []memory.LogEntry{
		{At: day.Add(-2 * time.Hour), Kind: "task", Subject: "Build the circle", Text: "commit 3fa9c1e"},
		{At: day, Kind: "task", Subject: "Document it", Text: "commit 9b2d4aa"},
	}

	hit, err := svc.Recall(t.Context(), "dinesh", "dinesh", "which commit did the circle get?")
	require.NoError(t, err)
	require.Equal(t, "Shapes", hit.Notes[0].Title)
	require.Equal(t, "Build the circle", hit.Log[0].Subject, "two of the question's words match it, one matches the other entry")
	require.Contains(t, hit.Log[0].Text, "3fa9c1e")

	recent, err := svc.Recall(t.Context(), "dinesh", "dinesh", "")
	require.NoError(t, err)
	require.Equal(t, "Tests", recent.Notes[0].Title, "newest first")
	require.Equal(t, "Document it", recent.Log[0].Subject)
	require.Contains(t, recent.Text(), "Work log, newest first")
}

func TestRemember_ChecksTheNoteAndKeepsItForThePersonaThatWroteIt(t *testing.T) {
	svc, n, _ := rig(t)

	remembered, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "  Reviews  ", "  Ask for a test that fails when the behavior breaks.  ")
	require.NoError(t, err)

	require.Equal(t, memory.Note{Title: "Reviews", Text: "Ask for a test that fails when the behavior breaks.", At: day}, remembered.Note)
	require.False(t, remembered.Proposed)
	require.Len(t, n.saved["gilfoyle"], 1)
	require.Equal(t, []domain.RunID{chatRun}, n.runs["gilfoyle"], "the note names the run that saved it")
	for name, c := range map[string]struct{ title, text string }{
		"no title": {"", "x"}, "a title with a line break": {"a\nb", "x"}, "no text": {"t", " "},
		"a long title": {strings.Repeat("t", domain.MaxNoteTitleRunes+1), "x"}, "a long note": {"t", strings.Repeat("x", domain.MaxNoteTextRunes+1)},
	} {
		_, err := svc.Remember(t.Context(), "gilfoyle", chatRun, c.title, c.text)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	_, err = svc.Remember(t.Context(), "nobody", chatRun, "t", "x")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRemember_RefusesPastTheLimitSoANoteFolderCannotGrowWithoutEnd(t *testing.T) {
	svc, n, _ := rig(t)
	n.saved["dinesh"] = make([]memory.Note, memory.MaxNotes)

	_, err := svc.Remember(t.Context(), "dinesh", chatRun, "one more", "x")

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestRecall_TheRecollectionCarriesTheClocksLocationSoItsTextIsLocalTime(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	store := memorydriver.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	at := time.Date(2026, 12, 3, 12, 31, 0, 0, time.UTC)
	n, l := &notes{saved: map[domain.PersonaID][]memory.Note{}, runs: map[domain.PersonaID][]domain.RunID{}}, log{}
	l["dinesh"] = []memory.LogEntry{{At: at, Kind: "goal", Subject: "Pushed the goal", Text: "the branch is on origin"}}
	svc := memory.New(n, l, store, func() time.Time { return at.In(santiago) })

	for _, query := range []string{"", "pushed"} {
		got, err := svc.Recall(t.Context(), "dinesh", "", query)

		require.NoError(t, err)
		require.Equal(t, "America/Santiago", got.Zone.String(), query)
		require.Contains(t, got.Text(), "- 2026-12-03 09:31 -03:00 Pushed the goal", query)
	}
}
