package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ask struct {
	tool  string
	input map[string]any
}

func siblingFolder() string {
	exe, err := os.Executable()
	if err != nil {
		return os.TempDir()
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	folder := filepath.Join(filepath.Dir(exe), "..", "sibling")
	_ = os.MkdirAll(folder, 0o755)
	return filepath.Clean(folder)
}

func asks() []ask {
	folder := siblingFolder()
	for _, name := range []string{"notes.txt", "todo.txt"} {
		_ = os.WriteFile(filepath.Join(folder, name), []byte(name), 0o644)
	}
	return []ask{
		{"Read", map[string]any{"file_path": filepath.Join(folder, "notes.txt")}},
		{"Grep", map[string]any{"pattern": "todo", "path": folder}},
		{"Write", map[string]any{"file_path": filepath.Join(folder, "out.txt"), "content": "x"}},
		{"Bash", map[string]any{"command": "rm -rf build"}},
		{"Bash", map[string]any{"command": "git push origin main"}},
	}
}

func (f *fake) askAll(requests []map[string]any) []map[string]any {
	ids := make(map[string]int, len(requests))
	for i, request := range requests {
		f.requests++
		id := fmt.Sprintf("fake_%d", f.requests)
		ids[id] = i
		f.send(map[string]any{"type": "control_request", "request_id": id, "request": request})
	}
	bodies := make([]map[string]any, len(requests))
	for len(ids) > 0 {
		msg, open := <-f.in
		if !open {
			os.Exit(0)
		}
		if msg["type"] != "control_response" {
			f.later = append(f.later, msg)
			continue
		}
		resp, _ := msg["response"].(map[string]any)
		id, _ := resp["request_id"].(string)
		i, known := ids[id]
		if !known {
			continue
		}
		bodies[i], _ = resp["response"].(map[string]any)
		delete(ids, id)
	}
	return bodies
}

func (f *fake) askTurn() {
	f.init()
	asked := asks()
	uses := make([]string, len(asked))
	var hooks []map[string]any
	for i, ask := range asked {
		f.requests++
		uses[i] = fmt.Sprintf("toolu_ask_%d_%d", os.Getpid(), f.requests)
		hooks = append(hooks, map[string]any{"subtype": "hook_callback", "callback_id": "policy", "tool_use_id": uses[i], "input": map[string]any{"hook_event_name": "PreToolUse", "tool_name": ask.tool, "tool_input": ask.input}})
	}
	var cards []map[string]any
	var carded []int
	for i, body := range f.askAll(hooks) {
		out, _ := body["hookSpecificOutput"].(map[string]any)
		if decision, _ := out["permissionDecision"].(string); decision != "deny" {
			cards = append(cards, map[string]any{"subtype": "can_use_tool", "tool_name": asked[i].tool, "tool_use_id": uses[i], "input": asked[i].input})
			carded = append(carded, i)
		}
	}
	var told []string
	for n, body := range f.askAll(cards) {
		verdict := "refused"
		if body["behavior"] == "allow" {
			verdict = "allowed"
		}
		told = append(told, asked[carded[n]].tool+" "+verdict)
	}
	f.text("answers: " + strings.Join(told, ", "))
	f.result("asked", false, "completed")
}
