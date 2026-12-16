package bridges

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

func startRoomTurn(t *testing.T, b *Bridges, tier domain.RoomTier) string {
	t.Helper()
	rooms := roomRunsOf(b)
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	id, err := domain.ParseRunID(b.Environment.NewID())
	require.NoError(t, err)
	require.NoError(t, rooms.Start(t.Context(), room.StartTurn{
		RunID: id, Persona: domain.NewPersona("erlich", name, domain.RoleHost), Tier: tier, Folder: room.FolderPrefix + b.Environment.NewID() + "-3",
		Prompt: room.PromptMarker + " War room, turn 3 of 8.", Tool: room.ToolModerate, Agent: quietRoom{},
	}))
	t.Cleanup(func() { _ = b.Run.Stop(context.Background(), id.String()) })
	started, err := b.Run.Detail(t.Context(), id.String(), 0, 1)
	require.NoError(t, err)
	require.NoError(t, b.Run.Stop(t.Context(), id.String()))
	return started.Run.Model
}

func withHostTier(t *testing.T, b *Bridges, tier string) {
	t.Helper()
	_, err := b.Roster.SetModel(t.Context(), "erlich", &tier, nil)
	require.NoError(t, err)
}

func TestRoomRuns_AHostTierChangesTheModelOfATurnByRoleButNeverOneTheEnginePinnedToAPurpose(t *testing.T) {
	b := envRecordingBridges(t)
	withHostTier(t, b, "fast")

	require.Equal(t, "haiku", startRoomTurn(t, b, domain.RoomTierRole), "a turn that follows the role follows the tier")
	require.Equal(t, "opus", startRoomTurn(t, b, domain.RoomTierHost), "the host's proposal keeps the host model")
	withHostTier(t, b, "deep")
	require.Equal(t, "haiku", startRoomTurn(t, b, domain.RoomTierFast), "the host's summary keeps the fast model")
}

func TestRoomRuns_AModelNamedForThePersonaWinsOverItsTierButNeverOverAModelTheEnginePinned(t *testing.T) {
	b := envRecordingBridges(t)
	withHostTier(t, b, "fast")
	name := "claude-sonnet-4-5"
	_, err := b.Roster.SetModel(t.Context(), "erlich", nil, &name)
	require.NoError(t, err)

	require.Equal(t, name, startRoomTurn(t, b, domain.RoomTierRole))
	require.Equal(t, "opus", startRoomTurn(t, b, domain.RoomTierHost))
	require.Equal(t, "haiku", startRoomTurn(t, b, domain.RoomTierFast))
}

func TestLiveSettings_AFastModelSavedInSettingsTakesTheNextRunWithNoRestartAndResetGoesBack(t *testing.T) {
	b := envRecordingBridges(t)
	withHostTier(t, b, "fast")
	require.Equal(t, "haiku", startRoomTurn(t, b, domain.RoomTierRole))

	saved := "claude-haiku-4-5"
	_, err := b.Settings.Set(t.Context(), "model_fast", &saved)
	require.NoError(t, err)
	require.Equal(t, saved, startRoomTurn(t, b, domain.RoomTierRole), "a persona on the fast tier")
	require.Equal(t, saved, startRoomTurn(t, b, domain.RoomTierFast), "the host's summary")

	_, err = b.Settings.Set(t.Context(), "model_fast", nil)
	require.NoError(t, err)
	require.Equal(t, "haiku", startRoomTurn(t, b, domain.RoomTierRole))
}

func TestLiveSettings_RaisingTheCapStartsTheWorkThatWaitedForAPlaceWithNoOtherTrigger(t *testing.T) {
	b := envRecordingBridges(t)
	b.Thread.WithTick(time.Hour)
	b.Thread.Start()
	one, two := "1", "2"
	_, err := b.Settings.Set(t.Context(), "max_live", &one)
	require.NoError(t, err)
	first, err := b.Thread.Send(t.Context(), "erlich", "Hello.")
	require.NoError(t, err)
	require.False(t, first.Queued)
	eventually.Until(t, func() bool { return b.Run.Live().Count == 1 }, 5*time.Second, 10*time.Millisecond, "the first conversation is live")
	waiting, err := b.Thread.Send(t.Context(), "dinesh", "Hello.")
	require.NoError(t, err)
	require.True(t, waiting.Queued, "the one place is taken")

	_, err = b.Settings.Set(t.Context(), "max_live", &two)
	require.NoError(t, err)

	eventually.Until(t, func() bool {
		_, held, err := b.Run.LiveOf(t.Context(), "dinesh")
		return err == nil && held
	}, 5*time.Second, 10*time.Millisecond, "the waiting conversation starts once the cap is raised")
	require.Equal(t, 2, b.Run.Live().Count)
}

func TestLiveSettings_EachSavedChangeIsOneEventInTheEnginesLog(t *testing.T) {
	store := memory.NewStore()
	b := envRecordingBridgesOn(t, store)
	off := "off"
	for _, value := range []*string{&off, &off, nil} {
		_, err := b.Settings.Set(t.Context(), "breakers", value)
		require.NoError(t, err)
	}

	entries, err := store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var changes []domain.SettingsChanged
	for _, e := range entries {
		if change, ok := e.Event.(domain.SettingsChanged); ok {
			changes = append(changes, change)
		}
	}
	require.Len(t, changes, 2, "the same value again is not a change")
	require.Equal(t, [2]string{"", "off"}, [2]string{changes[0].From, changes[0].To})
	require.Equal(t, [2]string{"off", ""}, [2]string{changes[1].From, changes[1].To})
}

func TestHostLede_StartsOnTheFastModelWhateverTierTheHostHas(t *testing.T) {
	b := envRecordingBridges(t)
	withHostTier(t, b, "deep")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	go func() { _, _ = b.lede.Ask(ctx, standup.LedeRequest{Standup: "x"}) }()

	var model string
	eventually.Until(t, func() bool {
		live, held, err := b.Run.LiveOf(t.Context(), "erlich")
		model = live.Model
		return err == nil && held && live.Model != ""
	}, 15*time.Second, 10*time.Millisecond, "the lede run started")

	require.Equal(t, "haiku", model)
}
