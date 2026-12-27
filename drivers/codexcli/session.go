package codexcli

import (
	"context"
	"encoding/json/jsontext"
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
	requestWait      = 30 * time.Second
	interruptAck     = 20 * time.Second
	escalateGrace    = 3 * time.Second
	killWait         = 5 * time.Second
	defaultInitWait  = 30 * time.Second
	defaultCancelFor = 15 * time.Second
)

type turnState struct {
	id        string
	started   chan struct{}
	done      chan struct{}
	startOnce sync.Once
}

func newTurnState() *turnState {
	return &turnState{started: make(chan struct{}), done: make(chan struct{})}
}

type session struct {
	spec       run.SessionSpec
	log        *slog.Logger
	proc       *process
	rpc        *rpc
	thread     string
	model      string
	info       run.RuntimeInfo
	events     chan run.Event
	ctx        context.Context
	cancel     context.CancelCauseFunc
	abandon    chan struct{}
	serving    sync.WaitGroup
	stopOnce   sync.Once
	stopInfo   run.ExitInfo
	initWait   time.Duration
	cancelFor  time.Duration
	mu         sync.Mutex
	turn       *turnState
	queue      []string
	items      map[string]item
	decided    map[string]bool
	asked      map[string][]string
	last       tokens
	answer     string
	cancelling bool
}

func newSession(spec run.SessionSpec, log *slog.Logger, p *process) *session {
	s := &session{
		spec: spec, log: log, proc: p, rpc: newRPC(p), events: make(chan run.Event, eventBuffer), abandon: make(chan struct{}),
		items: map[string]item{}, decided: map[string]bool{}, asked: map[string][]string{}, initWait: defaultInitWait, cancelFor: defaultCancelFor,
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

func (s *session) Send(ctx context.Context, text string) error {
	if s.proc.exited() {
		return run.ErrSessionClosed
	}
	s.mu.Lock()
	switch {
	case s.turn == nil:
		s.turn = newTurnState()
		s.mu.Unlock()
		return s.begin(ctx, text)
	case s.turn.id == "":
		s.queue = append(s.queue, text)
		s.mu.Unlock()
		return nil
	}
	id := s.turn.id
	s.mu.Unlock()
	_, err := s.rpc.request(ctx, "turn/steer", map[string]any{"threadId": s.thread, "expectedTurnId": id, "input": inputOf(text)}, requestWait)
	if err != nil {
		s.mu.Lock()
		s.queue = append(s.queue, text)
		s.mu.Unlock()
	}
	return nil
}

func inputOf(text string) []map[string]any {
	return []map[string]any{{"type": "text", "text": text}}
}

func (s *session) begin(ctx context.Context, text string) error {
	params := map[string]any{"threadId": s.thread, "input": inputOf(text)}
	result, err := s.rpc.request(ctx, "turn/start", params, requestWait)
	if err != nil {
		s.mu.Lock()
		s.turn = nil
		s.mu.Unlock()
		if s.proc.exited() {
			return run.ErrSessionClosed
		}
		return fmt.Errorf("%w: %v", run.ErrSessionClosed, err)
	}
	var started struct {
		Turn turnInfo `json:"turn"`
	}
	if json.Unmarshal(result, &started) == nil {
		s.adopt(started.Turn.ID)
	}
	return nil
}

func (s *session) adopt(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn == nil {
		s.turn = newTurnState()
	}
	if s.turn.id == "" {
		s.turn.id = id
	}
	s.turn.startOnce.Do(func() { close(s.turn.started) })
}

type params struct {
	ThreadID string         `json:"threadId"`
	Turn     turnInfo       `json:"turn"`
	Item     item           `json:"item"`
	Delta    string         `json:"delta"`
	Message  string         `json:"message"`
	Error    jsontext.Value `json:"error"`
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
	case m.Method != "":
		s.onNotification(m)
	default:
		s.rpc.resolve(m)
	}
}

func (s *session) onNotification(m message) {
	var p params
	if json.Unmarshal(m.Params, &p) != nil {
		return
	}
	if p.ThreadID != "" && p.ThreadID != s.thread {
		return
	}
	switch m.Method {
	case "turn/started":
		s.adopt(p.Turn.ID)
		s.emit(run.SessionStarted{SessionID: s.thread, Model: s.model, PermissionMode: "default"})
	case "item/agentMessage/delta":
		s.emit(run.Delta{Text: p.Delta})
	case "item/started":
		if p.Item.isTool() {
			s.mu.Lock()
			s.items[p.Item.ID] = p.Item
			s.mu.Unlock()
		}
	case "item/completed":
		s.onItem(p.Item)
	case "thread/tokenUsage/updated":
		var u usageParams
		if json.Unmarshal(m.Params, &u) == nil {
			s.onUsage(u.TokenUsage.Last)
		}
	case "account/rateLimits/updated":
		for _, e := range limitStatus(m.Params) {
			s.emit(e)
		}
	case "error":
		s.onFailure(errorInfo(p.Error), errorText(p.Error), p.Message)
	case "turn/completed":
		s.onTurnCompleted(p.Turn)
	}
}

func (s *session) onUsage(last tokens) {
	s.mu.Lock()
	s.last.Input += last.Input
	s.last.Cached += last.Cached
	s.last.CacheWrit += last.CacheWrit
	s.last.Output += last.Output
	s.mu.Unlock()
	s.emit(run.Context{Tokens: last.Input})
}

func (s *session) onItem(it item) {
	switch {
	case it.Type == "agentMessage" && it.Text != "":
		s.emit(run.Message{Role: "assistant", Text: it.Text})
		if it.Phase == "final_answer" || it.Phase == "" {
			s.mu.Lock()
			s.answer = it.Text
			s.mu.Unlock()
		}
	case it.isTool():
		s.mu.Lock()
		id := s.askedAs(it)
		known := s.decided[id]
		delete(s.items, it.ID)
		delete(s.decided, id)
		s.mu.Unlock()
		if !known {
			s.serving.Go(func() { s.observe(it) })
		}
		s.emit(run.ToolCompleted{ToolUseID: id, IsError: it.failed(), Size: len(it.AggregatedOutput), Output: it.AggregatedOutput})
	}
}

func (s *session) askedAs(it item) string {
	tool, _ := it.request()
	ids := s.asked[tool]
	if it.Type != "mcpToolCall" || len(ids) == 0 {
		return it.ID
	}
	s.asked[tool] = ids[1:]
	return ids[0]
}

func (s *session) observe(it item) {
	tool, input := it.request()
	ctx, cancel := context.WithTimeout(s.ctx, run.PolicyWait)
	defer cancel()
	_, err := guarded(func() (run.Decision, error) {
		return s.spec.Controller.Decide(ctx, run.ToolRequest{SessionID: s.spec.ID, ToolUseID: it.ID, Tool: tool, Input: input})
	})
	if err != nil {
		s.log.Debug("could not record a tool call", "tool", tool, "error", err)
	}
}

func (s *session) onFailure(info string, texts ...string) {
	text := strings.TrimSpace(strings.Join(texts, " "))
	if text == "" {
		return
	}
	for _, e := range failureStatus(text, info) {
		s.emit(e)
	}
}

func (s *session) onTurnCompleted(t turnInfo) {
	s.mu.Lock()
	used, answer := s.last, s.answer
	s.last, s.answer = tokens{}, ""
	turn := s.turn
	queued := s.queue
	s.queue = nil
	s.turn = nil
	s.mu.Unlock()
	failed := t.Status == "failed"
	if failed {
		s.onFailure(errorInfo(t.Error), errorText(t.Error))
	}
	s.emit(run.Usage{Model: s.model, Input: max(used.Input-used.Cached, 0), Output: used.Output, CacheRead: used.Cached, CacheWrite: used.CacheWrit})
	result := answer
	if failed && result == "" {
		result = errorText(t.Error)
	}
	s.emit(run.TurnCompleted{IsError: failed, TerminalReason: t.Status, StopReason: t.Status, NumTurns: 1, Result: result})
	if turn != nil {
		close(turn.done)
	}
	if len(queued) > 0 && !s.proc.exited() {
		s.mu.Lock()
		s.turn = newTurnState()
		s.mu.Unlock()
		text := strings.Join(queued, "\n\n")
		s.serving.Go(func() { _ = s.begin(s.ctx, text) })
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
