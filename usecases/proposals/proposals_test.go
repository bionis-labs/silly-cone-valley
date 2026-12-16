package proposals_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
)

var day = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

type writtenNote struct {
	persona domain.PersonaID
	run     domain.RunID
	note    domain.Note
	at      time.Time
	id      domain.RecordID
}

type vault struct {
	mu      sync.Mutex
	written []writtenNote
	failing error
}

func (v *vault) Find(ctx context.Context, persona domain.PersonaID, note domain.Note, at time.Time) (domain.RecordID, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, w := range v.written {
		if w.persona == persona && w.note == note && w.at.Equal(at) {
			return w.id, true, nil
		}
	}
	return "", false, nil
}

func (v *vault) SaveAccepted(ctx context.Context, persona domain.PersonaID, run domain.RunID, note domain.Note, at time.Time) (domain.RecordID, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.failing != nil {
		return "", v.failing
	}
	id := domain.RecordID(fmt.Sprintf("personas/%s/notes/%d-%s", persona, len(v.written)+1, "reviews"))
	v.written = append(v.written, writtenNote{persona, run, note, at, id})
	return id, nil
}

func (v *vault) count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.written)
}

type environment struct {
	mu sync.Mutex
	n  int
}

func (e *environment) Now() time.Time { return day }

func (e *environment) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

func rig(t *testing.T) (*proposals.Service, *vault, *memorydriver.Store) {
	t.Helper()
	store := memorydriver.NewStore()
	v := &vault{}
	return proposals.New(store, v, &environment{}), v, store
}

func propose(t *testing.T, svc *proposals.Service, persona domain.PersonaID, title string) string {
	t.Helper()
	note, err := domain.ParseNote(title, "Ask for a failing test first.")
	require.NoError(t, err)
	_, err = svc.Propose(t.Context(), persona, "run-1", note)
	require.NoError(t, err)
	listing, err := svc.ListProposals(t.Context())
	require.NoError(t, err)
	for _, view := range listing.Views {
		if view.Title == title && view.State == "pending" {
			return view.ID
		}
	}
	require.FailNow(t, "the proposal is not listed as pending")
	return ""
}

func eventNames(t *testing.T, store *memorydriver.Store) []string {
	t.Helper()
	entries, err := store.After(t.Context(), 0, 100)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	return names
}

func TestPropose_KeepsTheNoteOutOfTheVaultAndTellsHowManyAreWaiting(t *testing.T) {
	svc, v, store := rig(t)
	note, err := domain.ParseNote("Reviews", "Ask for a failing test first.")
	require.NoError(t, err)

	first, err := svc.Propose(t.Context(), "gilfoyle", "run-1", note)
	require.NoError(t, err)
	second, err := svc.Propose(t.Context(), "gilfoyle", "run-1", note)
	require.NoError(t, err)

	require.Equal(t, []int{1, 2}, []int{first, second})
	require.Zero(t, v.count())
	require.Equal(t, []string{"memory.proposed", "memory.proposed"}, eventNames(t, store))
}

func TestPropose_RefusesTheNoteTheOwnerCouldNeverAcceptAndRecordsNothing(t *testing.T) {
	svc, _, store := rig(t)
	note, err := domain.ParseNote("Re‮views", "x")
	require.NoError(t, err)

	_, err = svc.Propose(t.Context(), "gilfoyle", "", note)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, eventNames(t, store))
}

func TestPropose_StopsAtThePerPersonaCapAndTheTotalCap(t *testing.T) {
	svc, _, _ := rig(t)
	note, err := domain.ParseNote("Reviews", "x")
	require.NoError(t, err)
	for range domain.MaxPendingProposalsPerPersona {
		_, err := svc.Propose(t.Context(), "gilfoyle", "", note)
		require.NoError(t, err)
	}

	_, err = svc.Propose(t.Context(), "gilfoyle", "", note)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Carry on without a new note")

	for p := 0; domain.MaxPendingProposals-domain.MaxPendingProposalsPerPersona > p*domain.MaxPendingProposalsPerPersona; p++ {
		persona := domain.PersonaID(fmt.Sprintf("persona-%d", p))
		for range domain.MaxPendingProposalsPerPersona {
			_, err := svc.Propose(t.Context(), persona, "", note)
			require.NoError(t, err)
		}
	}
	_, err = svc.Propose(t.Context(), "dinesh", "", note)
	require.ErrorIs(t, err, domain.ErrConflict, "the total cap holds for a persona with none waiting")
}

func TestAcceptProposal_WritesTheNoteOnceAsTheProposalsAuthorAndMarksItAccepted(t *testing.T) {
	svc, v, store := rig(t)
	id := propose(t, svc, "gilfoyle", "Reviews")

	view, err := svc.AcceptProposal(t.Context(), id)

	require.NoError(t, err)
	require.Equal(t, "accepted", view.State)
	require.NotEmpty(t, view.Record)
	require.False(t, view.Replayed)
	require.Equal(t, 1, v.count())
	require.Equal(t, domain.PersonaID("gilfoyle"), v.written[0].persona)
	require.Equal(t, domain.RunID("run-1"), v.written[0].run)
	require.Equal(t, day, v.written[0].at, "the note keeps the time the persona wrote it")
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, eventNames(t, store))
}

func TestAcceptProposal_ADoubleClickOrARetryWritesOneRecordAndOneEvent(t *testing.T) {
	svc, v, store := rig(t)
	id := propose(t, svc, "gilfoyle", "Reviews")

	first, err := svc.AcceptProposal(t.Context(), id)
	require.NoError(t, err)
	again, err := svc.AcceptProposal(t.Context(), id)

	require.NoError(t, err)
	require.True(t, again.Replayed)
	require.Equal(t, first.Record, again.Record)
	require.Equal(t, 1, v.count())
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, eventNames(t, store))
}

func TestAcceptProposal_ManyAcceptsAtOnceLeaveOneRecord(t *testing.T) {
	svc, v, store := rig(t)
	id := propose(t, svc, "gilfoyle", "Reviews")
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			_, err := svc.AcceptProposal(t.Context(), id)
			require.NoError(t, err)
		})
	}
	wg.Wait()

	require.Equal(t, 1, v.count())
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, eventNames(t, store))
}

func TestAcceptProposal_ACrashBetweenTheWriteAndTheDecisionDoesNotWriteASecondRecord(t *testing.T) {
	svc, v, _ := rig(t)
	id := propose(t, svc, "gilfoyle", "Reviews")
	note, err := domain.ParseNote("Reviews", "Ask for a failing test first.")
	require.NoError(t, err)
	_, err = v.SaveAccepted(t.Context(), "gilfoyle", "run-1", note, day)
	require.NoError(t, err)

	view, err := svc.AcceptProposal(t.Context(), id)

	require.NoError(t, err)
	require.Equal(t, 1, v.count(), "the record the first try wrote is found and reused")
	require.Equal(t, string(v.written[0].id), view.Record)
}

func TestAcceptProposal_AFailedWriteLeavesTheProposalPendingForARetry(t *testing.T) {
	svc, v, store := rig(t)
	id := propose(t, svc, "gilfoyle", "Reviews")
	v.failing = errors.New("the vault is blocked")

	_, err := svc.AcceptProposal(t.Context(), id)
	require.ErrorContains(t, err, "the vault is blocked")
	listing, err := svc.ListProposals(t.Context())
	require.NoError(t, err)
	require.Equal(t, "pending", listing.Views[0].State)
	v.failing = nil
	_, err = svc.AcceptProposal(t.Context(), id)

	require.NoError(t, err)
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, eventNames(t, store))
}

func TestRejectProposal_WritesNothingToTheVaultAndKeepsTheReason(t *testing.T) {
	svc, v, store := rig(t)
	id := propose(t, svc, "gilfoyle", "Reviews")

	view, err := svc.RejectProposal(t.Context(), id, " Too vague. ")

	require.NoError(t, err)
	require.Equal(t, "rejected", view.State)
	require.Equal(t, "Too vague.", view.Reason)
	require.Zero(t, v.count())
	require.Equal(t, []string{"memory.proposed", "memory.rejected"}, eventNames(t, store))
}

func TestDecisions_AnAcceptedNoteCannotBeRejectedAndARejectedNoteCannotBeAccepted(t *testing.T) {
	svc, v, store := rig(t)
	accepted := propose(t, svc, "gilfoyle", "Reviews")
	rejected := propose(t, svc, "gilfoyle", "Other")
	_, err := svc.AcceptProposal(t.Context(), accepted)
	require.NoError(t, err)
	_, err = svc.RejectProposal(t.Context(), rejected, "")
	require.NoError(t, err)

	_, rejectErr := svc.RejectProposal(t.Context(), accepted, "")
	_, acceptErr := svc.AcceptProposal(t.Context(), rejected)

	require.ErrorIs(t, rejectErr, domain.ErrConflict)
	require.ErrorIs(t, acceptErr, domain.ErrConflict)
	require.Equal(t, 1, v.count(), "the refused accept wrote nothing")
	require.Len(t, eventNames(t, store), 4)
}

func TestDecisions_AcceptAndRejectRacingLeaveExactlyOneOutcome(t *testing.T) {
	for range 20 {
		svc, v, store := rig(t)
		id := propose(t, svc, "gilfoyle", "Reviews")
		var wg sync.WaitGroup
		var acceptErr, rejectErr error
		wg.Go(func() { _, acceptErr = svc.AcceptProposal(t.Context(), id) })
		wg.Go(func() { _, rejectErr = svc.RejectProposal(t.Context(), id, "") })
		wg.Wait()

		require.True(t, (acceptErr == nil) != (rejectErr == nil), "one wins and the other is refused: %v / %v", acceptErr, rejectErr)
		names := eventNames(t, store)
		require.Len(t, names, 2)
		if acceptErr == nil {
			require.Equal(t, 1, v.count())
			require.Equal(t, "memory.accepted", names[1])
		} else {
			require.Zero(t, v.count())
			require.Equal(t, "memory.rejected", names[1])
		}
	}
}

type gatedVault struct {
	*vault
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (g *gatedVault) SaveAccepted(ctx context.Context, persona domain.PersonaID, run domain.RunID, note domain.Note, at time.Time) (domain.RecordID, error) {
	g.once.Do(func() { close(g.entered) })
	<-g.release
	return g.vault.SaveAccepted(ctx, persona, run, note, at)
}

func TestDecisions_ARejectWaitsForAnAcceptThatIsAlreadyWritingAndThenIsRefused(t *testing.T) {
	store := memorydriver.NewStore()
	gated := &gatedVault{vault: &vault{}, entered: make(chan struct{}), release: make(chan struct{})}
	svc := proposals.New(store, gated, &environment{})
	id := propose(t, svc, "gilfoyle", "Reviews")
	var acceptErr, rejectErr error
	var wg sync.WaitGroup
	wg.Go(func() { _, acceptErr = svc.AcceptProposal(t.Context(), id) })
	<-gated.entered
	rejected := make(chan struct{})
	wg.Go(func() {
		_, rejectErr = svc.RejectProposal(t.Context(), id, "")
		close(rejected)
	})

	select {
	case <-rejected:
		require.FailNow(t, "the reject finished while the accept was still writing the note")
	case <-time.After(100 * time.Millisecond):
	}
	close(gated.release)
	wg.Wait()

	require.NoError(t, acceptErr)
	require.ErrorIs(t, rejectErr, domain.ErrConflict, "the first outcome won")
	require.Equal(t, 1, gated.count())
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, eventNames(t, store))
}

func TestDecisions_AnUnknownOrMalformedIdIsRefused(t *testing.T) {
	svc, _, _ := rig(t)

	_, notFound := svc.AcceptProposal(t.Context(), "00000000-0000-4000-8000-000000000042")
	_, badID := svc.RejectProposal(t.Context(), "nope", "")
	_, longReason := svc.RejectProposal(t.Context(), propose(t, svc, "gilfoyle", "Reviews"), string(make([]byte, 400)))

	require.ErrorIs(t, notFound, domain.ErrNotFound)
	require.ErrorIs(t, badID, domain.ErrInvalid)
	require.ErrorIs(t, longReason, domain.ErrInvalid)
}

func TestListProposals_ShowsPendingOnesAndTheLastDecidedOnes(t *testing.T) {
	svc, _, _ := rig(t)
	for i := range proposals.DecidedShown + 3 {
		id := propose(t, svc, "gilfoyle", fmt.Sprintf("Note %d", i))
		_, err := svc.RejectProposal(t.Context(), id, "")
		require.NoError(t, err)
	}
	propose(t, svc, "dinesh", "Waiting")

	listing, err := svc.ListProposals(t.Context())

	require.NoError(t, err)
	require.Len(t, listing.Views, proposals.DecidedShown+1)
	require.Equal(t, "Waiting", listing.Views[0].Title, "pending ones come first")
}

type interruptedRepo struct {
	proposals.Repository
	failOnce bool
}

func (r *interruptedRepo) UpdateProposal(ctx context.Context, id domain.ProposalID, change func(domain.NoteProposal) (domain.NoteProposal, []domain.Event, error)) (domain.NoteProposal, error) {
	if err := ctx.Err(); err != nil {
		return domain.NoteProposal{}, err
	}
	if r.failOnce {
		r.failOnce = false
		return domain.NoteProposal{}, errors.New("the engine stopped before the decision was recorded")
	}
	return r.Repository.UpdateProposal(ctx, id, change)
}

func TestDecisions_ARejectAfterAnInterruptedAcceptIsRefusedAndTheAcceptThenFinishesWithTheSameRecord(t *testing.T) {
	store := memorydriver.NewStore()
	v := &vault{}
	repo := &interruptedRepo{Repository: store, failOnce: true}
	svc := proposals.New(repo, v, &environment{})
	id := propose(t, svc, "gilfoyle", "Reviews")
	_, err := svc.AcceptProposal(t.Context(), id)
	require.ErrorContains(t, err, "the engine stopped")
	require.Equal(t, 1, v.count(), "the note is already in the vault")

	_, rejectErr := svc.RejectProposal(t.Context(), id, "No.")
	finished, acceptErr := svc.AcceptProposal(t.Context(), id)

	var refused *proposals.RefusedError
	require.ErrorAs(t, rejectErr, &refused)
	require.ErrorIs(t, rejectErr, domain.ErrConflict)
	require.Contains(t, refused.Reason, "already written to the vault")
	require.Contains(t, refused.Reason, "Accept it to finish")
	require.NoError(t, acceptErr)
	require.Equal(t, "accepted", finished.State)
	require.Equal(t, string(v.written[0].id), finished.Record)
	require.Equal(t, 1, v.count(), "the retry reused the record")
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, eventNames(t, store))
}

func TestAcceptProposal_ACanceledRequestCannotInterruptBetweenTheWriteAndTheEvent(t *testing.T) {
	store := memorydriver.NewStore()
	v := &vault{}
	svc := proposals.New(&interruptedRepo{Repository: store}, v, &environment{})
	id := propose(t, svc, "gilfoyle", "Reviews")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	view, err := svc.AcceptProposal(ctx, id)

	require.NoError(t, err)
	require.Equal(t, "accepted", view.State)
	require.Equal(t, 1, v.count())
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, eventNames(t, store))
}

func TestRejectProposal_OfADecidedNoteReadsAsAPlainRefusalNotAGenericOne(t *testing.T) {
	svc, _, _ := rig(t)
	id := propose(t, svc, "gilfoyle", "Reviews")
	_, err := svc.AcceptProposal(t.Context(), id)
	require.NoError(t, err)

	_, rejectErr := svc.RejectProposal(t.Context(), id, "")

	var refused *proposals.RefusedError
	require.ErrorAs(t, rejectErr, &refused)
	require.Contains(t, refused.Reason, "accepted")
}
