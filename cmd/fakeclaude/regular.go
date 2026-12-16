package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
)

func parseRegular(command string) (mode, tool string, input map[string]any) {
	mode, rest, _ := strings.Cut(command, " ")
	tool, raw, _ := strings.Cut(rest, " ")
	if tool == "" {
		return "", "", nil
	}
	input = map[string]any{}
	_ = json.Unmarshal([]byte(raw), &input)
	return mode, tool, input
}

func appendedPrompt() string {
	path := argAfter("--append-system-prompt-file")
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "unreadable: " + err.Error()
	}
	return string(raw)
}

func (f *fake) regularTurn(text string) {
	f.init()
	f.recordArgs()
	raw, _ := json.Marshal(os.Args[1:])
	args := string(raw)
	mode, tool, input := parseRegular(f.command)
	if tool == "" {
		if prompt := appendedPrompt(); prompt != "" {
			f.text("appended: " + prompt)
		}
		f.text("echo: " + text)
		f.result("echo: "+text, false, "completed")
		return
	}
	f.requests++
	f.toolID = fmt.Sprintf("toolu_reg_%d_%d", os.Getpid(), f.requests)
	hook := f.ask(map[string]any{"subtype": "hook_callback", "callback_id": "policy", "tool_use_id": f.toolID, "input": map[string]any{"hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": input}})
	out, _ := hook["hookSpecificOutput"].(map[string]any)
	decision, _ := out["permissionDecision"].(string)
	reason, _ := out["permissionDecisionReason"].(string)
	if decision == "deny" {
		f.text("blocked by policy: " + reason)
		f.result("blocked", false, "completed")
		return
	}
	if mode == "ask" {
		body := f.ask(map[string]any{"subtype": "can_use_tool", "tool_name": tool, "tool_use_id": f.toolID, "input": input})
		if body["behavior"] != "allow" {
			message, _ := body["message"].(string)
			f.text("the owner said no: " + message)
			f.result("refused", false, "completed")
			return
		}
	}
	f.send(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": f.toolID, "name": tool, "input": input}}}})
	f.send(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": f.toolID, "content": "done", "is_error": false}}}})
	f.text(fmt.Sprintf("ran %s; hook decision: %q; settings loaded: %t; args: %s", tool, decision, !strings.Contains(args, "--setting-sources"), args))
	f.result("ran", false, "completed")
}
