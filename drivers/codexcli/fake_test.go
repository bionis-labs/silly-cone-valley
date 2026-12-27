package codexcli

import (
	"bufio"
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("SCV_FAKE_CODEX") == "1" {
		fakeServer()
		return
	}
	os.Exit(m.Run())
}

func fakeServer() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<24)
	out := func(v any) {
		body, _ := json.Marshal(v)
		fmt.Println(string(body))
	}
	thread := "thread-" + os.Getenv("SCV_FAKE_THREAD")
	turns := 0
	var current string
	for in.Scan() {
		var m map[string]any
		if json.Unmarshal([]byte(in.Text()), &m) != nil {
			continue
		}
		id, hasID := m["id"]
		method, _ := m["method"].(string)
		params, _ := m["params"].(map[string]any)
		switch method {
		case "initialize":
			out(map[string]any{"id": id, "result": map[string]any{"userAgent": "fake/1.0"}})
		case "thread/start", "thread/resume":
			if v, ok := params["threadId"].(string); ok {
				thread = v
			}
			out(map[string]any{"id": id, "result": map[string]any{"thread": map[string]any{"id": thread}}})
		case "turn/start":
			turns++
			current = fmt.Sprintf("turn-%d", turns)
			out(map[string]any{"id": id, "result": map[string]any{"turn": map[string]any{"id": current}}})
			out(map[string]any{"method": "turn/started", "params": map[string]any{"threadId": thread, "turn": map[string]any{"id": current}}})
			text := params["input"].([]any)[0].(map[string]any)["text"].(string)
			if strings.Contains(text, "hang") {
				continue
			}
			if strings.Contains(text, "hand in") {
				out(map[string]any{"id": 901, "method": "mcpServer/elicitation/request", "params": map[string]any{"threadId": thread, "serverName": "scv", "_meta": map[string]any{"codex_approval_kind": "mcp_tool_call", "tool_name": "work_submit", "tool_params": map[string]any{}}}})
				continue
			}
			out(map[string]any{"method": "item/started", "params": map[string]any{"threadId": thread, "item": map[string]any{"type": "commandExecution", "id": "c1", "command": "/bin/zsh -lc 'ls -la'"}}})
			out(map[string]any{"id": 900, "method": "item/commandExecution/requestApproval", "params": map[string]any{"threadId": thread, "itemId": "c1", "command": "/bin/zsh -lc 'ls -la'"}})
		case "turn/steer":
			out(map[string]any{"id": id, "result": map[string]any{"turnId": current}})
		case "turn/interrupt":
			out(map[string]any{"id": id, "result": map[string]any{}})
			out(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": thread, "turn": map[string]any{"id": current, "status": "interrupted"}}})
		default:
			if !hasID || method != "" {
				continue
			}
			if id == float64(901) {
				for _, call := range []string{"t1", "t2"} {
					out(map[string]any{"method": "item/completed", "params": map[string]any{"threadId": thread, "item": map[string]any{"type": "mcpToolCall", "id": call, "server": "scv", "tool": "work_submit", "status": "completed"}}})
				}
				out(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": thread, "turn": map[string]any{"id": current, "status": "completed"}}})
			}
			if id == float64(900) {
				decision, _ := m["result"].(map[string]any)["decision"].(string)
				status, code := "completed", 0
				if decision != "accept" {
					status, code = "declined", 1
				}
				out(map[string]any{"method": "item/completed", "params": map[string]any{"threadId": thread, "item": map[string]any{"type": "commandExecution", "id": "c1", "status": status, "exitCode": code}}})
				out(map[string]any{"method": "item/agentMessage/delta", "params": map[string]any{"threadId": thread, "delta": "hi"}})
				out(map[string]any{"method": "item/completed", "params": map[string]any{"threadId": thread, "item": map[string]any{"type": "agentMessage", "id": "m1", "text": "done " + decision, "phase": "final_answer"}}})
				out(map[string]any{"method": "thread/tokenUsage/updated", "params": map[string]any{"threadId": thread, "tokenUsage": map[string]any{"last": map[string]any{"inputTokens": 100, "cachedInputTokens": 60, "outputTokens": 7}}}})
				out(map[string]any{"method": "account/rateLimits/updated", "params": map[string]any{"rateLimits": map[string]any{"primary": map[string]any{"usedPercent": 12, "windowDurationMins": 43200, "resetsAt": 1799719770}}}})
				out(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": thread, "turn": map[string]any{"id": current, "status": "completed"}}})
			}
		}
	}
}
