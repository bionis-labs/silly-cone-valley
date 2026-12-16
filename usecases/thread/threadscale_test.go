package thread_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type scaleEnv struct{ at time.Time }

func (e scaleEnv) Now() time.Time                     { return e.at }
func (scaleEnv) After(time.Duration) <-chan time.Time { return nil }
func (scaleEnv) NewID() string                        { return "" }

type readOnlyRuns struct{ *run.Service }

func (readOnlyRuns) Start(context.Context, run.StartInput) (run.RunView, error) {
	return run.RunView{}, errors.New("a thread read starts no run")
}

func seedConversation(b *testing.B, store *sqlite.Store, runs int) {
	b.Helper()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	model, err := domain.ParseModel("haiku")
	require.NoError(b, err)
	for n := 1; n <= runs; n++ {
		id := fmt.Sprintf("%08x-0000-4000-8000-%012x", n, n)
		workspace, err := domain.ParseWorkspace("/data/ws/" + id)
		require.NoError(b, err)
		r, events := domain.StartRunInSession(domain.RunID(id), "erlich", workspace, model, 200000, false, "", false, at)
		require.NoError(b, store.SaveRun(b.Context(), r, events...))
		r, events, err = r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332", Tools: []string{"Bash"}, PermissionMode: "default"}, at)
		require.NoError(b, err)
		prompt, err := domain.ParsePrompt(fmt.Sprintf("question %d", n))
		require.NoError(b, err)
		r, said, err := r.OwnerSaid(prompt, at)
		require.NoError(b, err)
		events = append(events, said...)
		events = append(events, r.Said(domain.RoleAssistant, fmt.Sprintf("answer %d", n), at))
		r, _, err = r.TurnStarted()
		require.NoError(b, err)
		r, done, err := r.TurnCompleted(domain.TurnResult{Context: 40000 + n}, at)
		require.NoError(b, err)
		events = append(events, done...)
		r, ended, err := r.Stop(domain.ProcessExit{}, at)
		require.NoError(b, err)
		require.NoError(b, store.SaveRun(b.Context(), r, append(events, ended...)...))
	}
}

func BenchmarkThreadFirstReadAfterARestart(b *testing.B) {
	for _, runs := range []int{1000, 5000, 10000} {
		b.Run(fmt.Sprintf("%d_runs", runs), func(b *testing.B) {
			store, err := sqlite.Open(b.Context(), b.TempDir()+"/engine.db")
			require.NoError(b, err)
			b.Cleanup(func() { _ = store.Close() })
			for _, p := range domain.Cast() {
				require.NoError(b, store.Save(b.Context(), p))
			}
			seedConversation(b, store, runs)
			env := scaleEnv{at: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)}
			runSvc := run.New(store, nil, nil, env).WithSettings(run.Settings{EngineRoot: "/data", Home: "/home/me"})
			b.ResetTimer()
			for b.Loop() {
				b.StopTimer()
				svc := thread.New(readOnlyRuns{runSvc}, store, env).WithReader(runSvc, nil)
				b.StartTimer()
				view, err := svc.Thread(b.Context(), "erlich")
				require.NoError(b, err)
				require.NotEmpty(b, view.Items)
			}
		})
	}
}
