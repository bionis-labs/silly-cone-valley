package audit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
)

func receive[T any](t *testing.T, from <-chan T) T {
	t.Helper()
	select {
	case v := <-from:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

var start = time.Date(2026, 12, 2, 9, 30, 0, 0, time.FixedZone("CLST", -3*3600))

type fakeChain struct {
	scan    audit.Scan
	err     error
	entered chan struct{}
	release chan struct{}
	seenCtx context.Context
}

func (f *fakeChain) ScanChain(ctx context.Context) (audit.Scan, error) {
	f.seenCtx = ctx
	if f.entered != nil {
		f.entered <- struct{}{}
		select {
		case <-f.release:
		case <-ctx.Done():
			return audit.Scan{}, ctx.Err()
		case <-time.After(3 * time.Second):
			return audit.Scan{}, errors.New("released too late")
		}
	}
	return f.scan, f.err
}

func TestVerify_ReportsWhatTheChainScanFound(t *testing.T) {
	for name, c := range map[string]struct {
		scan audit.Scan
		want audit.Result
	}{
		"empty log":  {audit.Scan{}, audit.Result{OK: true}},
		"intact log": {audit.Scan{Events: 12408}, audit.Result{OK: true, Events: 12408}},
		"changed event": {
			audit.Scan{Events: 5200, Break: &audit.Break{Seq: 5201, Reason: audit.HashMismatch}},
			audit.Result{Events: 5200, FirstBadSeq: 5201, Reason: audit.HashMismatch},
		},
		"broken link": {
			audit.Scan{Events: 3, Break: &audit.Break{Seq: 4, Reason: audit.LinkBroken}},
			audit.Result{Events: 3, FirstBadSeq: 4, Reason: audit.LinkBroken},
		},
		"missing event": {
			audit.Scan{Events: 9, Break: &audit.Break{Seq: 11, Reason: audit.SequenceGap}},
			audit.Result{Events: 9, FirstBadSeq: 11, Reason: audit.SequenceGap},
		},
	} {
		t.Run(name, func(t *testing.T) {
			clock := fakeclock.New(start)
			svc := audit.New(&fakeChain{scan: c.scan}, clock)

			got, err := svc.Verify(t.Context())

			require.NoError(t, err)
			c.want.CheckedAt = start.UTC()
			require.Equal(t, c.want, got)
		})
	}
}

func TestVerify_ATimeInUTCStampsTheResult(t *testing.T) {
	svc := audit.New(&fakeChain{}, fakeclock.New(start))

	got, err := svc.Verify(t.Context())

	require.NoError(t, err)
	require.Equal(t, time.UTC, got.CheckedAt.Location())
}

func TestVerify_AStoreFailureIsUnreadableAndCarriesTheCause(t *testing.T) {
	cause := errors.New("disk I/O error")
	svc := audit.New(&fakeChain{err: cause}, fakeclock.New(start))

	got, err := svc.Verify(t.Context())

	require.ErrorIs(t, err, audit.ErrUnreadable)
	require.ErrorIs(t, err, cause)
	require.Equal(t, audit.Result{}, got)
}

func TestVerify_ASecondCallWhileOneRunsIsBusyAndTheFirstStillFinishes(t *testing.T) {
	chain := &fakeChain{scan: audit.Scan{Events: 7}, entered: make(chan struct{}, 4), release: make(chan struct{})}
	svc := audit.New(chain, fakeclock.New(start))
	first := make(chan audit.Result, 1)
	go func() {
		got, err := svc.Verify(t.Context())
		require.NoError(t, err)
		first <- got
	}()
	receive(t, chain.entered)

	_, err := svc.Verify(t.Context())

	require.ErrorIs(t, err, audit.ErrBusy)
	close(chain.release)
	require.Equal(t, uint64(7), receive(t, first).Events)
}

func TestVerify_ACheckThatEndedFreesTheNextOne(t *testing.T) {
	svc := audit.New(&fakeChain{err: errors.New("boom")}, fakeclock.New(start))
	_, err := svc.Verify(t.Context())
	require.ErrorIs(t, err, audit.ErrUnreadable)

	_, err = svc.Verify(t.Context())

	require.NotErrorIs(t, err, audit.ErrBusy)
}

func TestVerify_ACheckThatRunsPastItsLimitIsCancelledAndStopsWithItsOwnError(t *testing.T) {
	clock := fakeclock.New(start)
	chain := &fakeChain{entered: make(chan struct{}, 4), release: make(chan struct{})}
	svc := audit.New(chain, clock)
	done := make(chan error, 1)
	go func() {
		_, err := svc.Verify(t.Context())
		done <- err
	}()
	receive(t, chain.entered)

	clock.Advance(2 * time.Minute)
	err := receive(t, done)

	require.ErrorIs(t, err, audit.ErrTooSlow)
	require.NotErrorIs(t, err, audit.ErrUnreadable)
	require.Equal(t, 1, clock.Calls())
}

func TestVerify_TheCallersContextEndsTheScan(t *testing.T) {
	chain := &fakeChain{entered: make(chan struct{}, 4), release: make(chan struct{})}
	svc := audit.New(chain, fakeclock.New(start))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := svc.Verify(ctx)
		done <- err
	}()
	receive(t, chain.entered)

	cancel()

	require.ErrorIs(t, receive(t, done), audit.ErrUnreadable)
}
