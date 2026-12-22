package domain

import (
	"encoding/json/v2"
	"maps"
	"strconv"
	"strings"
)

type BreakerKind string

const (
	BreakerToolLoop    BreakerKind = "tool_loop"
	BreakerToolFailure BreakerKind = "tool_failure"
	BreakerBlind       BreakerKind = "history_unreadable"
)

type BreakerAction string

const (
	BreakerNone   BreakerAction = ""
	BreakerSteer  BreakerAction = "steer"
	BreakerStop   BreakerAction = "stop"
	BreakerFreeze BreakerAction = "freeze"
)

const (
	LoopSteerAfter       = 5
	LoopStopAfter        = 8
	ReadOnlyLoopFactor   = 3
	SameFailureStopAfter = 5
	AnyFailureStopAfter  = 10
)

var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

func numberWord(n int) string {
	if n >= 0 && n < len(numberWords) {
		return numberWords[n]
	}
	return strconv.Itoa(n)
}

type BreakerTrip struct {
	Breaker BreakerKind
	Action  BreakerAction
	Tool    string
	Count   int
	Detail  string
}

func (t BreakerTrip) Tripped() bool { return t.Action != BreakerNone }

func (t BreakerTrip) SteerText() string {
	return "You have made this exact call " + strconv.Itoa(t.Count) + " times with the same arguments; do not repeat it. Change approach: use the output you already have or try something different, and if you are stuck say plainly what is stopping you."
}

const StopPrefix = "Stopped: "

func StoppedByEngine(blocker string) bool { return strings.HasPrefix(blocker, StopPrefix) }

func AgentBlockReason(reason string) string {
	trimmed := strings.TrimSpace(reason)
	if rest, found := strings.CutPrefix(trimmed, StopPrefix); found {
		return "Blocked: " + rest
	}
	return reason
}

func (t BreakerTrip) StopReason() string {
	return StopPrefix + t.Detail
}

func (t BreakerTrip) RefusalText() string {
	if t.Action == BreakerSteer {
		return t.SteerText()
	}
	return t.StopReason() + ". This run is being stopped."
}

type callKey struct {
	tool  string
	hash  string
	looks bool
}

type pendingCall struct {
	key     callKey
	refused bool
}

type BreakerWatch struct {
	calls    map[callKey]int
	pending  map[string]pendingCall
	failures int
	streak   int
	streakOf callKey
}

func (w BreakerWatch) Fresh() BreakerWatch {
	w.calls, w.failures, w.streak, w.streakOf = nil, 0, 0, callKey{}
	return w
}

func (w BreakerWatch) Observe(e Event) (BreakerWatch, BreakerTrip) {
	switch e := e.(type) {
	case ToolRequested:
		return w.requested(e)
	case ToolCompleted:
		return w.completed(e)
	}
	return w, BreakerTrip{}
}

func (w BreakerWatch) expect(id string, call pendingCall) BreakerWatch {
	// shortcut: the pending calls and the counts are cloned on every event, fine to a few thousand entries in one run, switch to a persistent map past that
	w.pending = maps.Clone(w.pending)
	if w.pending == nil {
		w.pending = map[string]pendingCall{}
	}
	w.pending[id] = call
	return w
}

func (w BreakerWatch) requested(e ToolRequested) (BreakerWatch, BreakerTrip) {
	key := callKey{tool: e.Tool, hash: loopHash(e), looks: looksInChrome(e.Tool, e.Input)}
	if e.Verdict == VerdictDeny {
		return w.expect(e.ToolUseID, pendingCall{key: key}), BreakerTrip{}
	}
	if strings.HasPrefix(e.Tool, GatewayToolPrefix) {
		return w.expect(e.ToolUseID, pendingCall{key: key}), BreakerTrip{}
	}
	w.calls = maps.Clone(w.calls)
	switch {
	case changesWorkspace(e.Tool):
		maps.DeleteFunc(w.calls, func(k callKey, _ int) bool { return !changesWorkspace(k.tool) })
	case isChromeTool(e.Tool) && !key.looks:
		maps.DeleteFunc(w.calls, func(k callKey, _ int) bool { return k.looks })
	}
	if w.calls == nil {
		w.calls = map[callKey]int{}
	}
	w.calls[key]++
	count := w.calls[key]
	steerAt, stopAt := loopLimits(e.Tool)
	trip := BreakerTrip{Breaker: BreakerToolLoop, Tool: e.Tool, Count: count, Detail: "repeated the same call " + strconv.Itoa(count) + " times"}
	switch {
	case count >= stopAt:
		trip.Action = BreakerStop
	case count >= steerAt:
		trip.Action = BreakerSteer
	}
	return w.expect(e.ToolUseID, pendingCall{key: key, refused: trip.Tripped()}), trip
}

func (w BreakerWatch) completed(e ToolCompleted) (BreakerWatch, BreakerTrip) {
	call, known := w.pending[e.ToolUseID]
	if known {
		w.pending = maps.Clone(w.pending)
		delete(w.pending, e.ToolUseID)
	}
	if call.refused {
		return w, BreakerTrip{}
	}
	if !e.IsError {
		w.failures, w.streak, w.streakOf = 0, 0, callKey{}
		return w, BreakerTrip{}
	}
	w.failures++
	if known && w.streak > 0 && w.streakOf == call.key {
		w.streak++
	} else {
		w.streak, w.streakOf = 1, call.key
	}
	switch {
	case w.streak >= SameFailureStopAfter:
		return w, BreakerTrip{Breaker: BreakerToolFailure, Action: BreakerStop, Count: w.streak, Detail: strconv.Itoa(w.streak) + " identical tool calls failed or were refused in a row"}
	case w.failures >= AnyFailureStopAfter:
		return w, BreakerTrip{Breaker: BreakerToolFailure, Action: BreakerStop, Count: w.failures, Detail: strconv.Itoa(w.failures) + " tool calls failed or were refused in a row"}
	}
	return w, BreakerTrip{}
}

func loopHash(e ToolRequested) string {
	if e.Tool != ToolBash {
		return e.InputHash
	}
	var fields map[string]any
	if json.Unmarshal([]byte(e.Input), &fields) != nil {
		return e.InputHash
	}
	command, ok := fields["command"].(string)
	if !ok {
		return e.InputHash
	}
	return hashOf([]byte(strings.TrimSpace(command)))
}

func changesWorkspace(tool string) bool { return tool == ToolEdit || tool == ToolWrite }

func loopLimits(tool string) (steerAt, stopAt int) {
	if tool == ToolRead || tool == ToolGrep || tool == ToolGlob || isChromeTool(tool) {
		return LoopSteerAfter * ReadOnlyLoopFactor, LoopStopAfter * ReadOnlyLoopFactor
	}
	return LoopSteerAfter, LoopStopAfter
}
