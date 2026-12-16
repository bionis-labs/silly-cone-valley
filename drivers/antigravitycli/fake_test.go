package antigravitycli

import (
	"bufio"
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("SCV_FAKE_AGY") == "1" {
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
	session := "agy-session-1"
	var hung, asked any
	update := func(u map[string]any) {
		out(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": session, "update": u}})
	}
	call := map[string]any{"sessionUpdate": "tool_call", "toolCallId": "c1", "name": "run_command", "kind": "execute", "status": "pending", "args": map[string]any{"CommandLine": "ls -la"}}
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
			out(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"protocolVersion": 1, "agentInfo": map[string]any{"name": "fake", "version": "9.9.9"}}})
		case "session/new", "session/resume":
			if v, ok := params["sessionId"].(string); ok {
				session = v
			}
			out(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"sessionId": session, "models": map[string]any{"currentModelId": "gemini-4-neon-high", "availableModels": []any{
				map[string]any{"modelId": "gemini-4-neon-high", "name": "Gemini 4 Neon (High)"}, map[string]any{"modelId": "gemini-4-carbon-medium", "name": "Gemini 4 Carbon (Medium)"},
			}}}})
		case "session/set_model", "session/set_mode":
			out(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
		case "session/cancel":
			if hung != nil {
				out(map[string]any{"jsonrpc": "2.0", "id": hung, "result": map[string]any{"stopReason": "cancelled"}})
				hung = nil
			}
		case "session/prompt":
			text := params["prompt"].([]any)[0].(map[string]any)["text"].(string)
			if hung != nil {
				out(map[string]any{"jsonrpc": "2.0", "id": hung, "result": map[string]any{"stopReason": "end_turn"}})
				hung = nil
			}
			switch {
			case strings.Contains(text, "hang"):
				hung = id
			case strings.Contains(text, "limit"):
				out(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32000, "message": "RESOURCE_EXHAUSTED: quota exceeded for this account"}})
			default:
				update(call)
				asked = id
				out(map[string]any{"jsonrpc": "2.0", "id": "p1", "method": "session/request_permission", "params": map[string]any{
					"sessionId": session, "toolCall": call,
					"options": []any{map[string]any{"optionId": "allow", "kind": "allow_once"}, map[string]any{"optionId": "deny", "kind": "reject_once"}},
				}})
			}
		default:
			if !hasID || method != "" || id != "p1" {
				continue
			}
			picked, _ := m["result"].(map[string]any)["outcome"].(map[string]any)["optionId"].(string)
			status := "completed"
			if picked != "allow" {
				status = "failed"
			}
			done := map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "c1", "name": "run_command", "kind": "execute", "status": status, "args": call["args"], "rawOutput": map[string]any{"output": "x", "exit_code": 0}}
			update(done)
			update(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "m1", "content": map[string]any{"type": "text", "text": "done "}})
			update(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "m1", "content": map[string]any{"type": "text", "text": picked}})
			update(map[string]any{"sessionUpdate": "usage_update", "used": 4321, "size": 1048576})
			out(map[string]any{"jsonrpc": "2.0", "id": asked, "result": map[string]any{"stopReason": "end_turn", "usage": map[string]any{"inputTokens": 40, "outputTokens": 7, "cachedReadTokens": 60}}})
		}
	}
}
