package claudecli

import (
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type suggestedRule struct {
	Tool    string `json:"toolName"`
	Content string `json:"ruleContent,omitempty"`
}

type permissionUpdate struct {
	Type        string          `json:"type"`
	Rules       []suggestedRule `json:"rules"`
	Behavior    string          `json:"behavior"`
	Destination string          `json:"destination"`
}

var keepDestination = map[domain.ApprovalKeep]string{domain.KeepTask: "session", domain.KeepAlways: "localSettings"}

func suggestedRules(req toolRequest) []string {
	if req.NoKeep {
		return nil
	}
	var rules []string
	for _, s := range req.Suggestions {
		if s.Type != "addRules" || s.Behavior != "allow" {
			continue
		}
		for _, r := range s.Rules {
			rules = append(rules, ruleText(r))
		}
	}
	return rules
}

func ruleText(r suggestedRule) string {
	if r.Content == "" {
		return r.Tool
	}
	return r.Tool + "(" + r.Content + ")"
}

func ruleOf(text string) suggestedRule {
	tool, content, found := strings.Cut(text, "(")
	if !found || !strings.HasSuffix(content, ")") {
		return suggestedRule{Tool: text}
	}
	return suggestedRule{Tool: tool, Content: strings.TrimSuffix(content, ")")}
}

func keptPermissions(a run.Approval) []permissionUpdate {
	destination, ok := keepDestination[a.Keep]
	if !ok || len(a.Rules) == 0 {
		return nil
	}
	rules := make([]suggestedRule, len(a.Rules))
	for i, text := range a.Rules {
		rules[i] = ruleOf(text)
	}
	return []permissionUpdate{{Type: "addRules", Rules: rules, Behavior: "allow", Destination: destination}}
}
