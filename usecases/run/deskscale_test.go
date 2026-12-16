package run_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func uuidOf(n int) string {
	return fmt.Sprintf("%08x-0000-4000-8000-%012x", n, n)
}

func liveRunWithApprovals(t testing.TB, n int, persona domain.PersonaID) domain.Run {
	t.Helper()
	workspace, err := domain.ParseWorkspace(fmt.Sprintf("/data/ws/run-%d", n))
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	r, _ := domain.StartRunInSession(domain.RunID(uuidOf(n)), persona, workspace, model, 200000, false, "", false, at)
	r, _, err = r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332", Tools: []string{"Bash"}, PermissionMode: "default"}, at)
	require.NoError(t, err)
	for i := range 2 {
		request := domain.ApprovalRequest{ID: domain.ApprovalID(uuidOf(1_000_000 + n*10 + i)), ToolUseID: fmt.Sprintf("toolu_%d_%d", n, i), Tool: "Bash", Input: []byte(`{"command":"go test ./..."}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}
		r, _, err = r.OpenApproval(request, at)
		require.NoError(t, err)
		r, _, err = r.DecideApproval(request.ID, domain.ApprovalAllowed, "ok", at)
		require.NoError(t, err)
	}
	return r
}

func stopped(t testing.TB, r domain.Run) domain.Run {
	t.Helper()
	next, _, err := r.Stop(domain.ProcessExit{}, time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	return next
}

var historyPersonas = []domain.PersonaID{"erlich", "dinesh", "gilfoyle", "jared"}

func seedHistory(t testing.TB, store *sqlite.Store, ended int) {
	t.Helper()
	for n := 1; n <= ended; n++ {
		require.NoError(t, store.SaveRun(t.Context(), stopped(t, liveRunWithApprovals(t, n, historyPersonas[n%len(historyPersonas)]))))
	}
	for n := ended + 1; n <= ended+3; n++ {
		require.NoError(t, store.SaveRun(t.Context(), liveRunWithApprovals(t, n, historyPersonas[n%len(historyPersonas)])))
	}
}

func BenchmarkDeskSnapshot(b *testing.B) {
	for _, ended := range []int{1000, 5000, 10000} {
		b.Run(fmt.Sprintf("%d_runs", ended), func(b *testing.B) {
			store, err := sqlite.Open(b.Context(), b.TempDir()+"/engine.db")
			require.NoError(b, err)
			b.Cleanup(func() { _ = store.Close() })
			seedHistory(b, store, ended)
			svc := run.New(store, &fakeRuntime{}, &fakeWorkspaces{}, newManualEnv()).WithSettings(run.Settings{EngineRoot: "/data", Home: "/home/me"})
			var listed int
			b.ResetTimer()
			for b.Loop() {
				desk, err := svc.Snapshot(b.Context())
				require.NoError(b, err)
				listed = len(desk.Runs)
			}
			b.ReportMetric(float64(listed), "runs_listed")
		})
	}
}

func BenchmarkStopped(b *testing.B) {
	for _, ended := range []int{1000, 5000, 10000} {
		b.Run(fmt.Sprintf("%d_runs", ended), func(b *testing.B) {
			store, err := sqlite.Open(b.Context(), b.TempDir()+"/engine.db")
			require.NoError(b, err)
			b.Cleanup(func() { _ = store.Close() })
			seedHistory(b, store, ended)
			svc := run.New(store, &fakeRuntime{}, &fakeWorkspaces{}, newManualEnv()).WithSettings(run.Settings{EngineRoot: "/data", Home: "/home/me"})
			b.Run("live_only", func(b *testing.B) {
				for b.Loop() {
					_, err := svc.Stopped(b.Context())
					require.NoError(b, err)
				}
			})
			b.Run("every_run", func(b *testing.B) {
				for b.Loop() {
					_, err := store.Runs(b.Context())
					require.NoError(b, err)
				}
			})
		})
	}
}
