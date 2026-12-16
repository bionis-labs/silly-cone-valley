package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxEvidenceItems = 10
	maxEvidenceRef   = 200
	maxEvidenceNote  = 500
	maxEvidenceRules = 16
	maxEvidenceNotes = 8
)

type ReceiptVerdict string

const (
	VerdictPass ReceiptVerdict = "pass"
	VerdictFail ReceiptVerdict = "fail"
)

func ParseReceiptVerdict(s string) (ReceiptVerdict, error) {
	switch v := ReceiptVerdict(s); v {
	case VerdictPass, VerdictFail:
		return v, nil
	}
	return "", invalid("verdict", "is not pass or fail")
}

type EvidenceKind string

const (
	EvidenceDiff      EvidenceKind = "diff"
	EvidenceChecklist EvidenceKind = "checklist"
	EvidenceArtifact  EvidenceKind = "artifact"
)

type Evidence struct {
	Kind    EvidenceKind
	Ref     string
	Summary string
	Rules   []RuleCount
	Notes   []string
}

type ReceiptKey struct {
	Root   RootID
	Gate   GateID
	Commit GitHash
}

type Receipt struct {
	task      TaskID
	root      RootID
	gate      GateID
	subject   Subject
	verdict   ReceiptVerdict
	evidence  []Evidence
	startedAt time.Time
	endedAt   time.Time
	review    Review
}

func NewReceipt(task TaskID, gate GateID, subject Subject, verdict ReceiptVerdict, evidence []Evidence, startedAt, endedAt time.Time) (Receipt, error) {
	switch {
	case verdict != VerdictPass && verdict != VerdictFail:
		return Receipt{}, invalid("verdict", "is not pass or fail")
	case endedAt.Before(startedAt):
		return Receipt{}, invalid("ended_at", "is before the start")
	case len(evidence) > maxEvidenceItems:
		return Receipt{}, invalid("evidence", "has too many entries")
	}
	for _, e := range evidence {
		if e.Kind != EvidenceDiff && e.Kind != EvidenceChecklist && e.Kind != EvidenceArtifact {
			return Receipt{}, invalid("evidence", "has an unknown kind")
		}
		if len(e.Ref) > maxEvidenceRef || utf8.RuneCountInString(e.Summary) > maxEvidenceNote || strings.ContainsRune(e.Summary, 0) {
			return Receipt{}, invalid("evidence", "has a reference or summary that is too long")
		}
		if len(e.Rules) > maxEvidenceRules || slices.ContainsFunc(e.Rules, func(r RuleCount) bool { return r.Count < 0 || r.Rule == "" }) {
			return Receipt{}, invalid("evidence", "has rule counts that are not valid")
		}
		if len(e.Notes) > maxEvidenceNotes || slices.ContainsFunc(e.Notes, func(n string) bool {
			return n == "" || utf8.RuneCountInString(n) > maxEvidenceNote || strings.ContainsRune(n, 0)
		}) {
			return Receipt{}, invalid("evidence", "has notes that are not valid")
		}
	}
	return Receipt{task: task, gate: gate, subject: subject, verdict: verdict, evidence: cloneEvidence(evidence), startedAt: startedAt, endedAt: endedAt}, nil
}

func (r Receipt) Task() TaskID { return r.task }

func (r Receipt) In(root RootID) Receipt {
	r.root = root
	return r
}

func (r Receipt) Root() RootID { return r.root }

func (r Receipt) On(d Delivery) bool { return r.subject == d.Of(r.root) }

func (r Receipt) Gate() GateID { return r.gate }

func (r Receipt) Subject() Subject { return r.subject }

func (r Receipt) Verdict() ReceiptVerdict { return r.verdict }

func (r Receipt) Evidence() []Evidence { return cloneEvidence(r.evidence) }

func cloneEvidence(evidence []Evidence) []Evidence {
	out := slices.Clone(evidence)
	for i := range out {
		out[i].Rules = slices.Clone(out[i].Rules)
		out[i].Notes = slices.Clone(out[i].Notes)
	}
	return out
}

func (r Receipt) Review() Review { return r.review }

func (r Receipt) StartedAt() time.Time { return r.startedAt }

func (r Receipt) EndedAt() time.Time { return r.endedAt }

func (r Receipt) Key() ReceiptKey {
	return ReceiptKey{Root: r.root, Gate: r.gate, Commit: r.subject.commit}
}

func (r Receipt) ID() string {
	lists := [][]string{{
		r.task.String(), r.gate.text, r.subject.commit.hex, r.subject.tree.hex, string(r.verdict),
		r.startedAt.UTC().Format(time.RFC3339Nano), r.endedAt.UTC().Format(time.RFC3339Nano),
	}}
	if r.root != "" {
		lists = append(lists, []string{"root", r.root.String()})
	}
	for _, e := range r.evidence {
		lists = append(lists, []string{string(e.Kind), e.Ref, e.Summary})
		if len(e.Rules) > 0 {
			rules := []string{"rules"}
			for _, rule := range e.Rules {
				rules = append(rules, string(rule.Rule), strconv.Itoa(rule.Count))
			}
			lists = append(lists, rules)
		}
		if len(e.Notes) > 0 {
			lists = append(lists, append([]string{"notes"}, e.Notes...))
		}
	}
	if r.review.verdict != "" {
		lists = append(lists, []string{r.review.Summary()})
	}
	return "sha256:" + digest(lists...)
}

func (r Receipt) Recorded() ReceiptRecorded {
	return ReceiptRecorded{
		TaskID: r.task, ReceiptID: r.ID(), Root: r.root, Gate: r.gate.text,
		Commit: r.subject.commit.hex, Verdict: r.verdict, At: r.endedAt,
	}
}
