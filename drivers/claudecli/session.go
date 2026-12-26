package claudecli

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	eventBuffer           = 256
	defaultInitWait       = 30 * time.Second
	interruptAck          = 20 * time.Second
	defaultCancelDeadline = 15 * time.Second
	escalateGrace         = 3 * time.Second
	killWait              = 5 * time.Second
)

type turn struct {
	init     chan struct{}
	done     chan struct{}
	initOnce sync.Once
}

func newTurn() *turn { return &turn{init: make(chan struct{}), done: make(chan struct{})} }

type session struct {
	spec           run.SessionSpec
	log            *slog.Logger
	proc           *process
	ctl            *control
	claims         *claims
	claim          *claim
	events         chan run.Event
	ctx            context.Context
	cancel         context.CancelCauseFunc
	abandon        chan struct{}
	serving        sync.WaitGroup
	requests       sync.Map
	mu             sync.Mutex
	turn           *turn
	inflight       int
	unread         unread
	stopOnce       sync.Once
	stopInfo       run.ExitInfo
	initWait       time.Duration
	cancelDeadline time.Duration
	policyWait     time.Duration
	sweepGrace     time.Duration
	maxLineBytes   int
	info           run.RuntimeInfo
	resetsAt       time.Time
	window         string
	utilization    float64
	noUtilization  bool
	promptFile     string
}

func newSession(spec run.SessionSpec, log *slog.Logger, p *process, claims *claims, mine *claim) *session {
	s := &session{spec: spec, log: log, proc: p, ctl: &control{p: p}, claims: claims, claim: mine, events: make(chan run.Event, eventBuffer), abandon: make(chan struct{})}
	s.ctx, s.cancel = context.WithCancelCause(context.Background())
	return s
}

func (s *session) ID() string { return s.spec.ID }

func (s *session) Info() run.RuntimeInfo { return s.info }

func (s *session) Events() <-chan run.Event { return s.events }

func (s *session) currentTurn() *turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turn
}

func (s *session) Send(_ context.Context, text string) error {
	if s.proc.exited() {
		return run.ErrSessionClosed
	}
	s.mu.Lock()
	during := s.inflight > 0
	if !during {
		s.turn = newTurn()
	} else if s.spec.YieldsToMessages {
		s.unread = unreadSent
	}
	s.inflight++
	s.mu.Unlock()
	msg := map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}}
	if err := s.proc.writeLine(msg); err != nil {
		s.finishTurn(nil)
		return fmt.Errorf("%w: %v", run.ErrSessionClosed, err)
	}
	if during && s.spec.YieldsToMessages {
		s.freeForeground()
	}
	return nil
}

func (s *session) markInit() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn == nil {
		s.turn, s.inflight = newTurn(), 1
	}
	t := s.turn
	t.initOnce.Do(func() { close(t.init) })
}

func (s *session) finishTurn(queued *int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn == nil {
		return
	}
	close(s.turn.done)
	s.turn, s.unread = nil, unreadNone
	if queued != nil {
		s.inflight = *queued
	} else {
		s.inflight--
	}
	if s.inflight > 0 {
		s.turn = newTurn()
	} else {
		s.inflight = 0
	}
}

func (s *session) onLine(raw []byte) {
	var l line
	if err := json.Unmarshal(raw, &l); err != nil {
		s.emit(run.Unknown{Raw: raw})
		return
	}
	switch l.Type {
	case "control_response":
		s.ctl.resolve(l)
		return
	case "control_request":
		s.serving.Go(func() { s.serve(l) })
		return
	case "control_cancel_request":
		s.cancelRequest(l.RequestID)
		return
	case "system":
		switch l.Subtype {
		case "init":
			s.markInit()
		case "task_started":
			s.foregroundStarted(raw)
		}
	case "user", "assistant":
		s.noteRead(l)
	case "result":
		s.finishTurn(queuedTurns(raw))
	}
	for _, e := range translate(l, raw) {
		e = s.withSetupNote(s.rememberReset(e))
		s.emit(e)
		s.validateInit(e)
	}
}

func (s *session) rememberReset(e run.Event) run.Event {
	status, ok := e.(run.Status)
	if !ok {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case !status.ResetsAt.IsZero() && status.Kind != run.StatusWindow:
		s.resetsAt, s.window, s.utilization, s.noUtilization = status.ResetsAt, status.Window, status.Utilization, status.NoUtilization
	case status.Kind == run.StatusUsageLimit:
		status.ResetsAt, status.Window, status.Utilization, status.NoUtilization = s.resetsAt, s.window, s.utilization, s.noUtilization
	}
	if status.Kind == run.StatusUsageLimit && !status.ResetsAt.IsZero() && !status.ResetsAt.After(time.Now()) {
		status.Kind = run.StatusRateLimited
	}
	return status
}

func queuedTurns(raw []byte) *int {
	var r resultLine
	if json.Unmarshal(raw, &r) != nil {
		return nil
	}
	return r.QueuedTurns
}

func (s *session) withSetupNote(e run.Event) run.Event {
	started, ok := e.(run.SessionStarted)
	if !ok || !s.spec.Regular || s.spec.OwnSetup || started.PermissionMode == plainPermissionMode {
		return e
	}
	started.Note = fmt.Sprintf("Claude Code started this run in the %q permission mode instead of auto mode, so it may ask you before it uses a tool.", started.PermissionMode)
	return started
}

func (s *session) validateInit(e run.Event) {
	started, ok := e.(run.SessionStarted)
	if !ok {
		return
	}
	var problems []string
	if !s.spec.Regular {
		if started.PermissionMode != "default" {
			problems = append(problems, fmt.Sprintf("permission mode is %q", started.PermissionMode))
		}
		builtin, foreign := splitTools(started.Tools, s.spec.MCPConfig != "")
		if !sameSet(builtin, s.spec.Tools) {
			problems = append(problems, fmt.Sprintf("tools are %v, requested %v", builtin, s.spec.Tools))
		}
		if len(foreign) > 0 {
			problems = append(problems, fmt.Sprintf("tools from servers this run was not given: %v", foreign))
		}
	}
	if len(problems) > 0 {
		s.emit(run.Status{Kind: run.StatusInitMismatch, Detail: fmt.Sprint(problems)})
		s.serving.Go(func() { s.escalate() })
	}
}

func splitTools(announced []string, gateway bool) (builtin, foreign []string) {
	for _, tool := range announced {
		switch {
		case tool == "Task":
			builtin = append(builtin, domain.ToolAgent)
		case !strings.HasPrefix(tool, "mcp__"):
			builtin = append(builtin, tool)
		case gateway && strings.HasPrefix(tool, domain.GatewayToolPrefix):
		default:
			foreign = append(foreign, tool)
		}
	}
	return builtin, foreign
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func (s *session) onOversize() {
	s.emit(run.Status{Kind: run.StatusOversize, Detail: fmt.Sprintf("a stream line exceeded %d bytes and was dropped, the turn is being interrupted", s.maxLineBytes)})
	s.serving.Go(func() { _, _ = s.Interrupt(s.ctx) })
}

func (s *session) onExit(info run.ExitInfo) {
	s.cancel(run.ErrSessionClosed)
	s.claims.release(s.claim)
	removePrompt(s.promptFile)
	s.emit(run.Exited{Code: info.Code, Signal: info.Signal, Err: s.proc.stderr.String()})
	close(s.events)
}

func (s *session) emit(e run.Event) {
	if _, isDelta := e.(run.Delta); isDelta {
		select {
		case s.events <- e:
		default:
		}
		return
	}
	select {
	case s.events <- e:
	case <-s.abandon:
	}
}
