package contract

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
)

type Tamper interface {
	ChangeEvent(t *testing.T, seq uint64)
	DeleteEvent(t *testing.T, seq uint64)
	BreakLink(t *testing.T, seq uint64)
}

type TamperedStoreFactory func(t *testing.T) (Store, Tamper)

const longLog = 2500

func Chain(t *testing.T, newStore TamperedStoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, TamperedStoreFactory){
		"an empty log is intact":                                                emptyChain,
		"an untouched log is intact and counts every event":                     intactChain,
		"a changed event is found at its own sequence":                          changedEvent,
		"a deleted event in the middle is a sequence gap at the event after it": deletedInTheMiddle,
		"a deleted first event is a sequence gap at the second":                 deletedFirst,
		"a broken link is found at its own sequence":                            brokenLink,
		"a deleted last event is not detected, which is the stated limit":       deletedTail,
		"a log that grew after a check is still intact":                         growsAfterACheck,
		"a long log is checked through to its last event":                       longChain,
		"a change after the first thousands of events is found":                 changedInALongLog,
		"a cancelled check is an error and never a verdict":                     cancelledCheck,
		"the first break wins when several events were touched":                 firstBreakWins,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func seeded(t *testing.T, newStore TamperedStoreFactory, n int) (Store, Tamper) {
	t.Helper()
	s, tamper := newStore(t)
	p := team(t, 1)[0]
	create(t, s, p)
	for range n - 1 {
		rename(t, s, p, "Erl")
	}
	return s, tamper
}

func scan(t *testing.T, s Store) audit.Scan {
	t.Helper()
	got, err := s.ScanChain(t.Context())
	require.NoError(t, err)
	return got
}

func requireBreak(t *testing.T, got audit.Scan, seq uint64, reason audit.Reason, checked uint64) {
	t.Helper()
	require.NotNil(t, got.Break)
	require.Equal(t, audit.Break{Seq: seq, Reason: reason}, *got.Break)
	require.Equal(t, checked, got.Events)
}

func emptyChain(t *testing.T, newStore TamperedStoreFactory) {
	s, _ := newStore(t)

	require.Equal(t, audit.Scan{}, scan(t, s))
}

func intactChain(t *testing.T, newStore TamperedStoreFactory) {
	s, _ := seeded(t, newStore, 5)

	require.Equal(t, audit.Scan{Events: 5}, scan(t, s))
}

func changedEvent(t *testing.T, newStore TamperedStoreFactory) {
	s, tamper := seeded(t, newStore, 5)

	tamper.ChangeEvent(t, 3)

	requireBreak(t, scan(t, s), 3, audit.HashMismatch, 2)
}

func deletedInTheMiddle(t *testing.T, newStore TamperedStoreFactory) {
	s, tamper := seeded(t, newStore, 5)

	tamper.DeleteEvent(t, 3)

	requireBreak(t, scan(t, s), 4, audit.SequenceGap, 2)
}

func deletedFirst(t *testing.T, newStore TamperedStoreFactory) {
	s, tamper := seeded(t, newStore, 3)

	tamper.DeleteEvent(t, 1)

	requireBreak(t, scan(t, s), 2, audit.SequenceGap, 0)
}

func brokenLink(t *testing.T, newStore TamperedStoreFactory) {
	s, tamper := seeded(t, newStore, 5)

	tamper.BreakLink(t, 4)

	requireBreak(t, scan(t, s), 4, audit.LinkBroken, 3)
}

func deletedTail(t *testing.T, newStore TamperedStoreFactory) {
	s, tamper := seeded(t, newStore, 5)

	tamper.DeleteEvent(t, 5)

	require.Equal(t, audit.Scan{Events: 4}, scan(t, s))
}

func growsAfterACheck(t *testing.T, newStore TamperedStoreFactory) {
	s, _ := seeded(t, newStore, 3)
	require.Equal(t, audit.Scan{Events: 3}, scan(t, s))

	create(t, s, team(t, 2)[1])

	require.Equal(t, audit.Scan{Events: 4}, scan(t, s))
}

func longLogOf(t *testing.T, newStore TamperedStoreFactory) (Store, Tamper) {
	t.Helper()
	s, tamper := newStore(t)
	p := team(t, 1)[0]
	events := make([]domain.Event, 0, longLog)
	events = append(events, p.Created(at))
	for range longLog - 1 {
		_, renamed := p.Rename(mustName(t, "Erl"), at)
		events = append(events, renamed...)
	}
	require.NoError(t, s.Save(t.Context(), p, events...))
	return s, tamper
}

func mustName(t *testing.T, raw string) domain.Name {
	t.Helper()
	name, err := domain.ParseName(raw)
	require.NoError(t, err)
	return name
}

func longChain(t *testing.T, newStore TamperedStoreFactory) {
	s, _ := longLogOf(t, newStore)

	require.Equal(t, audit.Scan{Events: longLog}, scan(t, s))
}

func changedInALongLog(t *testing.T, newStore TamperedStoreFactory) {
	s, tamper := longLogOf(t, newStore)

	tamper.ChangeEvent(t, 2300)

	requireBreak(t, scan(t, s), 2300, audit.HashMismatch, 2299)
}

func cancelledCheck(t *testing.T, newStore TamperedStoreFactory) {
	s, _ := seeded(t, newStore, 3)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.ScanChain(ctx)

	require.Error(t, err)
}

func firstBreakWins(t *testing.T, newStore TamperedStoreFactory) {
	s, tamper := seeded(t, newStore, 6)

	tamper.ChangeEvent(t, 5)
	tamper.BreakLink(t, 2)

	requireBreak(t, scan(t, s), 2, audit.LinkBroken, 1)
}
