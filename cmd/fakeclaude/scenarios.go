package main

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var turns = map[string]func(f *fake, text string){
	"tool":             func(f *fake, _ string) { f.toolTurn() },
	"askdemo":          func(f *fake, _ string) { f.askTurn() },
	"askfree":          func(f *fake, _ string) { f.askAndGoOnTurn() },
	"share":            func(f *fake, _ string) { f.shareTurn() },
	"schedule":         func(f *fake, _ string) { f.scheduleTurn() },
	"project":          func(f *fake, _ string) { f.hostToolTurn("project_add") },
	"app_read":         func(f *fake, _ string) { f.hostToolTurn("app_read") },
	"app_change":       func(f *fake, _ string) { f.hostToolTurn("app_change") },
	"sharedemo":        func(f *fake, _ string) { f.shareDemoTurn() },
	"sharepair":        func(f *fake, _ string) { f.sharePairTurn() },
	"interrupt":        func(f *fake, _ string) { f.interruptibleTurn() },
	"ignore-interrupt": func(f *fake, _ string) { f.interruptibleTurn() },
	"mute-interrupt":   func(f *fake, _ string) { f.interruptibleTurn() },
	"silent-init":      func(f *fake, _ string) { f.interruptibleTurn() },
	"crash":            func(f *fake, _ string) { f.crashTurn() },
	"orphans":          func(f *fake, _ string) { f.orphanTurn() },
	"polite-orphan":    func(f *fake, _ string) { f.politeOrphanTurn() },
	"stubborn-orphan":  func(f *fake, _ string) { f.stubbornOrphanTurn() },
	"oversize":         func(f *fake, _ string) { f.oversizeTurn() },
	"unknown":          func(f *fake, _ string) { f.unknownTurn() },
	"authfail":         func(f *fake, _ string) { f.init(); f.result("Not logged in · Please run /login", true, "api_error") },
	"env":              func(f *fake, _ string) { f.envTurn() },
	"args":             func(f *fake, _ string) { f.argsTurn() },
	"regular":          func(f *fake, text string) { f.regularTurn(text) },
	"pushlong": func(f *fake, text string) {
		f.command = `ask Bash {"command":"git push origin main && echo ` + strings.Repeat("x", 20_001) + `"}`
		f.regularTurn(text)
	},
	"mcp": func(f *fake, _ string) { f.mcpTurn() },
	"mcponce": func(f *fake, _ string) {
		f.scenario = ""
		f.mcpTurn()
	},
	"badhook":          func(f *fake, _ string) { f.badHookTurn() },
	"merge":            func(f *fake, _ string) { f.mergeTurn() },
	"reviewapprove":    func(f *fake, _ string) { f.reviewApproveTurn() },
	"reviewbug":        func(f *fake, _ string) { f.reviewBugTurn() },
	"reviewnoevidence": func(f *fake, _ string) { f.reviewNoEvidenceTurn() },
	"reviewsilent":     func(f *fake, _ string) { f.reviewSilentTurn() },
	"reviewcrash":      func(f *fake, _ string) { f.crashTurn() },
	"hostcrash":        func(f *fake, _ string) { f.crashTurn() },
	"hostplan":         func(f *fake, text string) { f.hostAnswerOrPlanTurn(text) },
	"hostbadthenok":    func(f *fake, _ string) { f.hostBadThenOkTurn() },
	"hostbad":          func(f *fake, _ string) { f.hostBadTurn() },
	"hostsilent":       func(f *fake, _ string) { f.hostSilentTurn() },
	"hostargs":         func(f *fake, _ string) { f.hostArgsTurn() },
	"hostabuse":        func(f *fake, _ string) { f.hostAbuseTurn() },
	"ledeok":           func(f *fake, text string) { f.ledeTurn(text) },
	"ledelong":         func(f *fake, text string) { f.ledeTurn(text) },
	"ledeslow":         func(f *fake, text string) { f.ledeTurn(text) },
	"ledetrail":        func(f *fake, text string) { f.ledeTurn(text) },
	"ledesplit":        func(f *fake, text string) { f.ledeTurn(text) },
	"floordemo":        func(f *fake, text string) { f.floorTurn(text) },
	"floorsilent":      func(f *fake, text string) { f.floorTurn(text) },
	"roots":            func(f *fake, text string) { f.rootsTurn(text) },
	"site":             func(f *fake, text string) { f.siteTurn(text) },
	"folders":          func(f *fake, text string) { f.foldersTurn(text) },
	"documents":        func(f *fake, text string) { f.documentsTurn(text) },
	"roles":            func(f *fake, text string) { f.rolesTurn(text) },
	"levels":           func(f *fake, text string) { f.levelsTurn(text) },
	"consults":         func(f *fake, text string) { f.consultsTurn(text) },
	"research":         func(f *fake, text string) { f.researchTurn(text) },
	"inputs":           func(f *fake, text string) { f.inputsTurn(text) },
	"kinds":            func(f *fake, text string) { f.kindsTurn(text) },
	"autoapprove":      func(f *fake, text string) { f.autoApproveTurn(text) },
	"web":              func(f *fake, text string) { f.webTurn(text) },
	"warroom":          func(f *fake, text string) { f.roomTurn(text) },
	"server":           func(f *fake, _ string) { f.serverTurn() },
	"loop":             func(f *fake, _ string) { f.loopTurn() },
	"errors":           func(f *fake, _ string) { f.errorsTurn() },
	"badagent":         func(f *fake, _ string) { f.badAgentTurn() },
	"busy":             func(f *fake, _ string) { f.busyTurn() },
	"hostsleep":        func(f *fake, _ string) { f.hostSleepTurn() },
	"cancelreq":        func(f *fake, _ string) { f.cancelRequestTurn() },
	"wrongmode":        func(f *fake, _ string) { f.wrongModeTurn() },
	"foreignmcp":       func(f *fake, _ string) { f.interruptibleTurn() },
	"usagelimit":       func(f *fake, _ string) { f.limitTurn("rejected", "five_hour", true) },
	"usagelimitonce": func(f *fake, _ string) {
		f.scenario = ""
		f.limitTurn("rejected", "five_hour", true)
	},
	"resultlimit": func(f *fake, _ string) {
		f.init()
		f.send(limitResult("usage_limit_reached", 429, "You've hit your session limit · resets 3:45pm", len(f.in)))
	},
	"modellimit": func(f *fake, _ string) { f.limitTurn("rejected", "seven_day_opus", false) },
	"warnlimit":  func(f *fake, _ string) { f.limitTurn("allowed_warning", "five_hour", false) },
	"windowthenlimit": func(f *fake, _ string) {
		f.scenario = ""
		f.init()
		f.send(map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{"status": "allowed", "rateLimitType": "seven_day", "utilization": 0.3, "resetsAt": fakeResetsAt}})
		f.send(limitResult("usage_limit_reached", 429, "You've hit your session limit · resets soon", len(f.in)))
	},
	"windowstate": func(f *fake, _ string) { f.limitTurn("allowed", "five_hour", false) },
	"usagelimitsoon": func(f *fake, _ string) {
		f.scenario = ""
		f.init()
		f.send(map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{"status": "rejected", "rateLimitType": "five_hour", "utilization": 1.0, "resetsAt": time.Now().Add(2*time.Second).Unix() + 1}})
		f.send(limitResult("usage_limit_reached", 429, "You've hit your session limit · resets soon", len(f.in)))
	},
}

func (f *fake) pick(text string) string {
	rest, ok := strings.CutPrefix(text, "fake:")
	if !ok {
		return text
	}
	rest, _, _ = strings.Cut(rest, "\n\n===== ")
	name, rest, _ := strings.Cut(rest, " ")
	f.scenario, f.command, f.picked = name, rest, true
	return rest
}

func (f *fake) bashCommand() string {
	if f.command == "" {
		return "echo hi"
	}
	return f.command
}

func (f *fake) runTurn(text string) {
	text = f.pick(text)
	if id, ok := handedQuestion(text); ok {
		f.colleagueAnswerTurn(id, text)
		return
	}
	if f.scenario == "hostsleep" && !strings.Contains(text, hostMarker) {
		f.hostArgsTurn()
		return
	}
	if strings.Contains(text, reviewMarker) && !readsReviews(f.scenario) {
		f.reviewApproveTurn()
		return
	}
	if strings.HasPrefix(f.scenario, "review") && !strings.Contains(text, reviewMarker) || strings.HasPrefix(f.scenario, "host") && !strings.Contains(text, hostMarker) {
		f.echoTurn(text)
		return
	}
	if f.scenario == "warroom" && !strings.Contains(text, roomMarker) {
		f.roomWorldTurn(text)
		return
	}
	if strings.HasPrefix(f.scenario, "lede") && !strings.Contains(text, ledeMarker) {
		f.echoTurn(text)
		return
	}
	if turn, ok := turns[f.scenario]; ok {
		turn(f, text)
		return
	}
	f.echoTurn(text)
}

func readsReviews(scenario string) bool {
	switch scenario {
	case "floordemo", "floorsilent", "roots", "folders", "documents", "roles", "levels", "consults", "research", "inputs", "kinds", "autoapprove", "web", "warroom", "site":
		return true
	}
	return strings.HasPrefix(scenario, "review")
}

func (f *fake) crashTurn() {
	f.init()
	fmt.Fprintln(os.Stderr, "fake claude crashed on purpose")
	os.Exit(3)
}

func (f *fake) badHookTurn() {
	f.init()
	_, failed := f.askRaw(map[string]any{"subtype": "hook_callback", "callback_id": "mystery", "tool_use_id": "toolu_1", "input": map[string]any{"hook_event_name": "Renamed", "tool_name": "Read"}})
	if failed {
		f.text("blocked: the hook was refused")
	} else {
		f.text("allowed: the hook was accepted")
	}
	f.result("done", false, "completed")
}

func (f *fake) mergeTurn() {
	f.init()
	select {
	case <-f.in:
	case <-time.After(400 * time.Millisecond):
	}
	f.text("one answer for every message")
	f.result("merged", false, "completed")
}

func (f *fake) cancelRequestTurn() {
	f.init()
	f.send(map[string]any{"type": "control_request", "request_id": "cancel_1", "request": map[string]any{"subtype": "can_use_tool", "tool_name": "Bash", "tool_use_id": "toolu_1", "input": map[string]any{"command": "echo hi"}}})
	time.Sleep(200 * time.Millisecond)
	f.send(map[string]any{"type": "control_cancel_request", "request_id": "cancel_1"})
	for msg := range f.in {
		if msg["type"] == "control_response" {
			break
		}
	}
	f.text("the approval was cancelled")
	f.result("cancelled", false, "completed")
}

func (f *fake) wrongModeTurn() {
	f.send(map[string]any{"type": "system", "subtype": "init", "session_id": f.sessionID, "model": "fake", "tools": []string{"Bash", "Write"}, "mcp_servers": []any{}, "permissionMode": "bypassPermissions", "apiKeySource": "none"})
	time.Sleep(time.Hour)
}

func (f *fake) echoTurn(text string) {
	f.init()
	f.send(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": "he"}}})
	f.text("echo: " + text)
	f.result("echo: "+text, false, "completed")
}

func (f *fake) unknownTurn() {
	f.init()
	f.send(map[string]any{"type": "mystery", "value": 1})
	f.send(map[string]any{"type": "system", "subtype": "surprise"})
	f.send(map[string]any{"type": "system", "subtype": "status", "status": "requesting"})
	f.result("done", false, "completed")
}

func (f *fake) oversizeTurn() {
	f.init()
	f.outMu.Lock()
	os.Stdout.WriteString(`{"type":"assistant","message":{"content":[{"type":"text","text":"` + strings.Repeat("x", 64<<10) + `"}]}}` + "\n")
	f.outMu.Unlock()
	f.result("after the huge line", false, "completed")
}

func (f *fake) envTurn() {
	f.init()
	env := map[string]string{}
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}
	raw, _ := json.Marshal(env)
	f.text(string(raw))
	f.result("env", false, "completed")
}

func (f *fake) interruptibleTurn() {
	if f.scenario == "silent-init" {
		time.Sleep(time.Hour)
	}
	early := time.After(300 * time.Millisecond)
	for waiting := true; waiting; {
		select {
		case msg := <-f.in:
			f.ignoreEarly(msg)
		case <-early:
			waiting = false
		}
	}
	f.init()
	f.text("past the init window, waiting for an interrupt")
	for msg := range f.in {
		req, _ := msg["request"].(map[string]any)
		if msg["type"] == "control_request" && req["subtype"] == "interrupt" && f.scenario != "mute-interrupt" {
			id, _ := msg["request_id"].(string)
			f.respond(id, map[string]any{})
			if f.scenario == "interrupt" {
				f.result("interrupted", true, "aborted_tools")
				return
			}
		}
	}
}

func (f *fake) ignoreEarly(msg map[string]any) {
	req, _ := msg["request"].(map[string]any)
	if msg["type"] == "control_request" && req["subtype"] == "interrupt" {
		id, _ := msg["request_id"].(string)
		f.respond(id, map[string]any{})
		f.text("interrupt arrived before init and was ignored")
	}
}

func (f *fake) toolTurn() {
	f.requests++
	f.toolID = fmt.Sprintf("toolu_%d", f.requests)
	if f.picked {
		f.toolID = fmt.Sprintf("toolu_%d_%d", os.Getpid(), f.requests)
	}
	f.init()
	hook := f.ask(map[string]any{"subtype": "hook_callback", "callback_id": "policy", "tool_use_id": f.toolID, "input": map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": map[string]any{"command": f.bashCommand()}}})
	out, _ := hook["hookSpecificOutput"].(map[string]any)
	decision, _ := out["permissionDecision"].(string)
	reason, _ := out["permissionDecisionReason"].(string)
	if decision == "deny" {
		f.text("blocked by policy: " + reason)
		f.result("blocked", false, "completed")
		return
	}
	if decision == "ask" && !f.approved() {
		f.text("the owner said no")
		f.result("refused", false, "completed")
		return
	}
	f.runTool()
}

func (f *fake) approved() bool {
	body := f.ask(map[string]any{"subtype": "can_use_tool", "tool_name": "Bash", "tool_use_id": f.toolID, "input": map[string]any{"command": f.bashCommand()}})
	return body["behavior"] == "allow"
}

func (f *fake) runTool() {
	f.send(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": f.toolID, "name": "Bash", "input": map[string]any{"command": f.bashCommand()}}}}})
	f.send(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": f.toolID, "content": "hi", "is_error": false}}}})
	f.text("ran Bash")
	f.result("ran", false, "completed")
}

const fakeResetsAt = 4102444800

func (f *fake) limitTurn(status, kind string, fail bool) {
	f.init()
	f.send(map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{"status": status, "rateLimitType": kind, "utilization": 1.0, "resetsAt": fakeResetsAt}})
	if fail {
		f.send(limitResult("usage_limit_reached", 429, "You've hit your session limit · resets 3:45pm", len(f.in)))
		return
	}
	f.result("done", false, "completed")
}

func limitResult(code string, status int, text string, queued int) map[string]any {
	return map[string]any{"type": "result", "subtype": "success", "is_error": true, "api_error": code, "api_error_status": status, "terminal_reason": "api_error", "num_turns": 1, "result": text, "queued_turn_count": queued}
}

func (f *fake) argsTurn() {
	f.init()
	raw, _ := json.Marshal(os.Args[1:])
	if path := os.Getenv("SCV_FAKE_ARGS_FILE"); path != "" {
		if file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			fmt.Fprintf(file, "%s\n", raw)
			file.Close()
		}
	}
	f.text(string(raw))
	f.result("args", false, "completed")
}

func (f *fake) mcpTurn() {
	f.init()
	tool, arguments, _ := strings.Cut(f.command, " ")
	reply, err := callGateway(tool, arguments)
	if err != nil {
		f.text("gateway error: " + err.Error())
	} else {
		f.text(reply)
	}
	f.result("mcp", false, "completed")
}

func callGateway(tool, arguments string) (string, error) {
	status, raw, err := postGateway(tool, arguments)
	return fmt.Sprintf("%d %s", status, raw), err
}

func postGateway(tool, arguments string) (int, []byte, error) {
	return postGatewayBody(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, arguments))
}

func postGatewayBody(body string) (int, []byte, error) {
	var config struct {
		Servers map[string]struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(argAfter("--mcp-config")), &config); err != nil {
		return 0, nil, err
	}
	server, ok := config.Servers["scv"]
	if !ok {
		return 0, nil, fmt.Errorf("no scv server in the mcp config")
	}
	req, err := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	for name, value := range server.Headers {
		req.Header.Set(name, os.ExpandEnv(value))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, raw, err
}
