package bridges_test

import (
	"context"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

var logger = slog.New(slog.DiscardHandler)

func teamOf(t *testing.T, root string) config.Config {
	t.Helper()
	cfg := config.Defaults(root, t.TempDir())
	cfg.Team = config.TeamFull
	return cfg
}

func TestNew_WiresTheServicesOverAGivenStore(t *testing.T) {
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), teamOf(t, t.TempDir()), logger, bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	require.NotNil(t, b.Runtime)
	desk, err := b.Run.Snapshot(t.Context())
	require.NoError(t, err)
	require.Zero(t, desk.MaxLive, "no cap unless SCV_MAX_LIVE sets one")
	require.Empty(t, desk.Runs)

	view, err := b.Roster.List(t.Context())
	require.NoError(t, err)
	require.Len(t, view.Personas, 15)
	require.EqualValues(t, 15, view.AsOf, "the fifteen creations")

	before := time.Now()
	_, err = b.Roster.Rename(t.Context(), roster.RenameInput{PersonaID: "erlich", Name: "Erlich B."})
	require.NoError(t, err)
	entries, err := store.After(t.Context(), 15, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.False(t, entries[0].Event.OccurredAt().Before(before), "the rename is stamped by the system clock")
}

func TestNew_TheRosterKnowsTheLiveRunsAndGoalsSoTheHostCanBeSwapped(t *testing.T) {
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), teamOf(t, t.TempDir()), logger, bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)

	change, err := b.Roster.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

	require.NoError(t, err)
	require.Equal(t, "host", change.NewHost.Role)
	require.Equal(t, "pm", change.OldHost.Role)
	require.Equal(t, "erlich", change.OldHost.ID)
}

func TestNew_DefaultsToTheSQLiteDatabaseAndKeepsStateAcrossRestarts(t *testing.T) {
	cfg := teamOf(t, filepath.Join(t.TempDir(), "root"))

	first, err := bridges.New(t.Context(), cfg, logger)
	require.NoError(t, err)
	_, err = first.Roster.Rename(t.Context(), roster.RenameInput{PersonaID: "richard", Name: "Rich"})
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second, err := bridges.New(t.Context(), cfg, logger)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, second.Close()) })
	view, err := second.Roster.List(t.Context())
	require.NoError(t, err)
	require.Len(t, view.Personas, 15)
	require.EqualValues(t, 16, view.AsOf, "the cast and the rename")
	require.Equal(t, "Rich", view.Personas[1].Name)
}

func TestNew_ANewDataFolderOnTheDefaultStartsWithTheHostAlone(t *testing.T) {
	cfg := teamOf(t, filepath.Join(t.TempDir(), "root"))
	cfg.Team = config.TeamHost
	b, err := bridges.New(t.Context(), cfg, logger)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	view, err := b.Roster.List(t.Context())

	require.NoError(t, err)
	require.Len(t, view.Personas, 1)
	require.Equal(t, "host", view.Personas[0].Role)
	require.Len(t, view.Hirable, 14)
}

type allowEverything struct{}

func (allowEverything) Decide(context.Context, run.ToolRequest) (run.Decision, error) {
	return run.Decision{Verdict: run.VerdictAllow}, nil
}

func (allowEverything) Approve(context.Context, run.ToolRequest) (run.Approval, error) {
	return run.Approval{Allow: true}, nil
}

func TestNew_RunsASessionAgainstTheClaudeNamedInTheEnvironment(t *testing.T) {
	bin := bridges.FakeClaude
	env := map[string]string{"USERPROFILE": t.TempDir(), "SCV_ROOT": filepath.Join(t.TempDir(), "root"), "SCV_CLAUDE_BIN": bin, "SCV_TEAM": "full"}
	cfg, err := config.Load(func(name string) string { return env[name] })
	require.NoError(t, err)
	b, err := bridges.New(t.Context(), cfg, logger, bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	dir, err := b.Workspaces.Create(t.Context(), b.Environment.NewID())
	require.NoError(t, err)

	s, err := b.Runtime.Start(t.Context(), run.SessionSpec{ID: b.Environment.NewID(), Dir: dir, Model: "fake", Tools: []string{"Bash"}, Controller: allowEverything{}})
	require.NoError(t, err)
	require.Equal(t, "fake-1.2.3", s.Info().Version)
	require.NoError(t, s.Send(t.Context(), "hello"))

	var said []string
	for e := range s.Events() {
		if m, ok := e.(run.Message); ok {
			said = append(said, m.Text)
		}
		if _, done := e.(run.TurnCompleted); done {
			break
		}
	}
	require.Equal(t, []string{"echo: hello"}, said)
	info, err := s.Stop(t.Context(), 2*time.Second)
	require.NoError(t, err)
	require.Zero(t, info.Swept)
	swept, err := b.Runtime.Sweep(t.Context(), dir, "")
	require.NoError(t, err)
	require.Zero(t, swept)
}

func TestNew_TheToolGatewayListensOnLoopbackAndStopsWithTheBridges(t *testing.T) {
	b, err := bridges.New(t.Context(), teamOf(t, t.TempDir()), logger, bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)

	access, err := b.Toolbox.Open(t.Context(), "run-1", idleAgent{})
	require.NoError(t, err)

	require.Contains(t, access.MCPConfig, "http://127.0.0.1:")
	require.NoError(t, b.Close())
}

type idleAgent struct{}

func (idleAgent) Submit(context.Context, domain.RunID, []domain.ChecklistEntry, domain.ReviewChoiceInput, domain.ConsultInput) (work.Submission, error) {
	return work.Submission{}, nil
}
func (idleAgent) HasInputs(context.Context, domain.RunID) (bool, error) { return false, nil }
func (idleAgent) ReadRecord(context.Context, domain.RunID, string, int) (string, error) {
	return "", domain.ErrNotFound
}
func (idleAgent) Block(context.Context, domain.RunID, string, string) (string, error) {
	return "", nil
}
func (idleAgent) Note(context.Context, domain.RunID, string) error { return nil }

func TestNew_WithStartGapSpacesTheStartsOfRunsByThatMuchInsteadOfFiveSeconds(t *testing.T) {
	bin := bridges.FakeClaude
	env := map[string]string{"USERPROFILE": t.TempDir(), "SCV_ROOT": filepath.Join(t.TempDir(), "root"), "SCV_CLAUDE_BIN": bin, "SCV_TEAM": "full"}
	cfg, err := config.Load(func(name string) string { return env[name] })
	require.NoError(t, err)
	b, err := bridges.New(t.Context(), cfg, logger, bridges.WithStore(memory.NewStore()), bridges.WithStartGap(time.Millisecond))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	started := time.Now()
	for _, persona := range []string{"erlich", "richard", "dinesh"} {
		sent, err := b.Thread.Send(t.Context(), persona, "hello")
		require.NoError(t, err)
		require.NotEmpty(t, sent.RunID)
	}

	require.Less(t, time.Since(started), 4*time.Second, "the default gap of five seconds would make the third start wait ten")
}

func TestClose_StopsTheRunsStillLiveSoNoClaudeProcessOutlivesTheBridges(t *testing.T) {
	bin := bridges.FakeClaude
	cfg := teamOf(t, filepath.Join(t.TempDir(), "root"))
	cfg.Claude = config.Claude{Binary: bin}
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), cfg, logger, bridges.WithStore(store), bridges.WithStartGap(time.Millisecond))
	require.NoError(t, err)
	started, err := b.Thread.Send(t.Context(), "erlich", "hello")
	require.NoError(t, err)
	id, err := domain.ParseRunID(started.RunID)
	require.NoError(t, err)

	require.NoError(t, b.Close())

	got, err := store.GetRun(t.Context(), id)
	require.NoError(t, err)
	require.NotEqual(t, domain.RunStateLive, got.State())
	require.NotEqual(t, domain.RunStateStarting, got.State())
}

func TestHTTPOptions_EveryServiceTheAPIServesIsHandedOverSoNoCallerCanForgetOne(t *testing.T) {
	b, err := bridges.New(t.Context(), teamOf(t, t.TempDir()), logger, bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	opts := b.HTTPOptions(fstest.MapFS{}, "token", logger)

	fields := reflect.ValueOf(opts)
	for i := range fields.NumField() {
		require.Falsef(t, fields.Field(i).IsZero(), "Options.%s is left empty", fields.Type().Field(i).Name)
	}
}

func TestClose_AStandupAskedForAfterTheBridgesCloseIsRefusedAndNeverReachesTheClosedVault(t *testing.T) {
	b, err := bridges.New(t.Context(), teamOf(t, t.TempDir()), logger, bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	b.Records.Start()
	<-b.Records.Ready()
	require.NoError(t, b.Close())

	_, err = b.Standup.Write(t.Context())

	require.ErrorIs(t, err, standup.ErrUnavailable)
	require.Equal(t, "The engine is shutting down.", err.Error())
}
