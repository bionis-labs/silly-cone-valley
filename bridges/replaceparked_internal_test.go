package bridges

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/drivers/workspacefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

func TestIsConversationRun_IsThePersonasOwnFolderAndNothingElse(t *testing.T) {
	const folder = "/data/persona/erlich"
	id := "6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	for name, tc := range map[string]struct {
		workspace string
		want      bool
	}{
		"the persona's own folder":      {folder, true},
		"a task worktree":               {"/repo/.scv/worktrees/" + id, false},
		"a war room turn":               {"/data/ws/" + room.FolderPrefix + "r1-3", false},
		"a host plan run":               {"/data/ws/" + hostScratchPrefix + id, false},
		"a standup lede run":            {"/data/ws/" + standup.LedeScratch + id, false},
		"another persona's folder":      {"/data/persona/dinesh", false},
		"a folder inside the persona's": {folder + "/sub", false},
		"a run with no folder":          {"", false},
	} {
		require.Equal(t, tc.want, isConversationRun(folder, run.RunView{ID: id, Workspace: tc.workspace}), name)
	}
	require.False(t, isConversationRun("", run.RunView{ID: id, Workspace: ""}), "no folder is never a conversation")
}

func parkIn(t *testing.T, b *Bridges, store *memory.Store, persona domain.PersonaID, folderName string) domain.RunID {
	t.Helper()
	id, err := domain.ParseRunID(b.Environment.NewID())
	require.NoError(t, err)
	dir, err := b.Workspaces.Create(t.Context(), folderName+id.String())
	require.NoError(t, err)
	return parkAt(t, store, persona, id, dir)
}

func parkChat(t *testing.T, b *Bridges, cfg config.Config, store *memory.Store, persona domain.PersonaID) domain.RunID {
	t.Helper()
	id, err := domain.ParseRunID(b.Environment.NewID())
	require.NoError(t, err)
	dir, err := workspacefs.New(cfg.PersonaDir()).Create(t.Context(), persona.String())
	require.NoError(t, err)
	return parkAt(t, store, persona, id, dir)
}

func parkAt(t *testing.T, store *memory.Store, persona domain.PersonaID, id domain.RunID, dir string) domain.RunID {
	t.Helper()
	workspace, err := domain.ParseWorkspace(dir)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	started, events := domain.StartRunInSession(id, persona, workspace, model, 0, false, "", false, at)
	require.NoError(t, store.SaveRun(t.Context(), started, events...))
	live, events, err := started.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, at)
	require.NoError(t, err)
	require.NoError(t, store.SaveRun(t.Context(), live, events...))
	parked, events, err := live.Drain(at)
	require.NoError(t, err)
	require.NoError(t, store.SaveRun(t.Context(), parked, events...))
	return id
}

func TestThreadSend_ReplacesOnlyTheParkedConversationRunOfThatPersonaAndEveryOtherParkedRunStays(t *testing.T) {
	store := memory.NewStore()
	b, cfg := envRecordingBridgesWithConfig(t, store)
	chat := parkChat(t, b, cfg, store, "erlich")
	task := parkIn(t, b, store, "erlich", "")
	turn := parkIn(t, b, store, "erlich", room.FolderPrefix)
	plan := parkIn(t, b, store, "erlich", hostScratchPrefix)
	lede := parkIn(t, b, store, "erlich", standup.LedeScratch)
	otherChat := parkChat(t, b, cfg, store, "dinesh")

	sent, err := b.Thread.Send(t.Context(), "erlich", "hello again")
	require.NoError(t, err)

	state := func(id domain.RunID) (string, string) {
		detail, err := b.Run.Detail(t.Context(), id.String(), 0, 1)
		require.NoError(t, err)
		return detail.Run.State, detail.Run.EndedAs
	}
	got, outcome := state(chat)
	require.Equal(t, "ended", got)
	require.Equal(t, string(domain.OutcomeReplaced), outcome)
	for name, id := range map[string]domain.RunID{"a task run": task, "a war room turn": turn, "a host plan run": plan, "a lede run": lede, "another persona's chat run": otherChat} {
		got, _ := state(id)
		require.Equal(t, "hibernated", got, name+" is not a conversation of this persona and stays parked")
	}
	require.NotEmpty(t, sent.RunID)
}
