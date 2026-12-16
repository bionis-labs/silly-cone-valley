package e2e_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type recordingAgent struct {
	mu        sync.Mutex
	submitted map[domain.RunID][]domain.ChecklistEntry
	blocked   map[domain.RunID]string
	commit    string
}

func newRecordingAgent() *recordingAgent {
	return &recordingAgent{submitted: map[domain.RunID][]domain.ChecklistEntry{}, blocked: map[domain.RunID]string{}, commit: strings.Repeat("c0", 20)}
}

func (a *recordingAgent) Submit(_ context.Context, id domain.RunID, checklist []domain.ChecklistEntry, _ domain.ReviewChoiceInput, _ domain.ConsultInput) (work.Submission, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.submitted[id] = checklist
	hash, err := domain.ParseGitHash(a.commit)
	return work.Submission{Commit: hash}, err
}

func (a *recordingAgent) Block(_ context.Context, id domain.RunID, reason, _ string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.blocked[id] = reason
	return "", nil
}

func (a *recordingAgent) Note(context.Context, domain.RunID, string) error { return nil }

func (a *recordingAgent) HasInputs(context.Context, domain.RunID) (bool, error) { return false, nil }

func (a *recordingAgent) ReadRecord(context.Context, domain.RunID, string, int) (string, error) {
	return "", domain.ErrNotFound
}

func turnReplies(t *testing.T, session run.Session) string {
	t.Helper()
	var said strings.Builder
	deadline := time.After(time.Minute)
	for {
		select {
		case e, open := <-session.Events():
			require.True(t, open, "the session ended before the turn finished")
			switch ev := e.(type) {
			case run.Message:
				said.WriteString(ev.Text)
			case run.TurnCompleted:
				return said.String()
			}
		case <-deadline:
			t.Fatal("the turn did not finish")
		}
	}
}

func TestToolbox_ACliCallsTheWorkToolsOverTheGatewayAsItsOwnRunAndLosesAccessWhenTheRunCloses(t *testing.T) {
	t.Parallel()
	box, stop, err := mcpgateway.Launch(slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stop()) })
	agent := newRecordingAgent()
	access, err := box.Open(t.Context(), "11111111-1111-4111-8111-111111111111", agent)
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(base, "one"), 0o700))
	rt := claudecli.New(claudecli.Options{Binary: fakeBinary, Env: []string{"PATH=" + os.Getenv("PATH")}, WorkspaceRoot: base})
	session, err := rt.Start(t.Context(), run.SessionSpec{
		ID: newSessionID(t), Dir: filepath.Join(base, "one"), Model: "fake", Tools: []string{"Bash"}, Controller: allowAll{}, MCPConfig: access.MCPConfig, Env: access.Env,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = session.Stop(context.Background(), 5*time.Second) })

	require.NoError(t, session.Send(t.Context(), `fake:mcp work_submit {"checklist":[{"criterion":"a1","met":true,"evidence":"TestLimit"}]}`))
	submitted := turnReplies(t, session)
	box.Close("11111111-1111-4111-8111-111111111111")
	require.NoError(t, session.Send(t.Context(), `fake:mcp work_block {"reason":"late"}`))
	late := turnReplies(t, session)

	require.Contains(t, submitted, "200")
	require.Contains(t, submitted, "Submitted commit c0c0c0c0c0c0")
	require.Equal(t, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "TestLimit"}}, agent.submitted["11111111-1111-4111-8111-111111111111"])
	require.Contains(t, late, "401")
	require.Empty(t, agent.blocked)
}

func TestToolbox_TwoRunsOnOneGatewayEachActAsThemselves(t *testing.T) {
	t.Parallel()
	box, stop, err := mcpgateway.Launch(slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stop()) })
	agent := newRecordingAgent()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	rt := claudecli.New(claudecli.Options{Binary: fakeBinary, Env: []string{"PATH=" + os.Getenv("PATH")}, WorkspaceRoot: base})
	runs := []domain.RunID{"11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"}
	for _, id := range runs {
		access, err := box.Open(t.Context(), id, agent)
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(filepath.Join(base, id.String()[:1]), 0o700))
		session, err := rt.Start(t.Context(), run.SessionSpec{
			ID: newSessionID(t), Dir: filepath.Join(base, id.String()[:1]), Model: "fake", Tools: []string{"Bash"}, Controller: allowAll{}, MCPConfig: access.MCPConfig, Env: access.Env,
		})
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = session.Stop(context.Background(), 5*time.Second) })
		require.NoError(t, session.Send(t.Context(), `fake:mcp work_block {"reason":"stuck `+id.String()[:1]+`"}`))
		require.Contains(t, turnReplies(t, session), "200")
	}

	require.Equal(t, map[domain.RunID]string{runs[0]: "stuck 1", runs[1]: "stuck 2"}, agent.blocked)
}

func TestRealClaude_TheWorkToolsReachTheTaskPortThroughTheRealCLI(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login")
	box, stop, err := mcpgateway.Launch(slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stop()) })
	agent := newRecordingAgent()
	runID := domain.RunID("33333333-3333-4333-8333-333333333333")
	access, err := box.Open(t.Context(), runID, agent)
	require.NoError(t, err)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	dir := filepath.Join(base, "run")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	t.Cleanup(func() { removeCliFolders(t, home, dir) })
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	rt := claudecli.New(claudecli.Options{Binary: "claude", Env: env, WorkspaceRoot: base})
	session, err := rt.Start(t.Context(), run.SessionSpec{
		ID: newSessionID(t), Dir: dir, Model: "haiku", Tools: []string{"Read"}, Controller: allowAll{}, MCPConfig: access.MCPConfig, Env: access.Env,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = session.Stop(context.Background(), 5*time.Second) })

	require.NoError(t, session.Send(t.Context(), `Call the tool mcp__scv__work_submit with a checklist holding one entry: criterion "a1", met true, evidence "ran the tests". Then reply with the single word done.`))
	said := turnReplies(t, session)

	require.Equal(t, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "ran the tests"}}, agent.submitted[runID], said)
}
