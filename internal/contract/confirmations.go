package contract

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func confirmationOf(t *testing.T, n int, key, goal string) (domain.Confirmation, []domain.Event) {
	t.Helper()
	payload := fmt.Sprintf(`{"goal_id":%q}`, goal)
	c, events, err := domain.RequestConfirmation(domain.ConfirmationID(fmt.Sprintf("00000000-0000-4000-8000-%012d", n)), domain.ConfirmationRequest{
		Key: key, Command: "goal.ship", Payload: payload, Digest: domain.DigestOf([]byte(payload)), Text: "Push it.\nline <U+202E>", Persona: "dinesh", Approval: "00000000-0000-4000-8000-0000000000a1",
	}, at)
	require.NoError(t, err)
	return c, events
}

func Confirmations(t *testing.T, newStore StoreFactory) {
	t.Helper()
	t.Run("a parked confirmation comes back as it was written, by id and by key, with its event", func(t *testing.T) { confirmationParks(t, newStore) })
	t.Run("the same key or the same open request under another key returns the first card and records no event", func(t *testing.T) { confirmationDedupes(t, newStore) })
	t.Run("a second key merged into an open card stays bound to it after the card is decided", func(t *testing.T) { confirmationKeyBound(t, newStore) })
	t.Run("a decided request does not hold a new one back", func(t *testing.T) { confirmationAfterDecision(t, newStore) })
	t.Run("an allowed request is live until it finishes, then it is settled, newest first", func(t *testing.T) { confirmationLiveAndSettled(t, newStore) })
	t.Run("two decides racing leave one decision and one event", func(t *testing.T) { confirmationRace(t, newStore) })
	t.Run("an unknown confirmation is not found", func(t *testing.T) { confirmationUnknown(t, newStore) })
}

func confirmationParks(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	c, events := confirmationOf(t, 1, "k1", "g1")

	held, err := s.ParkConfirmation(t.Context(), c, events...)

	require.NoError(t, err)
	require.Equal(t, c, held)
	got, err := s.GetConfirmation(t.Context(), c.ID)
	require.NoError(t, err)
	require.Equal(t, c, got)
	byKey, found, err := s.ConfirmationByKey(t.Context(), "k1")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, c, byKey)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, events, []domain.Event{entries[0].Event})
}

func confirmationDedupes(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, events := confirmationOf(t, 1, "k1", "g1")
	_, err := s.ParkConfirmation(t.Context(), first, events...)
	require.NoError(t, err)

	sameKey, events := confirmationOf(t, 2, "k1", "other")
	held, err := s.ParkConfirmation(t.Context(), sameKey, events...)
	require.NoError(t, err)
	require.Equal(t, first.ID, held.ID)
	sameRequest, events := confirmationOf(t, 3, "k2", "g1")
	held, err = s.ParkConfirmation(t.Context(), sameRequest, events...)
	require.NoError(t, err)
	require.Equal(t, first.ID, held.ID)

	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func confirmationKeyBound(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, events := confirmationOf(t, 1, "k1", "g1")
	_, err := s.ParkConfirmation(t.Context(), first, events...)
	require.NoError(t, err)
	merged, events := confirmationOf(t, 2, "k2", "g1")
	_, err = s.ParkConfirmation(t.Context(), merged, events...)
	require.NoError(t, err)

	byKey, found, err := s.ConfirmationByKey(t.Context(), "k2")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, first.ID, byKey.ID)
	require.Equal(t, "k1", byKey.Key, "the card keeps its own key")
	_, err = s.UpdateConfirmation(t.Context(), first.ID, func(c domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		return c.Decide(domain.ConfirmationAllow, at)
	})
	require.NoError(t, err)
	again, events := confirmationOf(t, 3, "k2", "g1")
	held, err := s.ParkConfirmation(t.Context(), again, events...)
	require.NoError(t, err)
	require.Equal(t, first.ID, held.ID, "the merged key still finds its card, not a new one")
	otherRequest, events := confirmationOf(t, 4, "k2", "g2")
	held, err = s.ParkConfirmation(t.Context(), otherRequest, events...)
	require.NoError(t, err)
	require.Equal(t, first.ID, held.ID, "a key bound to a card is that card's whatever is asked under it")
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func confirmationAfterDecision(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, events := confirmationOf(t, 1, "k1", "g1")
	_, err := s.ParkConfirmation(t.Context(), first, events...)
	require.NoError(t, err)
	_, err = s.UpdateConfirmation(t.Context(), first.ID, func(c domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		return c.Decide(domain.ConfirmationDeny, at)
	})
	require.NoError(t, err)

	again, events := confirmationOf(t, 2, "k2", "g1")
	held, err := s.ParkConfirmation(t.Context(), again, events...)

	require.NoError(t, err)
	require.Equal(t, again.ID, held.ID)
}

func confirmationLiveAndSettled(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	for n, key := range []string{"k1", "k2", "k3"} {
		c, events := confirmationOf(t, n+1, key, key)
		_, err := s.ParkConfirmation(t.Context(), c, events...)
		require.NoError(t, err)
	}
	allowed, err := s.UpdateConfirmation(t.Context(), domain.ConfirmationID("00000000-0000-4000-8000-000000000001"), func(c domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		return c.Decide(domain.ConfirmationAllow, at)
	})
	require.NoError(t, err)
	_, err = s.UpdateConfirmation(t.Context(), domain.ConfirmationID("00000000-0000-4000-8000-000000000002"), func(c domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		return c.Finish(domain.ConfirmationShut, "The card closed.", at)
	})
	require.NoError(t, err)

	snap, err := s.Confirmations(t.Context(), 10)
	require.NoError(t, err)
	require.Equal(t, []string{"k1", "k3"}, keysOf(snap.Live))
	require.Equal(t, []string{"k2"}, keysOf(snap.Settled))

	_, err = s.UpdateConfirmation(t.Context(), allowed.ID, func(c domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		return c.Finish(domain.ConfirmationOK, "", at)
	})
	require.NoError(t, err)
	snap, err = s.Confirmations(t.Context(), 1)
	require.NoError(t, err)
	require.Equal(t, []string{"k3"}, keysOf(snap.Live))
	require.Equal(t, []string{"k2"}, keysOf(snap.Settled), "only the newest settled one fits")
	got, err := s.GetConfirmation(t.Context(), allowed.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationOK, got.Outcome)
	require.Equal(t, at, got.FinishedAt)
}

func confirmationRace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	c, events := confirmationOf(t, 1, "k1", "g1")
	_, err := s.ParkConfirmation(t.Context(), c, events...)
	require.NoError(t, err)

	var wg sync.WaitGroup
	for _, d := range []domain.ConfirmationDecision{domain.ConfirmationAllow, domain.ConfirmationDeny, domain.ConfirmationAllow} {
		wg.Go(func() {
			_, _ = s.UpdateConfirmation(t.Context(), c.ID, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
				return current.Decide(d, at)
			})
		})
	}
	wg.Wait()

	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func confirmationUnknown(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	_, err := s.GetConfirmation(t.Context(), "00000000-0000-4000-8000-000000000009")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, found, err := s.ConfirmationByKey(t.Context(), "nobody")
	require.NoError(t, err)
	require.False(t, found)
}

func keysOf(cs []domain.Confirmation) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Key)
	}
	return out
}
