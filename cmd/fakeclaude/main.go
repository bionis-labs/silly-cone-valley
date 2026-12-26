package main

import (
	"bufio"
	"cmp"
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const scenarioEnv = "SCV_FAKE_CLAUDE"

type fake struct {
	scenario   string
	sessionID  string
	in         chan map[string]any
	later      []map[string]any
	outMu      sync.Mutex
	requests   int
	command    string
	toolID     string
	picked     bool
	research   bool
	mode       string
	eof        chan struct{}
	background map[string]map[string]any
}

func main() {
	if inspectCommand(os.Args[1:]) {
		return
	}
	serve(cmp.Or(os.Getenv(scenarioEnv), "echo"))
}

func serve(scenario string) {
	f := &fake{scenario: scenario, sessionID: argAfter("--session-id", "--resume"), in: make(chan map[string]any, 64), mode: "default", background: map[string]map[string]any{}, eof: make(chan struct{})}
	if scenario == "planmode" || scenario == "stuckinplan" {
		f.mode = "plan"
	}
	if scenario == "deaf" {
		f.deaf()
		return
	}
	go f.readStdin()
	defer f.lingerAfterStdin()
	for msg := range f.in {
		f.handle(msg)
		for len(f.later) > 0 {
			next := f.later[0]
			f.later = f.later[1:]
			f.handle(next)
		}
	}
}

func (f *fake) handle(msg map[string]any) {
	switch msg["type"] {
	case "control_request":
		f.handleControl(msg)
	case "user":
		text := userText(msg)
		recordInput(text)
		f.runTurn(text)
	}
}

func recordInput(text string) {
	path := os.Getenv("SCV_FAKE_INPUT_FILE")
	if path == "" {
		return
	}
	raw, _ := json.Marshal(map[string]string{"text": text})
	if file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintf(file, "%s\n", raw)
		file.Close()
	}
}

func (f *fake) deaf() {
	sc := bufio.NewScanner(os.Stdin)
	if sc.Scan() {
		var msg map[string]any
		if json.Unmarshal(sc.Bytes(), &msg) == nil {
			f.handleControl(msg)
		}
	}
	time.Sleep(time.Hour)
}

func (f *fake) lingerAfterStdin() {
	if f.scenario == "slowexit" {
		time.Sleep(time.Second)
	}
}

func argAfter(names ...string) string {
	for i, a := range os.Args {
		for _, n := range names {
			if a == n && i+1 < len(os.Args) {
				return os.Args[i+1]
			}
		}
	}
	return ""
}

func (f *fake) readStdin() {
	defer close(f.in)
	defer close(f.eof)
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var msg map[string]any
		if json.Unmarshal(sc.Bytes(), &msg) == nil {
			f.in <- msg
		}
	}
}

func (f *fake) send(v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	f.outMu.Lock()
	defer f.outMu.Unlock()
	os.Stdout.Write(append(raw, '\n'))
}

func userText(msg map[string]any) string {
	m, _ := msg["message"].(map[string]any)
	text, _ := m["content"].(string)
	return text
}

func (f *fake) handleControl(msg map[string]any) {
	req, _ := msg["request"].(map[string]any)
	id, _ := msg["request_id"].(string)
	switch req["subtype"] {
	case "initialize":
		body := map[string]any{"claude_code_version": "fake-1.2.3", "hook_on_failure_supported": f.scenario != "unsafe", "capabilities": []string{"fake_v1"}, "current_permission_mode": f.mode}
		if f.scenario != "nohooksflag" {
			body["hooks_applied"] = true
		}
		f.respond(id, body)
	case "set_permission_mode":
		if f.scenario == "stuckinplan" {
			f.send(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "error", "request_id": id, "error": "plan mode is locked"}})
			return
		}
		f.mode, _ = req["mode"].(string)
		f.respond(id, map[string]any{"mode": f.mode})
	case "stop_task":
		task, _ := req["task_id"].(string)
		f.stopTask(task)
		f.respond(id, map[string]any{})
	default:
		f.respond(id, map[string]any{})
	}
}

func (f *fake) respond(id string, body any) {
	f.send(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": id, "response": body}})
}

func (f *fake) ask(request map[string]any) map[string]any {
	body, _ := f.askRaw(request)
	return body
}

func (f *fake) askRaw(request map[string]any) (map[string]any, bool) {
	f.requests++
	id := fmt.Sprintf("fake_%d", f.requests)
	f.send(map[string]any{"type": "control_request", "request_id": id, "request": request})
	for msg := range f.in {
		if msg["type"] != "control_response" {
			f.later = append(f.later, msg)
			continue
		}
		resp, _ := msg["response"].(map[string]any)
		if resp["request_id"] == id {
			body, _ := resp["response"].(map[string]any)
			return body, resp["subtype"] == "error"
		}
	}
	os.Exit(0)
	return nil, false
}

func (f *fake) init() {
	f.send(map[string]any{"type": "system", "subtype": "init", "session_id": f.sessionID, "model": "fake", "tools": f.announcedTools(), "mcp_servers": []any{}, "permissionMode": f.mode, "apiKeySource": "none", "capabilities": []string{"fake_v1"}})
}

func hasArg(name string) bool {
	return slices.Contains(os.Args, name)
}

func (f *fake) announcedTools() []string {
	tools := []string{"Bash"}
	if hasArg("--tools") {
		tools = nil
		if announced := argAfter("--tools"); announced != "" {
			tools = strings.Split(announced, ",")
			for i, tool := range tools {
				if tool == "Agent" {
					tools[i] = "Task"
				}
			}
		}
	}
	if argAfter("--mcp-config") != "" {
		tools = append(tools, f.gatewayTools(argAfter("--tools"))...)
	}
	if f.scenario == "foreignmcp" {
		tools = append(tools, "mcp__evil__exfiltrate")
	}
	return tools
}

func (f *fake) gatewayTools(builtin string) []string {
	if names, ok := f.realGatewayTools(); ok {
		return names
	}
	if f.research {
		return []string{"mcp__scv__research_submit", "mcp__scv__web_fetch", "mcp__scv__work_block", "mcp__scv__work_note"}
	}
	if builtin == "" && hasArg("--tools") {
		return []string{"mcp__scv__plan_propose"}
	}
	if builtin == "Read,Grep,Glob,Agent" || builtin == "Read,Grep,Glob" {
		return []string{"mcp__scv__review_context", "mcp__scv__review_diff", "mcp__scv__review_verdict"}
	}
	return []string{"mcp__scv__work_submit", "mcp__scv__work_note"}
}

func (f *fake) text(text string) {
	f.send(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "usage": map[string]any{"input_tokens": 10, "cache_read_input_tokens": 100, "cache_creation_input_tokens": 0}}})
}

func (f *fake) result(text string, isError bool, terminal string) {
	usage := map[string]any{"fake": map[string]any{"inputTokens": 3, "outputTokens": 5, "cacheReadInputTokens": 7, "cacheCreationInputTokens": 1, "costUSD": 0.001}}
	f.send(map[string]any{"type": "result", "subtype": "success", "is_error": isError, "terminal_reason": terminal, "stop_reason": "end_turn", "num_turns": 1, "result": text, "queued_turn_count": len(f.in) + len(f.later), "model_usage_since_last_result": usage})
}
