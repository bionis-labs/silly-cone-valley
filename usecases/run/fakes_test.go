package run_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type fakeSession struct {
	id              string
	spec            run.SessionSpec
	events          chan run.Event
	info            run.RuntimeInfo
	mu              sync.Mutex
	sent            []string
	sendErr         error
	stopped         []time.Duration
	exit            run.ExitInfo
	once            sync.Once
	cancels         []context.CancelCauseFunc
	cut             run.InterruptResult
	cutErr          error
	cuts            int
	cutGate         chan struct{}
	stopGate        chan struct{}
	backgroundStops []string
}

func newFakeSession(spec run.SessionSpec) *fakeSession {
	return &fakeSession{id: spec.ID, spec: spec, cut: run.InterruptResult{Cancelled: true}, events: make(chan run.Event, 256), info: run.RuntimeInfo{Version: "2.1.332", FailClosed: true}}
}

func (s *fakeSession) ID() string { return s.id }

func (s *fakeSession) Info() run.RuntimeInfo { return s.info }

func (s *fakeSession) Events() <-chan run.Event { return s.events }

func (s *fakeSession) Send(_ context.Context, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sendErr != nil {
		return s.sendErr
	}
	s.sent = append(s.sent, text)
	return nil
}

func (s *fakeSession) Interrupt(context.Context) (run.InterruptResult, error) {
	s.mu.Lock()
	s.cuts++
	gate := s.cutGate
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cut, s.cutErr
}

func (s *fakeSession) Stop(_ context.Context, grace time.Duration) (run.ExitInfo, error) {
	s.mu.Lock()
	s.stopped = append(s.stopped, grace)
	gate := s.stopGate
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}
	s.closeRequests()
	s.once.Do(func() {
		s.events <- run.Exited{Code: s.exit.Code}
		close(s.events)
	})
	return s.exit, nil
}

func (s *fakeSession) requestContext(parent context.Context) context.Context {
	ctx, cancel := context.WithCancelCause(parent)
	s.mu.Lock()
	s.cancels = append(s.cancels, cancel)
	s.mu.Unlock()
	return ctx
}

func (s *fakeSession) closeRequests() {
	s.mu.Lock()
	cancels := s.cancels
	s.mu.Unlock()
	for _, cancel := range cancels {
		cancel(run.ErrSessionClosed)
	}
}

func (s *fakeSession) emit(events ...run.Event) {
	for _, e := range events {
		s.events <- e
	}
}

func (s *fakeSession) crash(code int) {
	s.closeRequests()
	s.once.Do(func() {
		s.events <- run.Exited{Code: code}
		close(s.events)
	})
}

func (s *fakeSession) sentTexts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.sent...)
}

func (s *fakeSession) interrupts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cuts
}

func (s *fakeSession) stopCalls() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.stopped...)
}

type fakeRuntime struct {
	mu         sync.Mutex
	sessions   []*fakeSession
	startErr   error
	swept      []string
	sendErr    error
	startGate  chan struct{}
	afterStart func()
	calls      []string
	compacted  []run.CompactSpec
	compactErr error

	compactStarted chan struct{}
	compactRelease chan struct{}
}

func (r *fakeRuntime) Probe(context.Context) (run.RuntimeInfo, error) {
	return run.RuntimeInfo{Version: "2.1.332", FailClosed: true}, nil
}

func (r *fakeRuntime) Start(_ context.Context, spec run.SessionSpec) (run.Session, error) {
	r.mu.Lock()
	gate, after := r.startGate, r.afterStart
	r.calls = append(r.calls, "start")
	r.mu.Unlock()
	if gate != nil {
		<-gate
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.startErr != nil {
		return nil, r.startErr
	}
	s := newFakeSession(spec)
	s.sendErr = r.sendErr
	r.sessions = append(r.sessions, s)
	if after != nil {
		after()
	}
	return s, nil
}

func (r *fakeRuntime) Compact(ctx context.Context, spec run.CompactSpec) (run.CompactResult, error) {
	r.mu.Lock()
	r.compacted = append(r.compacted, spec)
	started, release := r.compactStarted, r.compactRelease
	r.mu.Unlock()
	if started != nil {
		close(started)
		select {
		case <-ctx.Done():
			return run.CompactResult{}, context.Cause(ctx)
		case <-release:
		}
	}
	return run.CompactResult{Before: 60000, After: 4000}, r.compactErr
}

func (r *fakeRuntime) Sweep(_ context.Context, dir, _ string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.swept = append(r.swept, dir)
	r.calls = append(r.calls, "sweep")
	return 0, nil
}

func (r *fakeRuntime) last() *fakeSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[len(r.sessions)-1]
}

type fakeWorkspaces struct {
	mu          sync.Mutex
	created     []string
	failure     error
	resolveErr  error
	guidance    []domain.GuidanceFile
	guidanceErr error
	asked       []string
}

func (w *fakeWorkspaces) Guidance(_ context.Context, dir string) ([]domain.GuidanceFile, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = append(w.asked, dir)
	return w.guidance, w.guidanceErr
}

func (w *fakeWorkspaces) guidanceAsked() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.asked...)
}

func (w *fakeWorkspaces) Create(_ context.Context, name string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failure != nil {
		return "", w.failure
	}
	w.created = append(w.created, name)
	return "/data/ws/" + name, nil
}

func (w *fakeWorkspaces) Locate(_ context.Context, name string) (string, error) {
	return "/data/ws/" + name, nil
}

func (w *fakeWorkspaces) Resolve(_ context.Context, root, path string) (string, error) {
	if w.resolveErr != nil {
		return "", w.resolveErr
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Join(root, path), nil
}

type manualEnv struct {
	mu     sync.Mutex
	now    time.Time
	nextID int
	timers []chan time.Time
	waits  []time.Duration
	step   time.Duration
}

func newManualEnv() *manualEnv {
	return &manualEnv{now: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC), step: time.Second}
}

func (e *manualEnv) Now() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(e.step)
	return e.now
}

func (e *manualEnv) freeze() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.step = 0
}

func (e *manualEnv) After(d time.Duration) <-chan time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	timer := make(chan time.Time, 1)
	e.timers = append(e.timers, timer)
	e.waits = append(e.waits, d)
	return timer
}

func (e *manualEnv) timerCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.timers)
}

func (e *manualEnv) fire(n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.timers[n] <- e.now
}

func (e *manualEnv) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextID++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.nextID)
}

func (e *manualEnv) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

func (e *manualEnv) at() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}
