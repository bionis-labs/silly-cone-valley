package antigravitycli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type update struct {
	Kind       string         `json:"sessionUpdate"`
	Content    textContent    `json:"content"`
	MessageID  string         `json:"messageId"`
	ToolCallID string         `json:"toolCallId"`
	Name       string         `json:"name"`
	Args       jsontext.Value `json:"args"`
	Status     string         `json:"status"`
	ToolKind   string         `json:"kind"`
	Used       int            `json:"used"`
	RawOutput  jsontext.Value `json:"rawOutput"`
}

type textContent struct {
	Text string `json:"text"`
}

type tool struct {
	ID     string
	Name   string
	Kind   string
	Args   jsontext.Value
	Output jsontext.Value
	Status string
}

func (u update) tool() tool {
	return tool{ID: u.ToolCallID, Name: u.Name, Kind: u.ToolKind, Args: u.Args, Output: u.RawOutput, Status: u.Status}
}

func (t tool) failed() bool {
	if t.Status == "failed" {
		return true
	}
	var shaped struct {
		ExitCode *int `json:"exit_code"`
	}
	return json.Unmarshal(t.Output, &shaped) == nil && shaped.ExitCode != nil && *shaped.ExitCode != 0
}

func (t tool) size() int { return len(t.Output) }

func (t tool) request() (string, []byte) {
	var args map[string]jsontext.Value
	_ = json.Unmarshal(t.Args, &args)
	text := func(keys ...string) string {
		for _, key := range keys {
			var value string
			if raw, ok := args[key]; ok && json.Unmarshal(raw, &value) == nil && value != "" {
				return value
			}
		}
		return ""
	}
	switch {
	case t.Name == "run_command":
		input, _ := json.Marshal(map[string]string{"command": text("CommandLine")})
		return "Bash", input
	case t.Name == "call_mcp_tool":
		input := []byte(args["Arguments"])
		if len(input) == 0 || string(input) == "null" {
			input = []byte("{}")
		}
		return "mcp__" + text("ServerName") + "__" + text("ToolName"), input
	case t.Kind == "edit" || slices.Contains(editTools, t.Name):
		input, _ := json.Marshal(map[string]string{"file_path": text("TargetFile", "AbsolutePath", "Path", "File")})
		return "Edit", input
	case t.Kind == "read":
		input, _ := json.Marshal(map[string]string{"file_path": text("AbsolutePath", "Path", "File")})
		return "Read", input
	}
	input := []byte(t.Args)
	if len(input) == 0 {
		input = []byte("{}")
	}
	return t.Name, input
}

var editTools = []string{"write_to_file", "replace_file_content", "multi_replace_file_content", "sed_file", "notebook_edit"}

type tokens struct {
	Input  int `json:"inputTokens"`
	Cached int `json:"cachedReadTokens"`
	Writ   int `json:"cachedWriteTokens"`
	Output int `json:"outputTokens"`
}

type promptResult struct {
	StopReason string `json:"stopReason"`
	Usage      tokens `json:"usage"`
}

var authMarkers = []string{"not logged in", "not signed in", "unauthenticated", "log in", "login", "sign in", "unauthorized", "401", "auth_required", "token expired", "credentials"}
var limitMarkers = []string{"usage limit", "rate limit", "limit reached", "quota", "resource_exhausted", "resource exhausted", "out of credits", "429", "exhausted"}

func failureStatus(text string) []run.Event {
	lower := strings.ToLower(text)
	for _, marker := range limitMarkers {
		if strings.Contains(lower, marker) {
			return []run.Event{run.Status{Kind: run.StatusUsageLimit, Detail: text, Raw: clip(text)}}
		}
	}
	for _, marker := range authMarkers {
		if strings.Contains(lower, marker) {
			return []run.Event{run.Status{Kind: run.StatusAuthFailed, Detail: text}}
		}
	}
	return nil
}

func clip(raw string) string {
	const most = 2048
	if len(raw) > most {
		return raw[:most]
	}
	return raw
}
