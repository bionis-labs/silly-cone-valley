package thread_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func goHome(t *testing.T, store *memory.Store, id domain.PersonaID) {
	t.Helper()
	_, err := store.UpdatePersona(t.Context(), id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		gone, events := p.GoHome(time.Now())
		return gone, events, nil
	})
	require.NoError(t, err)
}

func TestSend_ToAPersonaWhoWasSentHomeIsRefusedWithASentenceAndQueuesNothing(t *testing.T) {
	r := newRig(t)
	goHome(t, r.store, "dinesh")

	_, err := r.svc.Send(t.Context(), "dinesh", "are you there?")

	refused, ok := errors.AsType[*roster.RefusedError](err)
	require.True(t, ok)
	require.Equal(t, "Dinesh is not on the floor. Hire them back to talk to them.", refused.Reason)
	require.Empty(t, r.queued(t, "dinesh"))
	require.Empty(t, r.runs.startedTexts())
}

type dismissedOnTheSecondRead struct {
	*memory.Store
	reads atomic.Int32
}

func (d *dismissedOnTheSecondRead) Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error) {
	p, err := d.Store.Get(ctx, id)
	if id == "dinesh" && d.reads.Add(1) == 2 {
		gone, _ := p.GoHome(time.Now())
		return gone, err
	}
	return p, err
}

func TestSend_ARacingDismissalSeenUnderTheDeliveryLockIsRefusedAndNeverQueuedOnATombstone(t *testing.T) {
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	racing := &dismissedOnTheSecondRead{Store: store}
	runs := newFakeRuns()
	svc := thread.New(runs, racing, &env{})
	svc.Start()
	t.Cleanup(svc.Close)

	_, err := svc.Send(t.Context(), "dinesh", "hello")

	_, ok := errors.AsType[*roster.RefusedError](err)
	require.True(t, ok)
	stored, getErr := store.Get(t.Context(), "dinesh")
	require.NoError(t, getErr)
	require.Empty(t, stored.Queued())
}
