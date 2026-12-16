package domain

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type ClaudeVersion struct{ major, minor, patch int }

var (
	MinimumClaude = ClaudeVersion{2, 1, 332}
	TestedClaude  = ClaudeVersion{2, 1, 335}
)

var errClaudeVersion = errors.New("not a claude version")

func ParseClaudeVersion(output string) (ClaudeVersion, error) {
	fields := strings.Fields(output)
	if len(fields) == 0 {
		return ClaudeVersion{}, errClaudeVersion
	}
	parts := strings.Split(fields[0], ".")
	if len(parts) != 3 {
		return ClaudeVersion{}, errClaudeVersion
	}
	var numbers [3]int
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || part[0] == '+' || part[0] == '-' {
			return ClaudeVersion{}, errClaudeVersion
		}
		numbers[i] = n
	}
	return ClaudeVersion{numbers[0], numbers[1], numbers[2]}, nil
}

func (v ClaudeVersion) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }

func (v ClaudeVersion) Compare(other ClaudeVersion) int {
	return cmp.Or(cmp.Compare(v.major, other.major), cmp.Compare(v.minor, other.minor), cmp.Compare(v.patch, other.patch))
}

func (v ClaudeVersion) sameMinor(other ClaudeVersion) bool {
	return v.major == other.major && v.minor == other.minor
}

type RuntimeState string

const (
	RuntimeOK             RuntimeState = "ok"
	RuntimeNewerMinor     RuntimeState = "ok_newer_minor"
	RuntimeMissing        RuntimeState = "missing"
	RuntimeTooOld         RuntimeState = "too_old"
	RuntimeUnknownVersion RuntimeState = "unknown_version"
	RuntimeNotSignedIn    RuntimeState = "not_signed_in"
)

type RuntimeSignIn string

const (
	SignInUnknown RuntimeSignIn = ""
	SignedIn      RuntimeSignIn = "signed_in"
	SignedOut     RuntimeSignIn = "signed_out"
)

const maxPrintedRunes = 40

type RuntimeKind string

const (
	RuntimeClaude RuntimeKind = "claude"
	RuntimeCodex  RuntimeKind = "codex"

	RuntimeAntigravity RuntimeKind = "antigravity"
)

var RuntimeKinds = []RuntimeKind{RuntimeClaude, RuntimeCodex, RuntimeAntigravity}

func (k RuntimeKind) Label() string {
	switch k {
	case RuntimeClaude:
		return "Claude Code"
	case RuntimeCodex:
		return "Codex"
	case RuntimeAntigravity:
		return "Antigravity"
	}
	return string(k)
}

func (c RuntimeCheck) Minimum() string {
	if c.kind != "" && c.kind != RuntimeClaude {
		return ""
	}
	return MinimumClaude.String()
}

func (c RuntimeCheck) Tested() string {
	if c.kind != "" && c.kind != RuntimeClaude {
		return ""
	}
	return TestedClaude.String()
}

func ParseRuntimeKind(raw string) (RuntimeKind, error) {
	kind := RuntimeKind(raw)
	if slices.Contains(RuntimeKinds, kind) {
		return kind, nil
	}
	return "", &ValidationError{Field: "runtime", Reason: "Choose claude, codex or antigravity."}
}

type RuntimeProbe struct {
	Kind          RuntimeKind
	Binary        string
	Missing       bool
	VersionOutput string
	SignIn        RuntimeSignIn
}

type RuntimeCheck struct {
	kind     RuntimeKind
	state    RuntimeState
	found    ClaudeVersion
	binary   string
	printed  string
	signedIn bool
}

func JudgeRuntime(p RuntimeProbe) RuntimeCheck {
	check := RuntimeCheck{kind: p.Kind, binary: p.Binary, signedIn: p.SignIn == SignedIn}
	if p.Missing {
		check.state = RuntimeMissing
		return check
	}
	found, err := ParseClaudeVersion(p.VersionOutput)
	check.found = found
	if p.Kind != "" && p.Kind != RuntimeClaude {
		switch {
		case err != nil:
			check.state, check.printed = RuntimeUnknownVersion, printedLine(p.VersionOutput)
		case p.SignIn == SignedOut:
			check.state = RuntimeNotSignedIn
		default:
			check.state = RuntimeOK
		}
		return check
	}
	switch {
	case err != nil:
		check.state, check.printed = RuntimeUnknownVersion, printedLine(p.VersionOutput)
	case found.Compare(MinimumClaude) < 0:
		check.state = RuntimeTooOld
	case p.SignIn == SignedOut:
		check.state = RuntimeNotSignedIn
	case !found.sameMinor(TestedClaude):
		check.state = RuntimeNewerMinor
	default:
		check.state = RuntimeOK
	}
	return check
}

func printedLine(output string) string {
	for line := range strings.Lines(output) {
		kept := strings.Map(func(r rune) rune {
			if r < 0x20 || r > 0x7e {
				return -1
			}
			return r
		}, line)
		if kept = strings.TrimSpace(kept); kept != "" {
			return ClipRunes(kept, maxPrintedRunes)
		}
	}
	return ""
}

func (c RuntimeCheck) Kind() RuntimeKind {
	if c.kind == "" {
		return RuntimeClaude
	}
	return c.kind
}

func (c RuntimeCheck) State() RuntimeState { return c.state }

func (c RuntimeCheck) Checked() bool { return c.state != "" }

func (c RuntimeCheck) Blocks() bool { return c.state != RuntimeOK && c.state != RuntimeNewerMinor }

func (c RuntimeCheck) Binary() string { return c.binary }

func (c RuntimeCheck) Printed() string { return c.printed }

func (c RuntimeCheck) SignedIn() bool { return c.signedIn }

func (c RuntimeCheck) Found() string {
	switch c.state {
	case "", RuntimeMissing, RuntimeUnknownVersion:
		return ""
	}
	return c.found.String()
}

func (c RuntimeCheck) Reason() string {
	if c.kind != "" && c.kind != RuntimeClaude {
		return c.otherReason()
	}
	switch c.state {
	case RuntimeMissing:
		return "Claude Code was not found"
	case RuntimeTooOld:
		return fmt.Sprintf("Claude Code %s is older than %s", c.found, MinimumClaude)
	case RuntimeUnknownVersion:
		if c.printed == "" {
			return "the version of Claude Code could not be read"
		}
		return fmt.Sprintf("Claude Code printed a version this app cannot read (%s)", c.printed)
	case RuntimeNotSignedIn:
		return "Claude Code is not signed in"
	case "":
		return "the Claude Code check has not run yet"
	}
	return ""
}

func (c RuntimeCheck) otherReason() string {
	label := c.kind.Label()
	switch c.state {
	case RuntimeMissing:
		return label + " was not found"
	case RuntimeUnknownVersion:
		return "the version of " + label + " could not be read"
	case RuntimeNotSignedIn:
		return label + " is not signed in"
	case "":
		return "the " + label + " check has not run yet"
	}
	return ""
}

type ListedModel struct {
	ID          string
	Name        string
	Description string
	Default     bool
}

func CodexModelFor(tier ModelTier, models []ListedModel) string {
	chain := []string{"terra", "luna"}
	switch tier {
	case ModelTierFast:
		chain = []string{"luna"}
	case ModelTierDeep:
		chain = []string{"sol", "terra", "luna"}
	}
	for _, family := range chain {
		if id := newestOfFamily(family, models); id != "" {
			return id
		}
	}
	return ""
}

func AntigravityModelFor(tier ModelTier, models []ListedModel) string {
	chain := []string{"neon", "hydrogen"}
	switch tier {
	case ModelTierFast:
		chain = []string{"hydrogen"}
	case ModelTierDeep:
		chain = []string{"carbon", "neon", "hydrogen"}
	}
	var gemini, medium []ListedModel
	for _, m := range models {
		if rest, ok := strings.CutPrefix(strings.ToLower(m.ID), "gemini-"); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			gemini = append(gemini, m)
			if strings.HasSuffix(strings.ToLower(m.ID), "-medium") {
				medium = append(medium, m)
			}
		}
	}
	for _, family := range chain {
		for _, pool := range [][]ListedModel{medium, gemini} {
			if id := newestOfFamily(family, pool); id != "" {
				return id
			}
		}
	}
	return ""
}

func newestOfFamily(family string, models []ListedModel) string {
	best, bestVersion := "", []int(nil)
	for _, m := range models {
		if !strings.Contains(strings.ToLower(m.ID), family) {
			continue
		}
		if v := versionOfModelID(m.ID); best == "" || slices.Compare(v, bestVersion) > 0 {
			best, bestVersion = m.ID, v
		}
	}
	return best
}

func versionOfModelID(id string) []int {
	start := strings.IndexAny(id, "0123456789")
	if start < 0 {
		return nil
	}
	var version []int
	for _, part := range strings.Split(strings.TrimRight(id[start:], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-_"), ".") {
		n, err := strconv.Atoi(strings.SplitN(part, "-", 2)[0])
		if err != nil {
			break
		}
		version = append(version, n)
	}
	return version
}

func ClaudeFallbacks(model string) []string {
	name := strings.ToLower(model)
	switch {
	case strings.Contains(name, "opus"):
		return []string{"sonnet", "haiku"}
	case strings.Contains(name, "sonnet"):
		return []string{"haiku"}
	}
	return nil
}
