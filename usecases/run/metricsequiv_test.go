package run_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type step = func(domain.Run) (domain.Run, []domain.Event, error)

type scriptedRun struct {
	run   domain.Run
	steps []step
	next  int
}

func (s *scriptedRun) done() bool { return s.next == len(s.steps) }

func (s *scriptedRun) advance(t testing.TB, repo run.Repository) {
	t.Helper()
	next, events, err := s.steps[s.next](s.run)
	require.NoError(t, err)
	s.next++
	s.run = next
	require.NoError(t, repo.SaveRun(t.Context(), next, events...))
}

var metricsEpoch = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func minutesIn(n int) time.Time { return metricsEpoch.Add(time.Duration(n) * time.Minute) }

func approvalOf(n, i int) domain.ApprovalRequest {
	return domain.ApprovalRequest{ID: domain.ApprovalID(uuidOf(2_000_000 + n*10 + i)), ToolUseID: fmt.Sprintf("toolu_%d_%d", n, i), Tool: "Bash", Input: []byte(`{"command":"go test ./..."}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}
}

func startStep(n int, at int) step {
	return func(domain.Run) (domain.Run, []domain.Event, error) {
		workspace, err := domain.ParseWorkspace(fmt.Sprintf("/data/ws/run-%d", n))
		if err != nil {
			return domain.Run{}, nil, err
		}
		model, err := domain.ParseModel("haiku")
		if err != nil {
			return domain.Run{}, nil, err
		}
		r, events := domain.StartRunInSession(domain.RunID(uuidOf(n)), historyPersonas[n%len(historyPersonas)], workspace, model, 200000, false, "", false, minutesIn(at))
		return r, events, nil
	}
}

func initStep(at int) step {
	return func(r domain.Run) (domain.Run, []domain.Event, error) {
		return r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332", Tools: []string{"Bash"}, PermissionMode: "default"}, minutesIn(at))
	}
}

func openStep(n, i, at int) step {
	return func(r domain.Run) (domain.Run, []domain.Event, error) {
		return r.OpenApproval(approvalOf(n, i), minutesIn(at))
	}
}

func decideStep(n, i, at int) step {
	return func(r domain.Run) (domain.Run, []domain.Event, error) {
		return r.DecideApproval(approvalOf(n, i).ID, domain.ApprovalAllowed, "ok", minutesIn(at))
	}
}

func drainStep(at int) step {
	return func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Drain(minutesIn(at)) }
}

func interruptStep(reason domain.InterruptReason, at int) step {
	return func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Interrupted(reason, minutesIn(at)) }
}

func resumeStep(at int) step {
	return func(r domain.Run) (domain.Run, []domain.Event, error) {
		r, _, err := r.Resume()
		if err != nil {
			return r, nil, err
		}
		return r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332", Tools: []string{"Bash"}, PermissionMode: "default"}, minutesIn(at))
	}
}

func stopStep(at int) step {
	return func(r domain.Run) (domain.Run, []domain.Event, error) {
		return r.Stop(domain.ProcessExit{}, minutesIn(at))
	}
}

func scriptOf(n int) []step {
	base := n % 40
	switch n % 7 {
	case 0:
		return []step{startStep(n, base), initStep(base + 1), openStep(n, 0, base+2), decideStep(n, 0, base+5), openStep(n, 1, base+6), decideStep(n, 1, base+16), stopStep(base + 30)}
	case 1:
		return []step{startStep(n, base), initStep(base + 1), openStep(n, 0, base+3)}
	case 2:
		return []step{startStep(n, base), initStep(base + 1), openStep(n, 0, base+2), decideStep(n, 0, base+4), drainStep(base + 20), resumeStep(base + 50), openStep(n, 1, base+52), decideStep(n, 1, base+53), drainStep(base + 80)}
	case 3:
		return []step{startStep(n, base), initStep(base + 1), openStep(n, 0, base+2), decideStep(n, 0, base+4), interruptStep(domain.InterruptEngineRestart, base+400)}
	case 4:
		return []step{startStep(n, base), initStep(base + 1), drainStep(base + 9), stopStep(base + 100)}
	case 5:
		return []step{startStep(n, base), initStep(base + 1), openStep(n, 0, base+2), decideStep(n, 0, base+3), interruptStep(domain.InterruptProcessExit, base+44), resumeStep(base + 60), stopStep(base + 90)}
	default:
		return []step{startStep(n, base), initStep(base + 1), openStep(n, 0, base+2), decideStep(n, 0, base+7), openStep(n, 1, base+8)}
	}
}

func seedMixed(t testing.TB, repo run.Repository, from, to int) []*scriptedRun {
	t.Helper()
	var scripts []*scriptedRun
	for n := from; n <= to; n++ {
		scripts = append(scripts, &scriptedRun{steps: scriptOf(n)})
	}
	for pending := true; pending; {
		pending = false
		for _, s := range scripts {
			if !s.done() {
				s.advance(t, repo)
				pending = true
			}
		}
	}
	return scripts
}

func legacyMetrics(ctx context.Context, repo run.Repository, now time.Time) (run.MetricsView, error) {
	snap, err := repo.Runs(ctx)
	if err != nil {
		return run.MetricsView{}, err
	}
	var events []domain.Event
	for _, r := range snap.Runs {
		for after := uint64(0); ; {
			page, err := repo.RunHistory(ctx, r.ID(), after, 1000)
			if err != nil {
				return run.MetricsView{}, err
			}
			for _, entry := range page {
				events = append(events, entry.Event)
				after = entry.Seq
			}
			if len(page) < 1000 {
				break
			}
		}
	}
	measured := legacyMeasureInbox(events, now)
	view := run.MetricsView{AsOf: snap.AsOf, Opened: measured.Opened, Decided: measured.Decided, ActiveSeconds: measured.ActiveTime.Seconds()}
	if perHour, ok := measured.CardsPerAgentHour(); ok {
		view.CardsPerAgentHour = &perHour
	}
	if measured.HasDecisions() {
		median := measured.MedianDecision.Seconds()
		view.MedianDecisionSeconds = &median
	}
	return view, nil
}

type historyCounter struct {
	run.Repository
	history atomic.Int64
}

func (c *historyCounter) RunHistory(ctx context.Context, id domain.RunID, after uint64, limit int) ([]feed.Entry, error) {
	c.history.Add(1)
	return c.Repository.RunHistory(ctx, id, after, limit)
}

func metricsStores(t *testing.T) map[string]run.Repository {
	t.Helper()
	disk, err := sqlite.Open(t.Context(), t.TempDir()+"/engine.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = disk.Close() })
	return map[string]run.Repository{"memory": memory.NewStore(), "sqlite": disk}
}

func metricsService(repo run.Repository) *run.Service {
	env := newManualEnv()
	env.now = metricsEpoch.Add(24 * time.Hour)
	env.freeze()
	return run.New(repo, &fakeRuntime{}, &fakeWorkspaces{}, env).WithSettings(run.Settings{EngineRoot: "/data", Home: "/home/me"})
}

func requireSameAsLegacy(t *testing.T, svc *run.Service, repo run.Repository) run.MetricsView {
	t.Helper()
	got, err := svc.Metrics(t.Context())
	require.NoError(t, err)
	want, err := legacyMetrics(t.Context(), repo, metricsEpoch.Add(24*time.Hour))
	require.NoError(t, err)
	require.Equal(t, want, got)
	return got
}

func stopFirstLive(t *testing.T, repo run.Repository, scripts []*scriptedRun) {
	t.Helper()
	for _, s := range scripts {
		if s.run.State() == domain.RunStateLive {
			next, events, err := s.run.Stop(domain.ProcessExit{}, minutesIn(1000))
			require.NoError(t, err)
			require.NoError(t, repo.SaveRun(t.Context(), next, events...))
			s.run = next
			return
		}
	}
	t.Fatal("no live run in the fixture")
}

func TestMetrics_AreTheSameAsMeasuringEveryRunsWholeHistoryOnAMixOfRuns(t *testing.T) {
	for name, repo := range metricsStores(t) {
		t.Run(name, func(t *testing.T) {
			scripts := seedMixed(t, repo, 1, 70)
			svc := metricsService(repo)

			first := requireSameAsLegacy(t, svc, repo)
			require.Positive(t, first.Opened)
			require.Positive(t, first.Decided)
			require.NotNil(t, first.CardsPerAgentHour)
			require.NotNil(t, first.MedianDecisionSeconds)
			requireSameAsLegacy(t, svc, repo)

			for _, s := range scripts {
				if s.run.State() == domain.RunStateLive && len(s.run.OpenApprovals()) > 0 {
					next, events, err := s.run.DecideApproval(s.run.OpenApprovals()[0].ID(), domain.ApprovalAllowed, "late", minutesIn(900))
					require.NoError(t, err)
					require.NoError(t, repo.SaveRun(t.Context(), next, events...))
					s.run = next
					break
				}
			}
			requireSameAsLegacy(t, svc, repo)

			stopFirstLive(t, repo, scripts)
			requireSameAsLegacy(t, svc, repo)

			seedMixed(t, repo, 71, 80)
			requireSameAsLegacy(t, svc, repo)
		})
	}
}

func TestMetrics_ARunThatChangesAgainAfterItWasCountedIsCountedOnceNotTwice(t *testing.T) {
	for name, repo := range metricsStores(t) {
		t.Run(name, func(t *testing.T) {
			var scripts []*scriptedRun
			for n := 1; n <= 28; n++ {
				scripts = append(scripts, &scriptedRun{steps: scriptOf(n)})
			}
			svc := metricsService(repo)
			for round := 0; round < 9; round++ {
				for _, s := range scripts {
					if !s.done() {
						s.advance(t, repo)
					}
				}
				requireSameAsLegacy(t, svc, repo)
			}
		})
	}
}

func TestMetrics_ARunThatStartsAndEndsBetweenTwoReadsIsStillCounted(t *testing.T) {
	for name, repo := range metricsStores(t) {
		t.Run(name, func(t *testing.T) {
			seedMixed(t, repo, 1, 14)
			svc := metricsService(repo)
			before := requireSameAsLegacy(t, svc, repo)

			seedMixed(t, repo, 15, 15)
			seedMixed(t, repo, 21, 21)
			after := requireSameAsLegacy(t, svc, repo)

			require.Greater(t, after.Opened, before.Opened)
		})
	}
}

func TestMetrics_AfterTheFirstReadOnlyTheRunsThatChangedAreReadAgain(t *testing.T) {
	counted := &historyCounter{Repository: memory.NewStore()}
	scripts := seedMixed(t, counted, 1, 70)
	svc := metricsService(counted)
	_, err := svc.Metrics(t.Context())
	require.NoError(t, err)
	first := counted.history.Load()
	require.GreaterOrEqual(t, first, int64(70))

	_, err = svc.Metrics(t.Context())
	require.NoError(t, err)
	require.Equal(t, first, counted.history.Load(), "nothing changed, so no run is read")

	stopFirstLive(t, counted, scripts)
	_, err = svc.Metrics(t.Context())
	require.NoError(t, err)
	require.Equal(t, first+1, counted.history.Load(), "one run changed, one run is read")
}

func seededForBenchmark(b *testing.B, ended int) *sqlite.Store {
	store, err := sqlite.Open(b.Context(), b.TempDir()+"/engine.db")
	require.NoError(b, err)
	b.Cleanup(func() { _ = store.Close() })
	for n := 1; n <= ended; n++ {
		s := &scriptedRun{steps: []step{startStep(n, n%40), initStep(n%40 + 1), openStep(n, 0, n%40+2), decideStep(n, 0, n%40+5), openStep(n, 1, n%40+6), decideStep(n, 1, n%40+9), stopStep(n%40 + 30)}}
		for !s.done() {
			s.advance(b, store)
		}
	}
	for n := ended + 1; n <= ended+3; n++ {
		s := &scriptedRun{steps: []step{startStep(n, 1), initStep(2), openStep(n, 0, 3)}}
		for !s.done() {
			s.advance(b, store)
		}
	}
	return store
}

func BenchmarkMetrics(b *testing.B) {
	for _, ended := range []int{1000, 5000, 10000} {
		b.Run(fmt.Sprintf("%d_runs", ended), func(b *testing.B) {
			store := seededForBenchmark(b, ended)
			b.Run("first_read", func(b *testing.B) {
				for b.Loop() {
					b.StopTimer()
					svc := metricsService(store)
					b.StartTimer()
					_, err := svc.Metrics(b.Context())
					require.NoError(b, err)
				}
			})
			b.Run("next_read_after_one_event", func(b *testing.B) {
				svc := metricsService(store)
				_, err := svc.Metrics(b.Context())
				require.NoError(b, err)
				live := &scriptedRun{steps: []step{startStep(ended+100, 1), initStep(2)}}
				for !live.done() {
					live.advance(b, store)
				}
				n := 0
				for b.Loop() {
					b.StopTimer()
					n++
					next, events, err := live.run.OpenApproval(approvalOf(ended+100, n), metricsEpoch.Add(time.Duration(n)*time.Second))
					require.NoError(b, err)
					require.NoError(b, store.SaveRun(b.Context(), next, events...))
					live.run = next
					b.StartTimer()
					_, err = svc.Metrics(b.Context())
					require.NoError(b, err)
				}
			})
		})
	}
}
