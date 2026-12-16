package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
)

type proposer struct {
	got     []domain.Note
	waiting int
	err     error
}

func (p *proposer) Propose(_ context.Context, _ domain.PersonaID, _ domain.RunID, note domain.Note) (int, error) {
	if p.err != nil {
		return 0, p.err
	}
	p.got = append(p.got, note)
	return p.waiting, nil
}

func asking(t *testing.T, mode func(domain.Persona) domain.Persona) (*memory.Service, *notes, *proposer) {
	t.Helper()
	store := memorydriver.NewStore()
	for _, p := range domain.Cast() {
		if p.ID() == "gilfoyle" {
			p = mode(p)
		}
		require.NoError(t, store.Save(t.Context(), p))
	}
	n := &notes{saved: map[domain.PersonaID][]memory.Note{}, runs: map[domain.PersonaID][]domain.RunID{}}
	pr := &proposer{waiting: 3}
	return memory.New(n, log{}, store, func() time.Time { return day }).WithProposer(pr), n, pr
}

func proposalsOn(p domain.Persona) domain.Persona {
	next, _, _ := p.SetNotes(true, true, day)
	return next
}

func TestRemember_WithProposalsOnHandsTheNoteToTheProposerAndWritesNothing(t *testing.T) {
	svc, n, pr := asking(t, proposalsOn)

	got, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "  Reviews  ", "Ask for a failing test.")

	require.NoError(t, err)
	require.True(t, got.Proposed)
	require.Equal(t, 3, got.Waiting)
	require.Equal(t, "Reviews", got.Note.Title)
	require.Empty(t, n.saved["gilfoyle"], "nothing reaches the vault before the owner accepts")
	require.Len(t, pr.got, 1)
	require.Equal(t, "Reviews", pr.got[0].Title())
}

func TestRemember_WithProposalsOnStillChecksTheNote(t *testing.T) {
	svc, _, pr := asking(t, proposalsOn)

	_, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "", "x")

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, pr.got)
}

func TestRemember_WithProposalsOnAndTheProposersRefusalPassesItOnAndWritesNothing(t *testing.T) {
	svc, n, pr := asking(t, proposalsOn)
	pr.err = errors.New("too many waiting")

	_, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "Reviews", "x")

	require.ErrorContains(t, err, "too many waiting")
	require.Empty(t, n.saved["gilfoyle"])
}

func TestRemember_WithProposalsOnAndNoProposerWiredRefusesRatherThanSavingAtOnce(t *testing.T) {
	svc, n, _ := asking(t, proposalsOn)
	svc.WithProposer(nil)

	_, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "Reviews", "x")

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, n.saved["gilfoyle"])
}

func TestRemember_WithNotesOffRefusesEvenWhenProposalsAreChosen(t *testing.T) {
	svc, n, pr := asking(t, func(p domain.Persona) domain.Persona {
		next, _, _ := p.SetNotes(false, true, day)
		return next
	})

	_, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "Reviews", "x")

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Carry on without a note")
	require.Empty(t, n.saved["gilfoyle"])
	require.Empty(t, pr.got)
}

func TestRemember_WithProposalsOffSavesAtOnceAndNeverCallsTheProposer(t *testing.T) {
	svc, n, pr := asking(t, func(p domain.Persona) domain.Persona { return p })

	got, err := svc.Remember(t.Context(), "gilfoyle", chatRun, "Reviews", "x")

	require.NoError(t, err)
	require.False(t, got.Proposed)
	require.Len(t, n.saved["gilfoyle"], 1)
	require.Empty(t, pr.got)
}
