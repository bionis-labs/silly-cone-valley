package domain

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ApprovalKeep string

const (
	KeepTask   ApprovalKeep = "task"
	KeepAlways ApprovalKeep = "always"
)

const (
	maxKeptRules = 8
	maxRuleRunes = 500
)

func ParseApprovalKeep(s string) (ApprovalKeep, error) {
	switch k := ApprovalKeep(s); k {
	case "", KeepTask, KeepAlways:
		return k, nil
	}
	return "", invalid("keep", "is not task or always")
}

func keepsOffered(req ApprovalRequest) ([]string, []ApprovalKeep) {
	if CardPublishes(req.Tool, req.Input) || !keepableRules(req.Rules) || slices.ContainsFunc(req.Rules, ruleMayPublish) {
		return nil, nil
	}
	keeps := slices.DeleteFunc([]ApprovalKeep{KeepTask, KeepAlways}, func(k ApprovalKeep) bool { return !slices.Contains(req.Keeps, k) })
	if len(keeps) == 0 {
		return nil, nil
	}
	return slices.Clone(req.Rules), keeps
}

func keepableRules(rules []string) bool {
	return len(rules) > 0 && len(rules) <= maxKeptRules && !slices.ContainsFunc(rules, func(r string) bool {
		return r == "" || utf8.RuneCountInString(r) > maxRuleRunes || !utf8.ValidString(r) || strings.ContainsFunc(r, unicode.IsControl)
	})
}

func ruleMayPublish(rule string) bool {
	command, ok := strings.CutPrefix(rule, ToolBash+"(")
	if !ok {
		return false
	}
	command, ok = strings.CutSuffix(command, ")")
	return !ok || shellMayPublish(strings.TrimSuffix(command, ":*"))
}

func (r Run) DecideKeeping(id ApprovalID, decision ApprovalDecision, keep ApprovalKeep, note string, at time.Time) (Run, []Event, error) {
	if keep == "" {
		return r.DecideApproval(id, decision, note, at)
	}
	if decision != ApprovalAllowed {
		return r, nil, invalid("keep", "only an allow is kept")
	}
	return r.closeOne(id, func(a Approval) (Approval, error) { return a.decideKeeping(keep, note, at) }, decidedEvent(r.id, at))
}

func (a Approval) decideKeeping(keep ApprovalKeep, note string, at time.Time) (Approval, error) {
	if keep == "" || !slices.Contains(a.keeps, keep) {
		return Approval{}, invalid("keep", "was not offered for this request")
	}
	closed, err := a.decide(ApprovalAllowed, note, at)
	closed.keep = keep
	return closed, err
}

func KeptRules(approvals []Approval, keep ApprovalKeep) []string {
	var rules []string
	for _, a := range approvals {
		if a.state != ApprovalStateDecided || a.keep != keep {
			continue
		}
		for _, rule := range a.rules {
			if !slices.Contains(rules, rule) {
				rules = append(rules, rule)
			}
		}
	}
	return rules
}
