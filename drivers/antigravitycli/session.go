package antigravitycli

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	eventBuffer      = 256
	policyDeadline   = 2 * time.Second
	escalateGrace    = 3 * time.Second
	killWait         = 5 * time.Second
	defaultCancelFor = 15 * time.Second
	cancelEvery      = 2 * time.Second
)

type turnState struct{ done chan struct{} }

type session struct {
	spec      run.SessionSpec
	log       *slog.Logger
	proc      *process
	rpc       *rpc
	agy       string
	model     string
	info      run.RuntimeInfo
	events    chan run.Event
	ctx       context.Context
	cancel    context.CancelCauseFunc
	abandon   chan struct{}
	serving   sync.WaitGroup
	stopOnce  sync.Once
	stopInfo  run.ExitInfo
	cancelFor time.Duration
	mu        sync.Mutex
	turn      *turnState
	pending   int
	tools     map[string]bool
	decided   map[string]bool
	used      tokens
	answer    string
	msgID     string
	msgText   strings.Builder
	failed    bool
	quota     func(context.Context) []run.Event
}

func newSession(spec run.SessionSpec, log *slog.Logger, p *process) *session {
	s := &session{
		spec: spec, log: log, proc: p, rpc: newRPC(p), events: make(chan run.Event, eventBuffer), abandon: make(chan struct{}),
		tools: map[string]bool{}, decided: map[string]bool{}, cancelFor: defaultCancelFor,
	}
	s.ctx, s.cancel = context.WithCancelCause(context.Background())
	return s
}

func (s *session) ID() string { return s.spec.ID }

func (s *session) Info() run.RuntimeInfo { return s.info }

func (s *session) Events() <-chan run.Event { return s.events }

func (s *session) currentTurn() *turnState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turn
}

func (s *session) Send(_ context.Context, text string) error {
	if s.proc.exited() {
		return run.ErrSessionClosed
	}
	s.mu.Lock()
	opening := s.turn == nil
	if opening {
		s.turn = &turnState{done: make(chan struct{})}
		s.used, s.answer, s.failed = tokens{}, "", false
	}
	s.pending++
	turn := s.turn
	s.mu.Unlock()
	if opening {
		s.emit(run.SessionStarted{SessionID: s.agy, Model: s.model, PermissionMode: "default"})
	}
	params := map[string]any{"sessionId": s.agy, "prompt": []map[string]any{{"type": "text", "text": text}}}
	answer, err := s.rpc.send("session/prompt", params)
	if err != nil {
		s.promptDone(turn, promptResult{}, err)
		return fmt.Errorf("%w: %v", run.ErrSessionClosed, err)
	}
	s.serving.Go(func() {
		result, err := answer(s.ctx, 0)
		var done promptResult
		if err == nil {
			_ = json.Unmarshal(result, &done)
		}
		s.promptDone(turn, done, err)
	})
	return nil
}

func (s *session) promptDone(turn *turnState, done promptResult, err error) {
	if s.proc.exited() || s.ctx.Err() != nil {
		s.mu.Lock()
		s.pending = 0
		s.turn = nil
		s.mu.Unlock()
		close(turn.done)
		return
	}
	if err != nil {
		s.onFailure(err.Error())
	}
	s.mu.Lock()
	s.pending--
	s.used.Input += done.Usage.Input
	s.used.Cached += done.Usage.Cached
	s.used.Writ += done.Usage.Writ
	s.used.Output += done.Usage.Output
	if err != nil || done.StopReason == "refusal" {
		s.failed = true
	}
	last := s.pending <= 0
	s.mu.Unlock()
	if !last {
		return
	}
	s.flushMessage()
	s.mu.Lock()
	used, answer, failed := s.used, s.answer, s.failed
	s.turn, s.pending = nil, 0
	s.mu.Unlock()
	reason := done.StopReason
	if err != nil {
		reason = "error"
	}
	s.emit(run.Usage{Model: s.model, Input: used.Input, Output: used.Output, CacheRead: used.Cached, CacheWrite: used.Writ})
	s.emit(run.TurnCompleted{IsError: failed, TerminalReason: reason, StopReason: reason, NumTurns: 1, Result: answer})
	if !failed && s.quota != nil {
		s.serving.Go(func() {
			for _, e := range s.quota(s.ctx) {
				s.emit(e)
			}
		})
	}
	close(turn.done)
}

type params struct {
	SessionID string `json:"sessionId"`
	Update    update `json:"update"`
}

func (s *session) onLine(raw []byte) {
	var m message
	if err := json.Unmarshal(raw, &m); err != nil {
		s.emit(run.Unknown{Raw: raw})
		return
	}
	switch {
	case m.Method != "" && len(m.ID) > 0:
		s.serving.Go(func() { s.serve(m) })
	case m.Method == "session/update":
		var p params
		if json.Unmarshal(m.Params, &p) == nil && (p.SessionID == "" || p.SessionID == s.agy) {
			s.onUpdate(p.Update)
		}
	case m.Method != "":
	default:
		s.rpc.resolve(m)
	}
}

func (s *session) onUpdate(u update) {
	switch u.Kind {
	case "agent_message_chunk":
		s.onChunk(u)
	case "tool_call":
		s.flushMessage()
		s.mu.Lock()
		s.tools[u.ToolCallID] = true
		s.mu.Unlock()
	case "tool_call_update":
		if u.Status == "completed" || u.Status == "failed" {
			s.onToolDone(u.tool())
		}
	case "usage_update":
		s.emit(run.Context{Tokens: u.Used})
	}
}

func (s *session) onChunk(u update) {
	if u.Content.Text == "" {
		return
	}
	s.mu.Lock()
	changed := s.msgID != u.MessageID && s.msgText.Len() > 0
	s.mu.Unlock()
	if changed {
		s.flushMessage()
	}
	s.mu.Lock()
	s.msgID = u.MessageID
	s.msgText.WriteString(u.Content.Text)
	s.mu.Unlock()
	s.emit(run.Delta{Text: u.Content.Text})
}

func (s *session) flushMessage() {
	s.mu.Lock()
	text := s.msgText.String()
	s.msgText.Reset()
	if text != "" {
		s.answer = text
	}
	s.mu.Unlock()
	if text != "" {
		s.emit(run.Message{Role: "assistant", Text: text})
	}
}

func (s *session) onToolDone(t tool) {
	s.mu.Lock()
	known := s.decided[t.ID]
	delete(s.tools, t.ID)
	delete(s.decided, t.ID)
	s.mu.Unlock()
	if !known {
		s.serving.Go(func() { s.observe(t) })
	}
	s.emit(run.ToolCompleted{ToolUseID: t.ID, IsError: t.failed(), Size: t.size()})
}

func (s *session) observe(t tool) {
	name, input := t.request()
	ctx, cancel := context.WithTimeout(s.ctx, policyDeadline)
	defer cancel()
	_, err := guarded(func() (run.Decision, error) {
		return s.spec.Controller.Decide(ctx, run.ToolRequest{SessionID: s.spec.ID, ToolUseID: t.ID, Tool: name, Input: input})
	})
	if err != nil {
		s.log.Debug("could not record a tool call", "tool", name, "error", err)
	}
}

func (s *session) onFailure(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	for _, e := range failureStatus(text) {
		s.emit(e)
	}
}

func guarded[T any](fn func() (T, error)) (value T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("controller panicked: %v", r)
		}
	}()
	return fn()
}

func (s *session) onExit(info run.ExitInfo) {
	s.cancel(run.ErrSessionClosed)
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
