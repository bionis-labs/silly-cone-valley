package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestOwner_StartsWithNoLookAndAChangeLookWritesOneEventOnlyWhenTheLookChanges(t *testing.T) {
	at := time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)
	look := mustLook(t, fullLook())
	plain := domain.Owner{}
	require.True(t, plain.Look().IsZero())

	dressed, events := plain.ChangeLook(look, at)
	require.True(t, dressed.Look().Equal(look))
	require.Equal(t, []domain.Event{domain.OwnerLookSet{Look: look, At: at}}, events)

	again, none := dressed.ChangeLook(mustLook(t, fullLook()), at)
	require.True(t, again.Look().Equal(look))
	require.Empty(t, none, "the same look again records nothing")

	cleared, events := dressed.ChangeLook(domain.Look{}, at)
	require.True(t, cleared.Look().IsZero())
	require.Equal(t, []domain.Event{domain.OwnerLookSet{At: at}}, events)
	require.Equal(t, "owner.look_set", events[0].EventName())
}

func TestRestoreOwner_KeepsTheStoredLook(t *testing.T) {
	look := mustLook(t, plainLook())
	require.True(t, domain.RestoreOwner(look).Look().Equal(look))
	require.True(t, domain.RestoreOwner(domain.Look{}).Look().IsZero())
}
