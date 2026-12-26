package contract

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
)

func shareIDOf(n int) domain.ShareID {
	return domain.ShareID(fmt.Sprintf("00000000-0000-4000-9000-%012d", n))
}

var sharePNG = append([]byte("\x89PNG\r\n\x1a\n"), 1, 2, 3)

func contentOf(data []byte) domain.ShareContent {
	content, _ := domain.ReadShareContent(bytes.NewReader(data))
	return content
}

func shareOf(t *testing.T, n int, persona domain.PersonaID, task domain.TaskID) (domain.Share, []domain.Event) {
	t.Helper()
	in := domain.ShareInput{Title: "Result", Note: "Look at <this>.", Files: []domain.ShareFileInput{{Name: "shot.png", Content: contentOf(sharePNG)}, {Name: "t.csv", Content: contentOf([]byte("a,b\n"))}},
		Pairs: []domain.SharePairInput{{Label: "Settings, dark", Before: domain.ShareFileInput{Name: "before.png", Content: contentOf(sharePNG)}, After: domain.ShareFileInput{Name: "after.png", Content: contentOf(sharePNG)}}}}
	s, events, err := domain.AddShare(shareIDOf(n), domain.ShareOrigin{Persona: persona, Run: "run-1", Task: task}, in, at.Add(time.Duration(n)*time.Minute))
	require.NoError(t, err)
	return s, events
}

func Shares(t *testing.T, newStore StoreFactory) {
	t.Helper()
	t.Run("an added share comes back as it was written, with its event", func(t *testing.T) { shareRoundTrip(t, newStore) })
	t.Run("the same share twice is refused and records nothing", func(t *testing.T) { shareTwice(t, newStore) })
	t.Run("a removal is kept with its event and is idempotent", func(t *testing.T) { shareRemoval(t, newStore) })
	t.Run("the listing is newest first, narrowed by persona and task, without removed shares, with the sequence of each added event", func(t *testing.T) { shareListing(t, newStore) })
	t.Run("an unknown share is not found", func(t *testing.T) { shareUnknown(t, newStore) })
}

func shareRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	share, events := shareOf(t, 1, "dinesh", "task-1")

	require.NoError(t, s.AddShare(t.Context(), share, events...))

	got, err := s.GetShare(t.Context(), share.ID())
	require.NoError(t, err)
	require.Equal(t, share, got)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, events[0], entries[0].Event)
}

func shareTwice(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	share, events := shareOf(t, 1, "dinesh", "")
	require.NoError(t, s.AddShare(t.Context(), share, events...))

	err := s.AddShare(t.Context(), share, events...)

	require.ErrorIs(t, err, domain.ErrConflict)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func shareRemoval(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	share, events := shareOf(t, 1, "dinesh", "")
	require.NoError(t, s.AddShare(t.Context(), share, events...))
	remove := func(cur domain.Share) (domain.Share, []domain.Event, error) {
		next, produced := cur.Remove(at.Add(time.Hour))
		return next, produced, nil
	}

	removed, err := s.UpdateShare(t.Context(), share.ID(), remove)
	require.NoError(t, err)
	again, err := s.UpdateShare(t.Context(), share.ID(), remove)
	require.NoError(t, err)

	require.True(t, removed.Removed())
	require.Equal(t, removed, again)
	got, err := s.GetShare(t.Context(), share.ID())
	require.NoError(t, err)
	require.Equal(t, removed, got)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Equal(t, domain.ShareRemoved{ShareID: share.ID(), At: at.Add(time.Hour)}, entries[1].Event)
}

func shareListing(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	for n, who := range []struct {
		persona domain.PersonaID
		task    domain.TaskID
	}{{"dinesh", "task-1"}, {"erlich", ""}, {"dinesh", "task-2"}, {"dinesh", "task-1"}} {
		share, events := shareOf(t, n+1, who.persona, who.task)
		require.NoError(t, s.AddShare(t.Context(), share, events...))
	}
	_, err := s.UpdateShare(t.Context(), shareIDOf(4), func(cur domain.Share) (domain.Share, []domain.Event, error) {
		next, produced := cur.Remove(at.Add(time.Hour))
		return next, produced, nil
	})
	require.NoError(t, err)
	entries, err := s.After(t.Context(), 0, 20)
	require.NoError(t, err)
	opened := map[domain.ShareID]uint64{}
	for _, e := range entries {
		if added, ok := e.Event.(domain.ShareAdded); ok {
			opened[added.ShareID] = e.Seq
		}
	}
	ids := func(l shares.Listing) []domain.ShareID {
		var out []domain.ShareID
		for _, item := range l.Shares {
			require.Equal(t, opened[item.Share.ID()], item.Seq)
			out = append(out, item.Share.ID())
		}
		return out
	}

	all, err := s.Shares(t.Context(), shares.Filter{})
	require.NoError(t, err)
	byPersona, err := s.Shares(t.Context(), shares.Filter{Persona: "dinesh"})
	require.NoError(t, err)
	byTask, err := s.Shares(t.Context(), shares.Filter{Task: "task-1"})
	require.NoError(t, err)

	require.Equal(t, []domain.ShareID{shareIDOf(3), shareIDOf(2), shareIDOf(1)}, ids(all))
	require.Equal(t, []domain.ShareID{shareIDOf(3), shareIDOf(1)}, ids(byPersona))
	require.Equal(t, []domain.ShareID{shareIDOf(1)}, ids(byTask))
	require.Equal(t, entries[len(entries)-1].Seq, all.AsOf)
}

func shareUnknown(t *testing.T, newStore StoreFactory) {
	s := newStore(t)

	_, err := s.GetShare(t.Context(), shareIDOf(9))
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = s.UpdateShare(t.Context(), shareIDOf(9), func(cur domain.Share) (domain.Share, []domain.Event, error) { return cur, nil, nil })
	require.ErrorIs(t, err, domain.ErrNotFound)
}
