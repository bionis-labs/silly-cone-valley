package standup_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

type fakeState struct {
	mu       sync.Mutex
	windows  []standup.Window
	gathered standup.Gathered
	err      error
	block    chan struct{}
	entered  chan struct{}
	ctxErrs  []error
}

func (s *fakeState) Gather(ctx context.Context, w standup.Window) (standup.Gathered, error) {
	s.mu.Lock()
	s.windows = append(s.windows, w)
	s.mu.Unlock()
	if s.entered != nil {
		s.entered <- struct{}{}
	}
	if s.block != nil {
		select {
		case <-s.block:
		case <-ctx.Done():
			return standup.Gathered{}, ctx.Err()
		}
	}
	s.mu.Lock()
	s.ctxErrs = append(s.ctxErrs, ctx.Err())
	s.mu.Unlock()
	return s.gathered, s.err
}

type fakeRecords struct {
	mu        sync.Mutex
	standups  []records.Entry
	decisions []records.Entry
	indexing  bool
	writeErr  error
	view      records.View
	drafts    []records.Draft
	ctxErrs   []error
}

func (r *fakeRecords) List(_ context.Context, in records.ListInput) (records.Listing, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	listing := records.Listing{Indexing: r.indexing, Records: []records.Entry{}}
	switch in.Type {
	case "standup":
		listing.Records = append(listing.Records, r.standups...)
	case "decision":
		listing.Records = append(listing.Records, r.decisions...)
	}
	return listing, nil
}

func (r *fakeRecords) Write(ctx context.Context, in records.Draft) (records.View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.drafts = append(r.drafts, in)
	r.ctxErrs = append(r.ctxErrs, ctx.Err())
	if r.writeErr != nil {
		return records.View{}, r.writeErr
	}
	view := r.view
	if view.ID == "" {
		view.ID = domain.NewRecordID(domain.RecordStandup, domain.RecordAuthorEngine, in.At, "").String()
	}
	return view, nil
}

type clock struct{ now time.Time }

func (c clock) Now() time.Time { return c.now }

func (clock) After(time.Duration) <-chan time.Time { return nil }

func entry(id string, created time.Time) records.Entry {
	return records.Entry{ID: id, Type: id[:strings.Index(id, "/")], Title: "Title of " + id, Created: created, Readable: true}
}

func newService(t *testing.T, now time.Time) (*standup.Service, *fakeState, *fakeRecords) {
	t.Helper()
	state, store := &fakeState{}, &fakeRecords{}
	return standup.New(state, store, clock{now}), state, store
}

func TestWrite_TheFirstStandupLooksBackADayAndThePreviousOneStartsTheNextWindow(t *testing.T) {
	svc, state, store := newService(t, noon)

	_, err := svc.Write(t.Context())
	require.NoError(t, err)
	require.Equal(t, standup.Window{Since: noon.Add(-24 * time.Hour), Until: noon}, state.windows[0])
	require.Equal(t, noon.Add(-24*time.Hour), store.drafts[0].Since)
	require.NotContains(t, store.drafts[0].Body, "[[standups/")

	store.standups = []records.Entry{entry("standups/2026-11-26", yesterday), entry("standups/2026-11-25", yesterday.Add(-24*time.Hour))}
	_, err = svc.Write(t.Context())
	require.NoError(t, err)
	require.Equal(t, standup.Window{Since: yesterday, Until: noon}, state.windows[1])
	require.Equal(t, yesterday, store.drafts[1].Since)
	require.Contains(t, store.drafts[1].Body, "Previous: [[standups/2026-11-26]].")
}

func TestWrite_APreviousStandupThatCannotBeReadOrIsFromTheFutureDoesNotStartTheWindow(t *testing.T) {
	svc, state, store := newService(t, noon)
	broken := entry("standups/2026-11-26", yesterday)
	broken.Readable = false
	future := entry("standups/2026-11-28", noon.Add(24*time.Hour))
	store.standups = []records.Entry{future, broken}

	_, err := svc.Write(t.Context())

	require.NoError(t, err)
	require.Equal(t, noon.Add(-24*time.Hour), state.windows[0].Since)
	require.Contains(t, store.drafts[0].Body, "Previous: none.")
}

func TestWrite_OnlyTheDecisionsFromThePreviousStandupToNowAreLinked(t *testing.T) {
	svc, _, store := newService(t, noon)
	store.standups = []records.Entry{entry("standups/2026-11-26", yesterday)}
	store.decisions = []records.Entry{
		entry("decisions/2026-11-27-new", noon.Add(-time.Hour)),
		entry("decisions/2026-11-26-edge", yesterday),
		entry("decisions/2026-11-25-old", yesterday.Add(-time.Second)),
		entry("decisions/2026-11-27-future", noon.Add(time.Second)),
	}

	_, err := svc.Write(t.Context())

	require.NoError(t, err)
	body := store.drafts[0].Body
	require.Contains(t, body, "[[decisions/2026-11-27-new|")
	require.Contains(t, body, "[[decisions/2026-11-26-edge|", "the header holds whole seconds, so the previous standup's own second is listed again rather than lost")
	require.NotContains(t, body, "decisions/2026-11-25-old")
	require.NotContains(t, body, "decisions/2026-11-27-future")
}

func TestWrite_TheDraftIsAnEngineStandupDatedByTheClocksLocationAndStatesTheWindow(t *testing.T) {
	santiago := time.FixedZone("CLST", -3*3600)
	evening := time.Date(2026, 11, 26, 23, 30, 0, 0, santiago)
	svc, _, store := newService(t, evening)

	result, err := svc.Write(t.Context())

	require.NoError(t, err)
	draft := store.drafts[0]
	require.Equal(t, records.Draft{
		Type: "standup", Author: "engine", Title: "Standup 2026-11-26 23:30", Body: draft.Body, At: evening, Since: evening.Add(-24 * time.Hour),
	}, draft)
	require.Equal(t, evening.Location(), draft.At.Location())
	require.Equal(t, "standups/2026-11-26", result.RecordID)
}

func TestWrite_AVaultThatIsStillIndexingIsRefusedAsUnavailableAndNothingIsWritten(t *testing.T) {
	svc, state, store := newService(t, noon)
	store.indexing = true

	_, err := svc.Write(t.Context())

	require.ErrorIs(t, err, standup.ErrUnavailable)
	require.Equal(t, "The vault is still being read. Try again in a moment.", err.Error())
	require.Empty(t, store.drafts)
	require.Empty(t, state.windows)
}

func TestWrite_AFolderThatCannotHoldRecordsIsRefusedWithTheVaultsShortReason(t *testing.T) {
	svc, _, store := newService(t, noon)
	store.writeErr = &domain.ConflictError{Reason: "the folder standups is named Standups, so its records are not listed. Rename it to standups"}

	_, err := svc.Write(t.Context())

	require.ErrorIs(t, err, standup.ErrUnavailable)
	require.Equal(t, "The folder standups is named Standups, so its records are not listed. Rename it to standups.", err.Error())
}

func TestWrite_AFailureThatIsNotAConflictComesBackAsItIs(t *testing.T) {
	svc, _, store := newService(t, noon)
	store.writeErr = errors.New("disk full")

	_, err := svc.Write(t.Context())

	require.EqualError(t, err, "disk full")
	require.NotErrorIs(t, err, standup.ErrUnavailable)
}

func TestWrite_AFailingStateWritesNothing(t *testing.T) {
	svc, state, store := newService(t, noon)
	state.err = errors.New("the board could not be read")

	_, err := svc.Write(t.Context())

	require.EqualError(t, err, "the board could not be read")
	require.Empty(t, store.drafts)
}

func TestWrite_ARequestThatIsCancelledDoesNotCancelTheWriteItStarted(t *testing.T) {
	svc, state, store := newService(t, noon)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	result, err := svc.Write(ctx)

	require.NoError(t, err)
	require.Equal(t, "standups/2026-11-27", result.RecordID)
	require.Equal(t, []error{nil}, store.ctxErrs)
	require.Equal(t, []error{nil}, state.ctxErrs)
}

func TestWrite_AStateThatTakesLongerThanTheBudgetEndsAsUnavailableAndSaysSo(t *testing.T) {
	state, store := &fakeState{block: make(chan struct{})}, &fakeRecords{}
	svc := standup.New(state, store, clock{noon}).WithBudget(20 * time.Millisecond)

	_, err := svc.Write(t.Context())

	require.ErrorIs(t, err, standup.ErrUnavailable)
	require.Equal(t, "Writing the standup took too long. Check Records before you try again.", err.Error())
	require.Empty(t, store.drafts)
}

func TestWrite_ASecondWriteWhileOneIsRunningIsRefusedAtOnceAndOnlyOneStandupIsWritten(t *testing.T) {
	state, store := &fakeState{block: make(chan struct{}), entered: make(chan struct{}, 1)}, &fakeRecords{}
	svc := standup.New(state, store, clock{noon})
	first := make(chan error, 1)
	go func() {
		_, err := svc.Write(t.Context())
		first <- err
	}()
	<-state.entered
	second := make(chan error, 1)
	go func() {
		_, err := svc.Write(t.Context())
		second <- err
	}()

	select {
	case err := <-second:
		require.ErrorIs(t, err, standup.ErrUnavailable)
		require.Equal(t, "A standup is already being written. Try again in a moment.", err.Error())
	case <-time.After(2 * time.Second):
		t.Error("the second write waited instead of being refused")
	}
	close(state.block)

	require.NoError(t, <-first)
	require.Len(t, store.drafts, 1)
}

func TestWrite_AVaultWithNoNameLeftForTodaySaysSoInAShortSentence(t *testing.T) {
	svc, _, store := newService(t, noon)
	store.writeErr = fmt.Errorf("%w: 100 records already share the name standups/2026-11-27", records.ErrNamesTaken)

	_, err := svc.Write(t.Context())

	require.ErrorIs(t, err, standup.ErrUnavailable)
	require.Equal(t, "Too many standups were written today.", err.Error())
}

func TestWrite_AConflictThatCarriesNoReasonComesBackAsItIs(t *testing.T) {
	svc, _, store := newService(t, noon)
	store.writeErr = fmt.Errorf("%w: something else", domain.ErrConflict)

	_, err := svc.Write(t.Context())

	require.ErrorIs(t, err, domain.ErrConflict)
	require.NotErrorIs(t, err, standup.ErrUnavailable)
}

func TestClose_WaitsForTheWriteInFlightAndRefusesEveryWriteAfterIt(t *testing.T) {
	state, store := &fakeState{block: make(chan struct{}), entered: make(chan struct{}, 1)}, &fakeRecords{}
	svc := standup.New(state, store, clock{noon})
	written := make(chan error, 1)
	go func() {
		_, err := svc.Write(t.Context())
		written <- err
	}()
	<-state.entered
	closed := make(chan struct{})
	go func() {
		svc.Close()
		close(closed)
	}()

	select {
	case <-closed:
		t.Error("Close returned while a standup was still being written")
	case <-time.After(100 * time.Millisecond):
	}
	close(state.block)
	require.NoError(t, <-written)
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("Close never returned after the write ended")
	}
	_, err := svc.Write(t.Context())

	require.ErrorIs(t, err, standup.ErrUnavailable)
	require.Equal(t, "The engine is shutting down.", err.Error())
	require.Len(t, store.drafts, 1, "nothing is written after Close")
}

func TestWrite_AStandupThatIsSavedButNotCommittedSaysSoAndStillSucceeds(t *testing.T) {
	svc, _, store := newService(t, noon)
	store.view = records.View{ID: "standups/2026-11-27", Uncommitted: "git is busy", CommitErr: errors.New("index.lock")}

	result, err := svc.Write(t.Context())

	require.NoError(t, err)
	require.Equal(t, standup.Result{RecordID: "standups/2026-11-27", Uncommitted: "git is busy", CommitErr: store.view.CommitErr}, result)
}
