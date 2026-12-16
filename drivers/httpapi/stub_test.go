package httpapi_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"
	"uuid"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type stubSession struct {
	id         string
	events     chan run.Event
	once       sync.Once
	controller run.Controller
}

func (s *stubSession) ID() string { return s.id }
func (s *stubSession) Info() run.RuntimeInfo {
	return run.RuntimeInfo{Version: "stub", FailClosed: true}
}
func (s *stubSession) Send(context.Context, string) error { return nil }
func (s *stubSession) Interrupt(context.Context) (run.InterruptResult, error) {
	return run.InterruptResult{Cancelled: true}, nil
}
func (s *stubSession) Events() <-chan run.Event { return s.events }

func (s *stubSession) Stop(context.Context, time.Duration) (run.ExitInfo, error) {
	s.once.Do(func() {
		s.events <- run.Exited{}
		close(s.events)
	})
	return run.ExitInfo{}, nil
}

type stubRuntime struct {
	mu       sync.Mutex
	sessions []*stubSession
	startErr error
}

func (r *stubRuntime) Probe(context.Context) (run.RuntimeInfo, error) {
	return run.RuntimeInfo{Version: "stub", FailClosed: true}, nil
}

func (r *stubRuntime) Start(_ context.Context, spec run.SessionSpec) (run.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.startErr != nil {
		return nil, r.startErr
	}
	s := &stubSession{id: spec.ID, events: make(chan run.Event, 64), controller: spec.Controller}
	r.sessions = append(r.sessions, s)
	return s, nil
}

func (r *stubRuntime) Compact(context.Context, run.CompactSpec) (run.CompactResult, error) {
	return run.CompactResult{}, nil
}

func (r *stubRuntime) Sweep(context.Context, string, string) (int, error) { return 0, nil }

func (r *stubRuntime) last() *stubSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[len(r.sessions)-1]
}

func (r *stubRuntime) stopAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.sessions {
		_, _ = s.Stop(context.Background(), 0)
	}
}

type chatRuns struct {
	*run.Service
	workspaces stubWorkspaces
}

func (o chatRuns) Start(ctx context.Context, in run.StartInput) (run.RunView, error) {
	id := uuid.New().String()
	dir, err := o.workspaces.Create(ctx, id)
	if err != nil {
		return run.RunView{}, err
	}
	return o.StartIn(ctx, run.StartInRequest{
		Owner: true, RunID: id, PersonaID: in.PersonaID, Workspace: dir, Prompt: in.Prompt, Expect: in.Expect,
		Task: run.TaskRun{Model: in.Model, Autocompact: in.Autocompact, Regular: true},
	})
}

type stubWorkspaces struct{ root string }

func (w stubWorkspaces) Create(_ context.Context, name string) (string, error) {
	dir := filepath.Join(w.root, name)
	return dir, os.MkdirAll(dir, 0o700)
}

func (w stubWorkspaces) Locate(_ context.Context, name string) (string, error) {
	return filepath.Join(w.root, name), nil
}

func (stubWorkspaces) Guidance(context.Context, string) ([]domain.GuidanceFile, error) {
	return nil, nil
}

func (stubWorkspaces) Resolve(_ context.Context, root, path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Join(root, path), nil
}

type stubDisk struct{}

func (stubDisk) Inspect(context.Context, string) (footprint.Stat, error) {
	return footprint.Stat{Exists: true, Bytes: 2048, LastWrite: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)}, nil
}

type stubEnv struct{}

func (stubEnv) Now() time.Time                         { return time.Now() }
func (stubEnv) After(d time.Duration) <-chan time.Time { return time.After(d) }
func (stubEnv) NewID() string                          { return uuid.New().String() }
