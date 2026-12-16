package notifyprefs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/notifyprefs"
)

type memory struct {
	prefs domain.NotifyPrefs
	found bool
	err   error
	saves int
}

func (m *memory) Load(context.Context) (domain.NotifyPrefs, bool, error) {
	return m.prefs, m.found, m.err
}

func (m *memory) Save(_ context.Context, prefs domain.NotifyPrefs) error {
	if m.err != nil {
		return m.err
	}
	m.prefs, m.found = prefs, true
	m.saves++
	return nil
}

func TestService_UntilTheOwnerChoosesTheFallbackApplies(t *testing.T) {
	fallback, err := domain.NewNotifyPrefs(nil, "22:00-07:00")
	require.NoError(t, err)
	svc := notifyprefs.New(&memory{}, fallback)

	got, err := svc.Get(t.Context())

	require.NoError(t, err)
	require.Equal(t, fallback, got)
}

func TestService_AChoiceReplacesTheFallbackEvenWhenItTurnsQuietHoursOff(t *testing.T) {
	fallback, err := domain.NewNotifyPrefs(nil, "22:00-07:00")
	require.NoError(t, err)
	svc := notifyprefs.New(&memory{}, fallback)

	_, err = svc.Set(t.Context(), []string{"ship"}, "")
	require.NoError(t, err)

	got, err := svc.Get(t.Context())
	require.NoError(t, err)
	require.False(t, got.Wants(domain.NeedShip))
	require.False(t, got.Quiet().On())
}

func TestService_ARefusedChoiceIsNotSaved(t *testing.T) {
	store := &memory{}
	svc := notifyprefs.New(store, domain.NotifyPrefs{})

	_, err := svc.Set(t.Context(), []string{"sound"}, "")

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Zero(t, store.saves)
}

func TestService_AStoreThatFailsIsAnErrorNotADefault(t *testing.T) {
	boom := errors.New("disk")
	svc := notifyprefs.New(&memory{err: boom}, domain.NotifyPrefs{})

	_, getErr := svc.Get(t.Context())
	_, setErr := svc.Set(t.Context(), nil, "")

	require.ErrorIs(t, getErr, boom)
	require.ErrorIs(t, setErr, boom)
}
