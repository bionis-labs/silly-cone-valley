package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxPullReviewRunes = 20000

type PullReviewVerdict string

const (
	PullReviewComment        PullReviewVerdict = "comment"
	PullReviewApprove        PullReviewVerdict = "approve"
	PullReviewRequestChanges PullReviewVerdict = "request_changes"
)

func ParsePullReviewVerdict(s string) (PullReviewVerdict, error) {
	switch verdict := PullReviewVerdict(s); verdict {
	case PullReviewComment, PullReviewApprove, PullReviewRequestChanges:
		return verdict, nil
	}
	return "", invalid("verdict", "must be comment, approve or request_changes")
}

func ParsePullReviewBody(verdict PullReviewVerdict, body string) (string, error) {
	body = strings.TrimSpace(body)
	switch {
	case verdict != PullReviewApprove && body == "":
		return "", invalid("body", "is empty, and a "+string(verdict)+" review needs text")
	case utf8.RuneCountInString(body) > MaxPullReviewRunes:
		return "", invalid("body", fmt.Sprintf("has %d characters and at most %d are allowed", utf8.RuneCountInString(body), MaxPullReviewRunes))
	}
	return body, nil
}

type PullCheck struct {
	Name   string
	Result string
	Link   string
	Log    string
}

func (c PullCheck) Failed() bool {
	return slices.Contains([]string{"failure", "error", "timed_out", "startup_failure"}, c.Result)
}

func (c PullCheck) Red() bool {
	return c.Failed() || c.Result == "cancelled" || c.Result == "action_required"
}

func AnyFailed(checks []PullCheck) bool { return slices.ContainsFunc(checks, PullCheck.Failed) }

func AllGreen(checks []PullCheck) bool {
	return len(checks) > 0 && !slices.ContainsFunc(checks, func(c PullCheck) bool { return !c.Green() })
}

func RedOnly(checks []PullCheck) []PullCheck {
	return slices.DeleteFunc(slices.Clone(checks), func(c PullCheck) bool { return !c.Red() })
}

func (c PullCheck) Green() bool {
	return slices.Contains([]string{"success", "neutral", "skipped"}, c.Result)
}

type PullOpinion struct {
	Author string
	State  string
	Body   string
}

type PullReading struct {
	Address  string
	Title    string
	Body     string
	Author   string
	State    PullState
	Draft    bool
	Base     string
	Head     string
	Checks   []PullCheck
	Decision PullDecision
	Opinions []PullOpinion
	Diff     string
}

func (r PullReading) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nTitle: %s\nAuthor: %s\nState: %s", r.Address, r.Title, r.Author, r.State)
	if r.Draft {
		b.WriteString(" (draft)")
	}
	fmt.Fprintf(&b, "\nBranches: %s into %s\n", r.Head, r.Base)
	r.writeChecks(&b)
	r.writeOpinions(&b)
	fmt.Fprintf(&b, "\nDescription:\n%s\n\nDiff:\n%s\n", bodyOrNone(r.Body), r.Diff)
	return b.String()
}

func (r PullReading) writeChecks(b *strings.Builder) {
	if len(r.Checks) == 0 {
		b.WriteString("Checks: none reported\n")
		return
	}
	notGreen := len(r.Checks) - r.greenChecks()
	if notGreen == 0 {
		fmt.Fprintf(b, "Checks: all %d green\n", len(r.Checks))
	} else {
		fmt.Fprintf(b, "Checks: %d of %d are not green\n", notGreen, len(r.Checks))
	}
	for _, c := range r.Checks {
		fmt.Fprintf(b, "- %s: %s\n", c.Name, c.Result)
	}
	for _, c := range r.Checks {
		if c.Log != "" {
			b.WriteString(FrameCheckLog(c.Name, c.Log))
		}
	}
}

func (r PullReading) greenChecks() int {
	green := 0
	for _, c := range r.Checks {
		if c.Green() {
			green++
		}
	}
	return green
}

func (r PullReading) writeOpinions(b *strings.Builder) {
	if r.Decision == DecisionNone && len(r.Opinions) == 0 {
		b.WriteString("Reviews: none yet\n")
		return
	}
	decision := cmp.Or(string(r.Decision), "none")
	fmt.Fprintf(b, "Reviews: decision %s\n", decision)
	for _, o := range r.Opinions {
		fmt.Fprintf(b, "- %s: %s", o.Author, o.State)
		if o.Body != "" {
			fmt.Fprintf(b, ": %s", o.Body)
		}
		b.WriteString("\n")
	}
}

func bodyOrNone(body string) string {
	if strings.TrimSpace(body) == "" {
		return "(none)"
	}
	return body
}
