package idempotency_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
)

var (
	cancelDigest = domain.DigestOf([]byte("task.cancel"))
	shipDigest   = domain.DigestOf([]byte("goal.ship"))
)

type fakeLedger struct {
	mu      sync.Mutex
	entries map[string]idempotency.Entry
}

func newFakeLedger() *fakeLedger { return &fakeLedger{entries: map[string]idempotency.Entry{}} }

func (l *fakeLedger) Lookup(_ context.Context, key string) (idempotency.Entry, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.entries[key]
	return v, ok, nil
}

func (l *fakeLedger) Record(_ context.Context, key string, digest domain.ArgsDigest, result []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries[key] = idempotency.Entry{Result: result, Digest: digest}
	return nil
}

func TestOnce_RunsTheActionOnceAndReplaysItsResult(t *testing.T) {
	guard := idempotency.New(newFakeLedger())
	runs := 0
	do := func(context.Context) ([]byte, error) {
		runs++
		return []byte("done"), nil
	}

	first, replayed, err := guard.Once(t.Context(), "k1", cancelDigest, do)
	require.NoError(t, err)
	require.False(t, replayed)
	require.Equal(t, "done", string(first))

	second, replayed, err := guard.Once(t.Context(), "k1", cancelDigest, do)
	require.NoError(t, err)
	require.True(t, replayed)
	require.Equal(t, "done", string(second))
	require.Equal(t, 1, runs)
}

func TestOnce_RunsOnceWhenTheSameKeyArrivesConcurrently(t *testing.T) {
	guard := idempotency.New(newFakeLedger())
	var mu sync.Mutex
	runs := 0
	do := func(context.Context) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		runs++
		return []byte("done"), nil
	}

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_, _, err := guard.Once(t.Context(), "same", cancelDigest, do)
			require.NoError(t, err)
		})
	}
	wg.Wait()

	require.Equal(t, 1, runs)
}

func TestOnce_DoesNotRecordAFailedAction(t *testing.T) {
	ledger := newFakeLedger()
	guard := idempotency.New(ledger)
	boom := errors.New("boom")

	_, _, err := guard.Once(t.Context(), "k1", cancelDigest, func(context.Context) ([]byte, error) { return nil, boom })
	require.ErrorIs(t, err, boom)

	_, found, _ := ledger.Lookup(t.Context(), "k1")
	require.False(t, found)
}

func TestOnce_RejectsMissingAndOversizedKeys(t *testing.T) {
	guard := idempotency.New(newFakeLedger())
	do := func(context.Context) ([]byte, error) { return nil, nil }

	for _, key := range []string{"", strings.Repeat("k", 129)} {
		_, _, err := guard.Once(t.Context(), key, cancelDigest, do)
		require.ErrorIs(t, err, domain.ErrInvalid)
	}
}

func TestOnce_AKeyUsedForAnotherRequestIsRefusedAndTheOtherActionNeverRuns(t *testing.T) {
	guard := idempotency.New(newFakeLedger())
	_, _, err := guard.Once(t.Context(), "k1", cancelDigest, func(context.Context) ([]byte, error) { return []byte("cancelled"), nil })
	require.NoError(t, err)
	shipped := false

	got, replayed, err := guard.Once(t.Context(), "k1", shipDigest, func(context.Context) ([]byte, error) {
		shipped = true
		return []byte("shipped"), nil
	})

	require.ErrorIs(t, err, idempotency.ErrKeyReused)
	require.Nil(t, got)
	require.False(t, replayed)
	require.False(t, shipped)
}

func TestRecorded_FindsTheResultOfAKeyThatRanAndNothingForOneThatDidNot(t *testing.T) {
	guard := idempotency.New(newFakeLedger())
	_, _, err := guard.Once(t.Context(), "ran", cancelDigest, func(context.Context) ([]byte, error) { return []byte("result"), nil })
	require.NoError(t, err)

	got, found, err := guard.Recorded(t.Context(), "ran", cancelDigest)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "result", string(got))
	_, found, err = guard.Recorded(t.Context(), "never", cancelDigest)
	require.NoError(t, err)
	require.False(t, found)
}

func TestRecorded_AKeyUsedForAnotherRequestIsRefused(t *testing.T) {
	guard := idempotency.New(newFakeLedger())
	_, _, err := guard.Once(t.Context(), "ran", cancelDigest, func(context.Context) ([]byte, error) { return []byte("result"), nil })
	require.NoError(t, err)

	got, found, err := guard.Recorded(t.Context(), "ran", shipDigest)

	require.ErrorIs(t, err, idempotency.ErrKeyReused)
	require.False(t, found)
	require.Nil(t, got)
}

func TestRecorded_RefusesAKeyOnceDoesNotAccept(t *testing.T) {
	guard := idempotency.New(newFakeLedger())

	for _, key := range []string{"", strings.Repeat("k", 129)} {
		_, _, err := guard.Recorded(t.Context(), key, cancelDigest)
		require.ErrorIs(t, err, domain.ErrInvalid)
	}
}
