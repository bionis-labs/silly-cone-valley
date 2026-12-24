package domain

import (
	"encoding/json/v2"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Verdict string

const (
	VerdictAllow Verdict = "allow"
	VerdictDeny  Verdict = "deny"
	VerdictAsk   Verdict = "ask"

	VerdictLeftToRuntime Verdict = "left_to_runtime"
)

const (
	ToolRead  = "Read"
	ToolGrep  = "Grep"
	ToolGlob  = "Glob"
	ToolEdit  = "Edit"
	ToolWrite = "Write"
	ToolBash  = "Bash"
	ToolAgent = "Agent"

	FreshReviewerName = "fresh-reviewer"
)

const GatewayToolPrefix = "mcp__scv__"

const SignalsFolder = "signals"

type PolicyDecision struct {
	Verdict Verdict
	Tier    Tier
	Reason  string
	Cause   ApprovalCause
}

type Scope struct {
	Workspace  string
	EngineRoot string
	Gateway    []string
}

type ToolCall struct {
	tool          string
	paths         []string
	command       string
	leavesSandbox bool
}

var (
	pathFields = map[string]string{ToolEdit: "file_path", ToolWrite: "file_path", ToolMultiEdit: "file_path", ToolNotebookEdit: "notebook_path"}
	textFields = map[string]string{ToolMonitor: "command", ToolWorkflow: "script"}
)

func ParseToolCall(tool string, input []byte) (ToolCall, error) {
	call := ToolCall{tool: tool}
	path, writes := pathFields[tool]
	text, texty := textFields[tool]
	if !writes && !texty && tool != ToolBash {
		return call, nil
	}
	var fields map[string]any
	if err := json.Unmarshal(input, &fields); err != nil {
		return ToolCall{}, invalid("tool_input", "is not a JSON object")
	}
	var err error
	switch {
	case writes:
		call.paths, err = stringFields(fields, path)
	case tool == ToolBash:
		var commands []string
		commands, err = stringFields(fields, "command")
		call.command = strings.Join(commands, "")
		flag, present := fields["dangerouslyDisableSandbox"]
		call.leavesSandbox = present && flag != false
	default:
		var texts []string
		texts, err = optionalStringFields(fields, text)
		call.command = strings.Join(texts, "")
	}
	return call, err
}

func stringFields(fields map[string]any, name string) ([]string, error) {
	value, ok := fields[name].(string)
	if !ok || value == "" {
		return nil, invalid(name, "is missing or not a string")
	}
	return []string{value}, nil
}

func optionalStringFields(fields map[string]any, name string) ([]string, error) {
	raw, present := fields[name]
	if !present || raw == "" {
		return nil, nil
	}
	return stringFields(fields, name)
}

func (c ToolCall) Paths() []string { return slices.Clone(c.paths) }

func (c ToolCall) Command() string { return c.command }

func (c ToolCall) LeavesSandbox() bool { return c.leavesSandbox }

type ResolvedPath struct {
	Requested string
	Resolved  string
}

func ExpandPath(raw, home string) (string, error) {
	if strings.TrimFunc(raw, isPathSpace) != raw {
		return "", invalid("path", "has leading or trailing whitespace")
	}
	if raw != "~" && !strings.HasPrefix(raw, "~/") {
		return raw, nil
	}
	if home == "" {
		return "", invalid("path", "needs the home folder and none is configured")
	}
	return home + raw[1:], nil
}

func isPathSpace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }

func LexicalPath(expanded, workspace string) string {
	if !filepath.IsAbs(expanded) {
		expanded = workspace + string(filepath.Separator) + expanded
	}
	return filepath.Clean(expanded)
}

func Decide(tool string) PolicyDecision {
	if strings.HasPrefix(tool, GatewayToolPrefix) {
		return PolicyDecision{Verdict: VerdictAllow, Tier: TierT0, Reason: "a tool of this app's own gateway"}
	}
	return PolicyDecision{Verdict: VerdictDeny, Tier: TierT4, Reason: "this run was started without the tool " + tool}
}

func under(dir, path string) bool {
	sep := string(filepath.Separator)
	return dir != "" && (path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, sep)+sep))
}

var foldExpansions = strings.NewReplacer("ß", "ss", "ẞ", "ss", "ﬀ", "ff", "ﬁ", "fi", "ﬂ", "fl", "ﬃ", "ffi", "ﬄ", "ffl", "ﬅ", "st", "ﬆ", "st")

func foldKey(s string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, foldExpansions.Replace(s))
}

func foldCut(dir, path string) (string, bool) {
	target := foldKey(dir)
	consumed := 0
	for i, r := range path {
		consumed += len(foldKey(string(r)))
		end := i + utf8.RuneLen(r)
		if consumed == len(target) && foldKey(path[:end]) == target {
			return path[end:], true
		}
		if consumed > len(target) {
			break
		}
	}
	return "", false
}

func underFold(dir, path string) bool { return under(foldKey(dir), foldKey(path)) }

const dataVolume = "/System/Volumes/Data"

func withoutDataVolume(path string) string {
	if !underFold(dataVolume, path) {
		return path
	}
	if rest, _ := foldCut(dataVolume, path); rest != "" {
		return rest
	}
	return string(filepath.Separator)
}

func enginePlace(path string, scope Scope) bool {
	return underFold(scope.EngineRoot, path) && !under(scope.Workspace, path) && !signalFile(path, scope)
}

func signalFile(path string, scope Scope) bool {
	rest, ok := foldCut(scope.EngineRoot, path)
	folder, name, _ := strings.Cut(strings.TrimPrefix(filepath.ToSlash(rest), "/"), "/")
	return ok && name != "" && foldKey(folder) == foldKey(SignalsFolder)
}

func inodePlace(path string) bool { return underFold("/.vol", withoutDataVolume(path)) }
