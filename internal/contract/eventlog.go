package contract

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

const flood = 300

func EventLog(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"returns committed events in order with their sequence numbers":        eventsInOrder,
		"after skips what the caller already has and honours the limit":        afterAndLimit,
		"after the last sequence is empty":                                     afterTheEnd,
		"a subscriber sees only events committed after it subscribed":          liveOnly,
		"cancelling the context closes the subscription":                       cancelCloses,
		"a subscriber that never reads is dropped and never blocks the writer": slowSubscriber,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func eventsInOrder(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	seed := team(t, 1)
	create(t, s, seed[0])
	rename(t, s, seed[0], "Erl")
	name, _ := domain.ParseName("Erl")
	_, renamed := seed[0].Rename(name, at)
	updated := renamed[0]

	got, err := s.After(t.Context(), 0, 10)

	require.NoError(t, err)
	require.Equal(t, []feed.Entry{
		{Seq: 1, Event: seed[0].Created(at)},
		{Seq: 2, Event: updated},
	}, got)
}

func afterAndLimit(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	for _, p := range team(t, 5) {
		create(t, s, p)
	}

	got, err := s.After(t.Context(), 2, 2)

	require.NoError(t, err)
	require.Len(t, got, 2)
	require.EqualValues(t, 3, got[0].Seq)
	require.EqualValues(t, 4, got[1].Seq)
}

func afterTheEnd(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	create(t, s, team(t, 1)[0])

	got, err := s.After(t.Context(), 1, 10)

	require.NoError(t, err)
	require.Empty(t, got)
}

func liveOnly(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	seed := team(t, 2)
	create(t, s, seed[0])
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	live, err := s.Subscribe(ctx)
	require.NoError(t, err)

	create(t, s, seed[1])

	select {
	case e := <-live:
		require.EqualValues(t, 2, e.Seq)
		require.Equal(t, seed[1].Created(at), e.Event)
	case <-time.After(2 * time.Second):
		t.Fatal("no live entry arrived")
	}
}

func cancelCloses(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	ctx, cancel := context.WithCancel(t.Context())
	live, err := s.Subscribe(ctx)
	require.NoError(t, err)

	cancel()

	select {
	case _, ok := <-live:
		require.False(t, ok)
	case <-time.After(2 * time.Second):
		t.Fatal("subscription did not close")
	}
}

func slowSubscriber(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	seed := team(t, 1)[0]
	live, err := s.Subscribe(t.Context())
	require.NoError(t, err)
	create(t, s, seed)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range flood {
			rename(t, s, seed, "Erlich")
		}
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("writer blocked on a slow subscriber")
	}

	received := 0
	for range live {
		received++
	}
	require.Less(t, received, flood)
}
