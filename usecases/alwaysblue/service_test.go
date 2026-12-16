package alwaysblue_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
)

type memoryStore struct {
	mu      sync.Mutex
	board   domain.Board
	loads   int
	saves   int
	loadErr error
	saveErr error
}

func (m *memoryStore) Load(context.Context) (domain.Board, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loads++
	if m.loadErr != nil {
		return domain.Board{}, m.loadErr
	}
	return m.board, nil
}

func (m *memoryStore) Save(_ context.Context, board domain.Board) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saveErr != nil {
		return m.saveErr
	}
	m.saves++
	m.board = board
	return nil
}

type people []string

func (p people) Known(_ context.Context, id domain.PersonaID) (bool, error) {
	return slices.Contains(p, id.String()), nil
}

var day = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func newService(store *memoryStore) *alwaysblue.Service {
	return alwaysblue.New(store, people{"dinesh", "gilfoyle", "jared"}, func() time.Time { return day })
}

func oneGame(id string) alwaysblue.GameInput {
	return alwaysblue.GameInput{ID: id, Players: []string{"dinesh", "gilfoyle"}, Catches: []domain.CatchInput{
		{Persona: "dinesh", Colour: "blue"}, {Persona: "gilfoyle", Colour: "blue"}, {Persona: "dinesh", Colour: "yellow"},
	}}
}

func TestRecord_ScoresTheGameAndWritesTheBoardOnce(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := newService(store)

	recorded, err := service.Record(t.Context(), oneGame("g1"))

	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, 1, store.board.Games())
	require.Equal(t, 2, store.board.Blue())
	require.Equal(t, 1, store.saves)
	board, err := service.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, board, store.board)
}

func TestRecord_ASecondPostOfTheSameGameIsNotRecordedAndNotWritten(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := newService(store)
	first, err := service.Record(t.Context(), oneGame("g1"))
	require.NoError(t, err)
	require.True(t, first)

	again, err := service.Record(t.Context(), oneGame("g1"))

	require.NoError(t, err)
	require.False(t, again)
	require.Equal(t, 1, store.board.Games())
	require.Equal(t, 1, store.saves)
}

func TestRecord_RefusesAPersonaThatIsNotOnTheFloorWithAPlainSentence(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := newService(store)
	in := oneGame("g1")
	in.Players = []string{"dinesh", "nobody"}
	in.Catches[1].Persona = "dinesh"

	_, err := service.Record(t.Context(), in)

	validation, ok := errors.AsType[*domain.ValidationError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Equal(t, "players", validation.Field)
	require.Equal(t, "nobody is not on the floor", validation.Reason)
	require.Zero(t, store.saves)
}

func TestRecord_RefusesABrokenGameBeforeTouchingTheStore(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := newService(store)
	in := oneGame("g1")
	in.Catches[0].Colour = "yellow"

	_, err := service.Record(t.Context(), in)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Zero(t, store.loads)
	require.Zero(t, store.saves)
}

func TestRecord_AFailedWriteLeavesTheBoardAsItWasAndTheGameCanBePostedAgain(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard(), saveErr: errors.New("disk full")}
	service := newService(store)

	_, err := service.Record(t.Context(), oneGame("g1"))
	require.ErrorContains(t, err, "disk full")
	board, err := service.Snapshot(t.Context())
	require.NoError(t, err)
	require.Zero(t, board.Games())

	store.saveErr = nil
	recorded, err := service.Record(t.Context(), oneGame("g1"))
	require.NoError(t, err)
	require.True(t, recorded)
	board, err = service.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, board.Games())
}

func TestSnapshot_ReadsTheFileOnceAndAFailedReadIsTriedAgain(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard(), loadErr: errors.New("permission denied")}
	service := newService(store)

	_, err := service.Snapshot(t.Context())
	require.ErrorContains(t, err, "permission denied")

	store.loadErr = nil
	_, err = service.Snapshot(t.Context())
	require.NoError(t, err)
	_, err = service.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, 2, store.loads)
}

func TestSnapshot_StartsFromWhatTheFileHeld(t *testing.T) {
	firstStore := &memoryStore{board: domain.EmptyBoard()}
	_, err := newService(firstStore).Record(t.Context(), oneGame("g1"))
	require.NoError(t, err)

	second := newService(&memoryStore{board: firstStore.board})
	board, err := second.Snapshot(t.Context())

	require.NoError(t, err)
	require.Equal(t, 1, board.Games())
	again, err := second.Record(t.Context(), oneGame("g1"))
	require.NoError(t, err)
	require.False(t, again, "the ids in the file survive a restart")
}

func TestReset_EmptiesTheBoardAndForgetsTheGameIds(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := newService(store)
	_, err := service.Record(t.Context(), oneGame("g1"))
	require.NoError(t, err)

	board, err := service.Reset(t.Context())

	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), board)
	require.Equal(t, domain.EmptyBoard(), store.board)
	again, err := service.Record(t.Context(), oneGame("g1"))
	require.NoError(t, err)
	require.True(t, again)
}

func TestReset_AFailedWriteKeepsTheBoard(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := newService(store)
	_, err := service.Record(t.Context(), oneGame("g1"))
	require.NoError(t, err)
	store.saveErr = errors.New("read-only disk")

	_, err = service.Reset(t.Context())

	require.ErrorContains(t, err, "read-only disk")
	board, err := service.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, board.Games())
}

func TestRecord_ConcurrentGamesAreEachCountedExactlyOnce(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := newService(store)
	const distinct, copies = 60, 3
	var wg sync.WaitGroup
	var recorded sync.Map
	for i := range distinct {
		for range copies {
			wg.Go(func() {
				got, err := service.Record(context.Background(), oneGame(fmt.Sprintf("game-%d", i)))
				if err == nil && got {
					recorded.Store(i, true)
				}
			})
		}
	}
	wg.Wait()

	board, err := service.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, distinct, board.Games())
	require.Equal(t, distinct*2, board.Blue())
	require.Equal(t, distinct, board.Yellow())
	require.Equal(t, distinct, store.saves)
	count := 0
	recorded.Range(func(any, any) bool { count++; return true })
	require.Equal(t, distinct, count)
	require.Equal(t, domain.PersonaRecord{Best: 1, Games: distinct, Blue: distinct, Yellow: distinct}, board.Snapshot().Personas["dinesh"])
}

func TestRecord_AClockWithNoTimeIsRefusedAndNothingIsWritten(t *testing.T) {
	store := &memoryStore{board: domain.EmptyBoard()}
	service := alwaysblue.New(store, people{"dinesh", "gilfoyle"}, func() time.Time { return time.Time{} })

	recorded, err := service.Record(t.Context(), oneGame("g1"))

	require.ErrorIs(t, err, domain.ErrNoGameTime)
	require.False(t, recorded)
	require.Zero(t, store.saves)
}
