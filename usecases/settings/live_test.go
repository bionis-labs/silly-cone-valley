package settings_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
)

type fileStore struct {
	saved   domain.LiveOverrides
	found   bool
	readErr error
	saveErr error
	saves   int
}

func (f *fileStore) Load(context.Context) (domain.LiveOverrides, bool, error) {
	return f.saved, f.found, f.readErr
}

func (f *fileStore) Save(_ context.Context, o domain.LiveOverrides) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved, f.found = o, true
	f.saves++
	return nil
}

func entryOf(t *testing.T, s *settings.Service, key string) settings.Entry {
	t.Helper()
	for _, e := range s.Entries() {
		if e.Key == key {
			return e
		}
	}
	t.Fatalf("no entry %s", key)
	return settings.Entry{}
}

func TestLive_TheFileWinsOverTheEnvironmentWhichWinsOverTheDefault(t *testing.T) {
	facts := defaults()
	facts.MaxLive = 4
	facts.Set = map[string]bool{"SCV_MAX_LIVE": true}
	store := &fileStore{}
	svc := settings.New(facts, store)

	require.Equal(t, 4, svc.Live().MaxLive)
	require.Equal(t, settings.FromEnvironment, entryOf(t, svc, "max_live").Source)
	require.Equal(t, settings.FromDefault, entryOf(t, svc, "breakers").Source)

	_, err := svc.Set(t.Context(), "max_live", new("0"))
	require.NoError(t, err)
	require.Zero(t, svc.Live().MaxLive, "0 in the file is no limit, over the environment's 4")
	require.Equal(t, settings.Entry{Group: "Runs", Key: "max_live", Label: "Live runs at once", Value: "no limit", Variable: "SCV_MAX_LIVE", Source: settings.FromSettings, Editable: true, Input: "0"}, entryOf(t, svc, "max_live"))

	_, err = svc.Set(t.Context(), "max_live", nil)
	require.NoError(t, err)
	require.Equal(t, 4, svc.Live().MaxLive, "a reset goes back to the environment")
	require.Equal(t, settings.FromEnvironment, entryOf(t, svc, "max_live").Source)
	require.Equal(t, 2, store.saves)
}

func TestLive_TheModelsAndTheBreakersChangeAtOnceAndEveryListenerHearsIt(t *testing.T) {
	svc := settings.New(defaults(), &fileStore{})
	var heard []domain.LiveKey
	svc.OnChange(func(key domain.LiveKey) { heard = append(heard, key) })

	_, err := svc.Set(t.Context(), "model_fast", new("claude-haiku-4-5"))
	require.NoError(t, err)
	_, err = svc.Set(t.Context(), "breakers", new("off"))
	require.NoError(t, err)

	live := svc.Live()
	require.Equal(t, domain.ModelSetting{Model: "claude-haiku-4-5", Explicit: true}, live.Models.Fast)
	require.Equal(t, "opus", live.Models.Deep.Model)
	require.Equal(t, "sonnet", live.Models.Builder.Model, "the role models are not live settings")
	require.True(t, live.NoBreakers)
	require.Equal(t, []domain.LiveKey{domain.LiveModelFast, domain.LiveBreakers}, heard, "each listener hears which setting changed")
	require.False(t, entryOf(t, svc, "model_host").Editable)
	require.True(t, entryOf(t, svc, "model_deep").Editable)
	require.Equal(t, "off", entryOf(t, svc, "breakers").Value)
}

func TestLive_ARefusedOrUnsavedChangeLeavesEverythingAsItWas(t *testing.T) {
	store := &fileStore{}
	svc := settings.New(defaults(), store)
	heard := 0
	svc.OnChange(func(domain.LiveKey) { heard++ })

	_, err := svc.Set(t.Context(), "standup_at", new("07:00"))
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = svc.Set(t.Context(), "model_deep", new("--dangerously-skip-permissions"))
	require.ErrorIs(t, err, domain.ErrInvalid)
	store.saveErr = errors.New("disk full")
	_, err = svc.Set(t.Context(), "max_live", new("2"))
	require.Error(t, err)

	require.Zero(t, svc.Live().MaxLive)
	require.Equal(t, "opus", svc.Live().Models.Deep.Model)
	require.Zero(t, heard)
	require.Zero(t, store.saves)

	_, err = settings.New(defaults(), nil).Set(t.Context(), "max_live", new("2"))
	require.ErrorIs(t, err, settings.ErrNoStore)
}

func TestLoad_ReadsTheFileOnceAndAFailedReadKeepsTheEnvironment(t *testing.T) {
	saved, err := domain.NewLiveOverrides(map[string]string{"max_live": "5"})
	require.NoError(t, err)
	svc := settings.New(defaults(), &fileStore{saved: saved, found: true})
	require.NoError(t, svc.Load(t.Context()))
	require.Equal(t, 5, svc.Live().MaxLive)

	broken := settings.New(defaults(), &fileStore{readErr: errors.New("permission denied")})
	require.Error(t, broken.Load(t.Context()))
	require.Zero(t, broken.Live().MaxLive)
}

type changeLog struct {
	changes []domain.SettingsChanged
	err     error
}

func (l *changeLog) AppendSettingsChanged(_ context.Context, change domain.SettingsChanged) error {
	if l.err != nil {
		return l.err
	}
	l.changes = append(l.changes, change)
	return nil
}

func TestSet_EachChangeLeavesOneEventAfterTheFileIsWrittenAndTheSameValueAgainLeavesNone(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	store, log := &fileStore{}, &changeLog{}
	svc := settings.New(defaults(), store).WithLog(log, func() time.Time { return at })

	_, err := svc.Set(t.Context(), "breakers", new("off"))
	require.NoError(t, err)
	_, err = svc.Set(t.Context(), "breakers", new("off"))
	require.NoError(t, err)
	_, err = svc.Set(t.Context(), "breakers", nil)
	require.NoError(t, err)
	_, err = svc.Set(t.Context(), "breakers", nil)
	require.NoError(t, err)

	require.Equal(t, []domain.SettingsChanged{{Key: domain.LiveBreakers, To: "off", At: at}, {Key: domain.LiveBreakers, From: "off", At: at}}, log.changes)
	require.Equal(t, 2, store.saves, "an unchanged value writes nothing")

	store.saveErr = errors.New("disk full")
	_, err = svc.Set(t.Context(), "max_live", new("3"))
	require.Error(t, err)
	require.Len(t, log.changes, 2, "nothing is logged for a change that was not saved")
}

func TestSet_AChangeTheLogCannotTakeIsStillSavedAndInEffectAndSaysSoInTheEngineLog(t *testing.T) {
	var out bytes.Buffer
	svc := settings.New(defaults(), &fileStore{}).WithLog(&changeLog{err: errors.New("database is locked")}, time.Now).WithLogger(slog.New(slog.NewTextHandler(&out, nil)))

	_, err := svc.Set(t.Context(), "max_live", new("3"))

	require.NoError(t, err)
	require.Equal(t, 3, svc.Live().MaxLive)
	require.Contains(t, out.String(), "could not be written to the event log")
}

func TestLoad_WarnsOnceWhenASavedValueWinsOverAVariableThatIsSet(t *testing.T) {
	saved, err := domain.NewLiveOverrides(map[string]string{"max_live": "5", "model_fast": "claude-haiku-4-5", "breakers": "off"})
	require.NoError(t, err)
	facts := defaults()
	facts.Set = map[string]bool{"SCV_MAX_LIVE": true, "SCV_MODEL_FAST": true, "SCV_MODEL_DEEP": true}
	var out bytes.Buffer
	svc := settings.New(facts, &fileStore{saved: saved, found: true}).WithLogger(slog.New(slog.NewTextHandler(&out, nil)))

	require.NoError(t, svc.Load(t.Context()))

	require.Equal(t, 1, strings.Count(out.String(), "level=WARN"))
	require.Contains(t, out.String(), `variables="[SCV_MODEL_FAST SCV_MAX_LIVE]"`)

	out.Reset()
	quiet := settings.New(defaults(), &fileStore{saved: saved, found: true}).WithLogger(slog.New(slog.NewTextHandler(&out, nil)))
	require.NoError(t, quiet.Load(t.Context()))
	require.Empty(t, out.String(), "no variable is set, so nothing is shadowed")
}
