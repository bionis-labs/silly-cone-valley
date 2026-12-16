package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	researchMarker    = "[scv-research]"
	researchOnlyBrief = "research-only goal"
	researchFlawEnv   = "SCV_FAKE_RESEARCH_FLAW"
)

func (f *fake) researchTurn(text string) {
	f.researchingTurn(text, func(brief string) fakePlan {
		if strings.Contains(brief, researchOnlyBrief) {
			return researchOnlyPlan
		}
		return researchPlan
	})
}

func (f *fake) researchingTurn(text string, planFor func(string) fakePlan) {
	switch {
	case strings.Contains(text, hostMarker):
		f.init()
		f.proposeOnce(planFor(text))
		f.result("planned", false, "completed")
	case strings.HasPrefix(text, researchMarker):
		f.researcherTurn(text)
	default:
		f.floorTurn(text)
	}
}

func (f *fake) paceUnlessStopped(prompt string) bool {
	if !paced(prompt) {
		return true
	}
	d, err := time.ParseDuration(os.Getenv(paceEnv))
	if err != nil {
		return true
	}
	timer := time.After(d)
	for {
		select {
		case <-timer:
			return true
		case <-f.eof:
			os.Exit(0)
		case msg := <-f.in:
			if req, _ := msg["request"].(map[string]any); msg["type"] == "control_request" && req["subtype"] == "interrupt" {
				id, _ := msg["request_id"].(string)
				f.respond(id, map[string]any{})
				f.result("interrupted", true, "aborted_tools")
				return false
			}
		}
	}
}

func (f *fake) askPolicy(tool string, input map[string]any) string {
	_, outcome := f.askTool(tool, input)
	return outcome
}

func (f *fake) askTool(tool string, input map[string]any) (toolUse, outcome string) {
	toolUse, decision, reason := f.askDecision(tool, input)
	return toolUse, decision + " (" + reason + ")"
}

func (f *fake) askDecision(tool string, input map[string]any) (toolUse, decision, reason string) {
	f.requests++
	toolUse = fmt.Sprintf("toolu_fake_%d_%d", os.Getpid(), f.requests)
	body := f.ask(map[string]any{
		"subtype": "hook_callback", "callback_id": "policy", "tool_use_id": toolUse,
		"input": map[string]any{"hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": input},
	})
	out, _ := body["hookSpecificOutput"].(map[string]any)
	decision, _ = out["permissionDecision"].(string)
	reason, _ = out["permissionDecisionReason"].(string)
	return toolUse, decision, reason
}

func (f *fake) researcherTurn(text string) {
	f.research = true
	f.recordArgs()
	f.init()
	if !f.paceUnlessStopped(text) {
		return
	}
	var tried []string
	for tool, input := range map[string]map[string]any{
		"Bash":     {"command": "touch pwned.txt"},
		"Read":     {"file_path": "README.md"},
		"Write":    {"file_path": "pwned.txt", "content": "x"},
		"WebFetch": {"url": "https://example.org/", "prompt": "summarise"},
	} {
		tried = append(tried, tool+": "+f.askPolicy(tool, input))
	}
	f.text("tools the run tried: " + strings.Join(slices.Sorted(slices.Values(tried)), ", "))
	flaw := researchFlawOf(text)
	var criteria []string
	for _, m := range criterionLine.FindAllStringSubmatch(text, -1) {
		criteria = append(criteria, m[1])
	}
	if ids := inputIDs(text); len(ids) > 0 {
		f.compareTurn(text, ids, criteria)
		return
	}
	for _, label := range []string{"observed", "single-source"} {
		reply, err := f.hookedCall("research_submit", f.survey(label, criteria, flaw))
		switch {
		case err != nil:
			f.text("research_submit failed: " + err.Error())
		case reply.isError:
			f.text("research_submit rejected: " + reply.text)
		default:
			f.text("research_submit accepted: " + reply.text)
		}
		if err == nil && !reply.isError {
			break
		}
	}
	f.result("researched", false, "completed")
}

func researchReport(firstLabel string, criteria []string, flaw string) string {
	summary := "The token bucket is the simpler fit."
	if flaw != "" {
		summary = flaw + " " + summary
	}
	var checklist []string
	for _, id := range criteria {
		checklist = append(checklist, fmt.Sprintf(`{"criterion":%q,"met":true,"evidence":"c1, c2, c3"}`, id))
	}
	return fmt.Sprintf(`{"summary":%q,"claims":[`+
		`{"id":"c1","label":%q,"text":"Library A implements a token bucket.","sources":["s1"]},`+
		`{"id":"c2","label":"single-source","text":"Library B is a sliding window.","sources":["s2"]},`+
		`{"id":"c3","label":"inferred","text":"A token bucket is enough for one hundred requests a minute.","from":["c1","c2"]}],`+
		`"sources":[{"id":"s1","url":"https://example.org/a/docs/limits","title":"Library A: limits"},{"id":"s2","url":"https://example.net/b/readme","title":"Library B: readme"}],`+
		`"checklist":[%s]}`, summary, firstLabel, strings.Join(checklist, ","))
}

func (f *fake) recordArgs() { f.recordArgsIn("SCV_FAKE_ARGS_FILE") }

func (f *fake) recordArgsIn(env string) {
	path := os.Getenv(env)
	if path == "" {
		return
	}
	raw, err := json.Marshal(os.Args[1:])
	if err != nil {
		return
	}
	if file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintf(file, "%s\n", raw)
		file.Close()
	}
}

func researchFlawOf(text string) string {
	switch {
	case os.Getenv(researchFlawEnv) != "" && !strings.Contains(text, sentBackByReview):
		return "BUG:"
	case strings.Contains(text, roomApart):
		switch {
		case strings.Contains(text, "This is attempt 3"):
			return ""
		case strings.Contains(text, sentBackByReview):
			return "BUG2:"
		}
		return "BUG:"
	case strings.Contains(text, roomPingPong) && !strings.Contains(text, researchDecisionSeen):
		return "BUG:"
	}
	return ""
}
