package contract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func SettingsChanges(t *testing.T, newStore StoreFactory) {
	t.Helper()
	set := domain.SettingsChanged{Key: domain.LiveMaxLive, To: "2", At: at}
	changed := domain.SettingsChanged{Key: domain.LiveModelFast, From: "haiku", To: "claude-haiku-4-5", At: at}
	reset := domain.SettingsChanged{Key: domain.LiveBreakers, From: "off", At: at}

	t.Run("a settings change comes back exactly as written, in order, in the one log", func(t *testing.T) {
		s := newStore(t)

		for _, change := range []domain.SettingsChanged{set, changed, reset} {
			require.NoError(t, s.AppendSettingsChanged(t.Context(), change))
		}

		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Equal(t, []feed.Entry{{Seq: 1, Event: set}, {Seq: 2, Event: changed}, {Seq: 3, Event: reset}}, entries)
	})

	t.Run("it joins the audit chain and a subscriber sees it live", func(t *testing.T) {
		s := newStore(t)
		ch, err := s.Subscribe(t.Context())
		require.NoError(t, err)

		require.NoError(t, s.AppendSettingsChanged(t.Context(), set))

		require.Equal(t, feed.Entry{Seq: 1, Event: set}, <-ch)
		report := scan(t, s)
		require.EqualValues(t, 1, report.Events)
		require.Nil(t, report.Break)
	})
}
