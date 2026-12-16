package boardfile

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
)

type everyone struct{}

func (everyone) Known(context.Context, domain.PersonaID) (bool, error) { return true, nil }

func TestServiceOnTheFile_ConcurrentGamesAreEachCountedOnceAndSurviveARestart(t *testing.T) {
	r := newRig(t)
	service := alwaysblue.New(r.store, everyone{}, func() time.Time { return testDay })
	const distinct, copies = 40, 2
	var wg sync.WaitGroup
	for i := range distinct {
		for range copies {
			wg.Go(func() {
				_, err := service.Record(context.Background(), alwaysblue.GameInput{
					ID: fmt.Sprintf("game-%d", i), Players: []string{"dinesh", "gilfoyle"},
					Catches: []domain.CatchInput{{Persona: "dinesh", Colour: "blue"}, {Persona: "gilfoyle", Colour: "yellow"}},
				})
				assert.NoError(t, err)
			})
		}
	}
	wg.Wait()

	restarted := alwaysblue.New(New(r.path, func() time.Time { return testDay }, r.store.log), everyone{}, func() time.Time { return testDay })
	board, err := restarted.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, distinct, board.Games())
	require.Equal(t, distinct, board.Blue())
	require.Equal(t, distinct, board.Yellow())
	require.Equal(t, []string{"always-blue.json"}, r.names(t))

	reset, err := restarted.Reset(t.Context())
	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), reset)
	onDisk, err := r.store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), onDisk)
}

func TestServiceOnTheFile_EveryBoardItWritesReadsBackAcrossEvictionsAndTheIdWindow(t *testing.T) {
	r := newRig(t)
	clock := testDay
	now := func() time.Time { return clock }
	service := alwaysblue.New(r.store, everyone{}, now)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 1500 {
		clock = clock.Add(time.Duration(rng.IntN(5000)) * time.Millisecond)
		count := 2 + rng.IntN(3)
		taken := map[string]bool{}
		var players []string
		for len(players) < count {
			if name := fmt.Sprintf("p%d", rng.IntN(120)); !taken[name] {
				taken[name] = true
				players = append(players, name)
			}
		}
		length := 1 + rng.IntN(domain.MaxGameCatches)
		catches := make([]domain.CatchInput, 0, length)
		for k := range length {
			colour := "blue"
			if k == length-1 && rng.IntN(2) == 0 {
				colour = "yellow"
			}
			catches = append(catches, domain.CatchInput{Persona: players[rng.IntN(count)], Colour: colour})
		}
		_, err := service.Record(t.Context(), alwaysblue.GameInput{ID: fmt.Sprintf("g%d", rng.IntN(400)), Players: players, Catches: catches})
		require.NoError(t, err, i)
		if i%97 == 0 {
			fresh := New(r.path, now, slog.New(slog.DiscardHandler))
			onDisk, err := fresh.Load(t.Context())
			require.NoError(t, err)
			inMemory, err := service.Snapshot(t.Context())
			require.NoError(t, err)
			require.Equal(t, inMemory, onDisk, i)
		}
	}
	require.Equal(t, []string{"always-blue.json"}, r.names(t))
	require.Empty(t, r.log.String(), "a file the engine wrote is never one it moves aside")
}
