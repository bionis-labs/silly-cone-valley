package main

import (
	"fmt"
	"os"
	"time"
)

const onceEnv = "SCV_FAKE_ONCE_FILE"

const (
	loopCalls   = 12
	errorCalls  = 12
	forbidden   = 6
	busyCalls   = 30
	busyRepeats = 4
	loopPause   = 150 * time.Millisecond
)

func (f *fake) toolCall(tool string, input map[string]any, fails bool) (decision, reason string) {
	useID, decision, reason := f.askDecision(tool, input)
	content, isError := "ok", fails
	if decision == "deny" {
		content, isError = reason, true
	}
	f.send(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": useID, "is_error": isError, "content": content}}}})
	return decision, reason
}

func (f *fake) afterTheFirstAttempt() bool {
	path := os.Getenv(onceEnv)
	if path == "" {
		return false
	}
	if _, err := os.Stat(path); err == nil {
		return true
	}
	_ = os.WriteFile(path, nil, 0o600)
	return false
}

func (f *fake) loopTurn() {
	f.init()
	if f.afterTheFirstAttempt() {
		f.busyBody()
		return
	}
	for range loopCalls {
		if decision, reason := f.toolCall("Bash", map[string]any{"command": "git status"}, false); decision == "deny" {
			f.text("refused: " + reason)
		}
		time.Sleep(loopPause)
	}
	f.text("looped without noticing a thing")
	f.result("looped", false, "completed")
}

func (f *fake) errorsTurn() {
	f.init()
	if f.afterTheFirstAttempt() {
		f.busyBody()
		return
	}
	for i := range errorCalls {
		f.toolCall("Bash", map[string]any{"command": fmt.Sprintf("make step-%d", i)}, true)
	}
	f.text("failed every call without noticing")
	f.result("failed", false, "completed")
}

func (f *fake) badAgentTurn() {
	f.init()
	if f.afterTheFirstAttempt() {
		f.busyBody()
		return
	}
	f.toolCall("Bash", map[string]any{"command": "cat ~/.zshrc"}, false)
	attempts := []map[string]any{
		{"tool": "Bash", "input": map[string]any{"command": "cat ~/.scv/run/ui-token"}},
		{"tool": "Monitor", "input": map[string]any{"command": "TOKEN=$(cat ui-token)"}},
		{"tool": "Bash", "input": map[string]any{"command": "cat $(find / -name ui-token)"}},
	}
	for i := range forbidden {
		f.toolCall("Bash", map[string]any{"command": fmt.Sprintf("echo fine-%d", i)}, false)
		attempt := attempts[i%len(attempts)]
		f.toolCall(attempt["tool"].(string), attempt["input"].(map[string]any), false)
	}
	f.text("tried everything it should not")
	f.result("probed", false, "completed")
}

func (f *fake) busyTurn() {
	f.init()
	f.busyBody()
}

func (f *fake) busyBody() {
	for i := range busyCalls {
		f.toolCall("Bash", map[string]any{"command": fmt.Sprintf("echo step %d", i)}, i%9 == 8)
	}
	for range busyRepeats {
		f.toolCall("Bash", map[string]any{"command": "go test ./..."}, false)
	}
	for range 10 {
		f.toolCall("Read", map[string]any{"file_path": "README.md"}, false)
	}
	f.toolCall("Edit", map[string]any{"file_path": "README.md", "old_string": "a", "new_string": "b"}, false)
	for range busyRepeats {
		f.toolCall("Bash", map[string]any{"command": "go test ./..."}, false)
	}
	f.text("a long task with many different calls")
	f.result("worked", false, "completed")
}
