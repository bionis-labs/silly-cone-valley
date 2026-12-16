package bridges

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	memoryuc "github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type roomDesk struct {
	b      *Bridges
	store  *memory.Store
	cfgDir string
}

func newRoomDesk(t *testing.T) *roomDesk {
	t.Helper()
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	cfg := teamConfig(t, t.TempDir())
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	return &roomDesk{b: b, store: store, cfgDir: cfg.VaultDir()}
}

func (d *roomDesk) plant(t *testing.T, id, topic string, parties [2]domain.PersonaID) domain.Room {
	t.Helper()
	roomID, err := domain.ParseRoomID(id)
	require.NoError(t, err)
	opened, events, err := domain.OpenRoom(domain.RoomOpening{
		ID: roomID, Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: parties, Moderator: "erlich", Topic: mustTopic(t, topic),
	}, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	created, _, err := d.store.OpenRoom(t.Context(), opened, events...)
	require.NoError(t, err)
	return created
}

func (d *roomDesk) decide(t *testing.T, id, text string, at time.Time) {
	t.Helper()
	roomID, err := domain.ParseRoomID(id)
	require.NoError(t, err)
	_, err = d.store.UpdateRoom(t.Context(), roomID, func(r domain.Room) (domain.Room, []domain.Event, error) { return r.Decide(text, at) })
	require.NoError(t, err)
}

func (d *roomDesk) decisionFiles(t *testing.T) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(d.cfgDir, "decisions", "*.md"))
	require.NoError(t, err)
	return matches
}

func (d *roomDesk) startRecords(t *testing.T) {
	t.Helper()
	d.b.Records.Start()
	select {
	case <-d.b.Records.Ready():
	case <-time.After(30 * time.Second):
		t.Fatal("the records never became ready")
	}
}

func TestRoomWiring_TheOwnersDecisionIsRecordedThroughTheHookAndTheRoomKnowsItsRecord(t *testing.T) {
	d := newRoomDesk(t)
	d.plant(t, recordRoomOne, "Where does the limiter live?", [2]domain.PersonaID{"dinesh", "gilfoyle"})
	d.startRecords(t)

	decided, err := d.b.Room.Decide(t.Context(), recordRoomOne, "Keep it in the middleware.")

	require.NoError(t, err)
	d.b.roomRecords.running.Wait()
	require.Len(t, d.decisionFiles(t), 1)
	got, err := d.b.Room.Get(t.Context(), decided.ID)
	require.NoError(t, err)
	require.Equal(t, "decisions/"+strings.TrimSuffix(filepath.Base(d.decisionFiles(t)[0]), ".md"), got.Decision.Record)
}

func TestRoomWiring_AStartWritesTheRecordOfARoomWhoseHookNeverFiredAndASecondStartWritesNothing(t *testing.T) {
	d := newRoomDesk(t)
	d.plant(t, recordRoomOne, "Where does the limiter live?", [2]domain.PersonaID{"dinesh", "gilfoyle"})
	d.decide(t, recordRoomOne, "Keep it in the middleware.", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	d.startRecords(t)

	d.b.roomRecords.catchUp()
	eventually.Until(t, func() bool { return len(d.decisionFiles(t)) == 1 }, 30*time.Second, 10*time.Millisecond, "the catch-up writes the record")
	d.b.roomRecords.catchUp()
	d.b.roomRecords.running.Wait()

	require.Len(t, d.decisionFiles(t), 1)
	got, err := d.b.Room.Get(t.Context(), recordRoomOne)
	require.NoError(t, err)
	require.NotEmpty(t, got.Decision.Record)
}

func TestRoomWiring_ARoomCardSitsInTheThreadAtTheSequenceOfItsOpeningEventAndAfterWhatCameBeforeIt(t *testing.T) {
	d := newRoomDesk(t)
	d.plant(t, recordRoomOne, "Where does the limiter live?", [2]domain.PersonaID{"dinesh", "gilfoyle"})
	opened, err := d.store.RoomHistory(t.Context(), domain.RoomID(recordRoomOne), 0, 1)
	require.NoError(t, err)
	require.Len(t, opened, 1)

	view, err := d.b.Thread.Thread(t.Context(), "dinesh")

	require.NoError(t, err)
	require.Len(t, view.Items, 1)
	require.Equal(t, opened[0].Seq, view.Items[0].Seq)
	require.Positive(t, view.Items[0].Seq)
}

func TestRoomWiring_EveryParticipantAndTheModeratorGetsOneCardAndOneWorkLogLinePerRoomAndOthersGetNone(t *testing.T) {
	d := newRoomDesk(t)
	d.plant(t, recordRoomOne, "Where does the limiter live?", [2]domain.PersonaID{"dinesh", "gilfoyle"})
	d.plant(t, recordRoomTwo, "Which helper do we share?", [2]domain.PersonaID{"dinesh", "laurie"})
	d.decide(t, recordRoomOne, "Keep it in the middleware.", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))

	cards := map[string][]thread.Item{}
	logs := map[string]int{}
	for _, persona := range []string{"dinesh", "gilfoyle", "laurie", "erlich", "richard"} {
		view, err := d.b.Thread.Thread(t.Context(), persona)
		require.NoError(t, err)
		for _, item := range view.Items {
			if item.Kind == thread.ItemRoom {
				cards[persona] = append(cards[persona], item)
			}
		}
		entries, err := d.b.Memory.Entries(t.Context(), domain.PersonaID(persona))
		require.NoError(t, err)
		for _, e := range entries {
			if e.Kind == "room" {
				logs[persona]++
			}
		}
	}

	require.Len(t, cards["dinesh"], 2, "one card for each room Dinesh took part in")
	require.Len(t, cards["gilfoyle"], 1)
	require.Len(t, cards["laurie"], 1)
	require.Len(t, cards["erlich"], 2, "the moderator has a card for each room too")
	require.Empty(t, cards["richard"])
	require.Equal(t, map[string]int{"dinesh": 2, "gilfoyle": 1, "laurie": 1, "erlich": 2}, logs)
	for _, item := range cards["erlich"] {
		require.Equal(t, thread.RoomModerator, item.Room.Role)
	}
	for _, e := range entriesOf(t, d, "dinesh") {
		if e.Subject == "Where does the limiter live?" {
			require.Contains(t, e.Text, "took part in a war room with Gilfoyle.")
			require.NotContains(t, e.Text, "Dinesh and Gilfoyle")
		}
	}
	for _, item := range cards["gilfoyle"] {
		require.Equal(t, thread.RoomParty, item.Room.Role)
		require.Equal(t, "decided", item.Room.State)
		require.Equal(t, "Keep it in the middleware.", item.Room.Decision)
		require.Equal(t, recordRoomOne, item.Room.Room)
		require.Equal(t, "Where does the limiter live?", item.Room.Topic)
	}
}

func entriesOf(t *testing.T, d *roomDesk, persona string) []memoryuc.LogEntry {
	t.Helper()
	entries, err := d.b.Memory.Entries(t.Context(), domain.PersonaID(persona))
	require.NoError(t, err)
	return entries
}
