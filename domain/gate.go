package domain

import (
	"cmp"
	"slices"
	"strings"
)

const (
	maxGateIDLength  = 32
	guardGateName    = "guard"
	checklistName    = "checklist"
	artifactGateName = "artifact"
)

type GateKind string

const (
	GateDiffGuard GateKind = "diff_guard"
	GateChecklist GateKind = "checklist"
	GateReview    GateKind = "review"
	GateArtifact  GateKind = "artifact"
)

type GateID struct{ text string }

func ParseGateID(s string) (GateID, error) {
	if s == "" || len(s) > maxGateIDLength || strings.ContainsFunc(s, func(r rune) bool { return !isIDRune(r) }) {
		return GateID{}, invalid("gate_id", "must be 1 to 32 lowercase letters, digits or hyphens")
	}
	return GateID{text: s}, nil
}

func (id GateID) String() string { return id.text }

type Gate struct {
	id     GateID
	kind   GateKind
	target ArtifactTarget
	root   RootID
	guard  GuardSpec
	light  bool
	role   Role
	ask    string

	categories []string
}

func (g Gate) ID() GateID { return g.id }

func (g Gate) Kind() GateKind { return g.kind }

func (g Gate) Target() ArtifactTarget { return g.target }

func (g Gate) Categories() []string { return slices.Clone(g.categories) }

func (g Gate) Root() RootID { return g.root }

func (g Gate) Guard() GuardSpec { return g.guard }

func (g Gate) Light() bool { return g.light }

func (g Gate) Role() Role { return g.role }

func (g Gate) Ask() string { return g.ask }

func (g Gate) ParseVerdict(in VerdictInput) (Review, error) {
	review, err := ParseVerdict(in, g.categories)
	if err != nil || !g.light || review.verdict != ReviewChangesRequested {
		return review, err
	}
	if !slices.ContainsFunc(review.findings, func(f Finding) bool { return f.Severity != SeverityMinor }) {
		return Review{}, invalid("findings", "a light review asks for changes only for a blocker or a major finding; approve and list the minor ones in the approval")
	}
	return review, nil
}

type GateProfile struct{ gates []Gate }

var (
	reviewCategories = map[TaskKind][]string{
		KindCode:     {"correctness", "tests", "scope", "conflicts"},
		KindDocument: {"accuracy", "completeness", "scope", "conflicts"},
		KindResearch: {"sources", "labels", "question", "scope"},
	}
	lightReviewCategories = map[TaskKind][]string{
		KindCode:     {"correctness", "scope"},
		KindDocument: {"accuracy", "scope"},
		KindResearch: {"sources", "question"},
	}
)

func (p Project) Profile(kind TaskKind, review ReviewChoice) GateProfile {
	return ProfileFor(kind, p.RootsFor(kind), review)
}

func ProfileFor(kind TaskKind, roots []Root, review ReviewChoice) GateProfile {
	kind = cmp.Or(kind, KindCode)
	p := checksFor(kind, roots)
	p.gates = append(p.gates, reviewGates(kind, review)...)
	return p
}

func reviewGates(kind TaskKind, review ReviewChoice) []Gate {
	kind = cmp.Or(kind, KindCode)
	var gates []Gate
	switch review.Level() {
	case ReviewNone:
	case ReviewLight:
		gates = append(gates, Gate{id: GateID{text: reviewGateName}, kind: GateReview, role: RoleReviewer, light: true, categories: lightReviewCategories[kind]})
	default:
		gates = append(gates, Gate{id: GateID{text: reviewGateName}, kind: GateReview, role: RoleReviewer, categories: reviewCategories[kind]})
	}
	if kind == KindResearch {
		return gates
	}
	for _, c := range review.consults {
		gates = append(gates, c.gate())
	}
	return gates
}

func checksFor(kind TaskKind, roots []Root) GateProfile {
	if kind == KindResearch {
		return GateProfile{gates: []Gate{
			{id: GateID{text: guardGateName}, kind: GateDiffGuard, guard: GuardSpec{reportOnly: true}},
			{id: GateID{text: checklistName}, kind: GateChecklist},
			{id: GateID{text: artifactGateName}, kind: GateArtifact, target: ArtifactResearch},
		}}
	}
	document := kind == KindDocument
	rootOf := func(r Root) RootID {
		if len(roots) < 2 {
			return ""
		}
		return r.id
	}
	var p GateProfile
	for _, r := range roots {
		p.gates = append(p.gates, Gate{id: GateID{text: guardGateName}, kind: GateDiffGuard, root: rootOf(r), guard: projectGuard(document)})
	}
	p.gates = append(p.gates, Gate{id: GateID{text: checklistName}, kind: GateChecklist})
	for _, r := range roots {
		if document && !r.IsFolder() {
			p.gates = append(p.gates, Gate{id: GateID{text: artifactGateName}, kind: GateArtifact, target: ArtifactMarkdown, root: rootOf(r)})
		}
	}
	return p
}

func (p GateProfile) Gates() []Gate { return slices.Clone(p.gates) }

type JudgementOutcome string

const (
	JudgementPassed  JudgementOutcome = "passed"
	JudgementFailed  JudgementOutcome = "failed"
	JudgementPending JudgementOutcome = "pending"
)

type Judgement struct {
	Outcome JudgementOutcome
	Gate    GateID
}

func (p GateProfile) Judge(delivery Delivery, receipts []Receipt) Judgement {
	for _, g := range p.gates {
		subject := delivery.Of(g.root)
		if subject == (Subject{}) {
			continue
		}
		found := LatestReceipt(receipts, ReceiptKey{Root: g.root, Gate: g.id, Commit: subject.commit})
		if found == nil && g.ask != "" {
			found = approvedBefore(receipts, g)
		}
		switch {
		case found == nil:
			return Judgement{Outcome: JudgementPending, Gate: g.id}
		case found.verdict != VerdictPass:
			return Judgement{Outcome: JudgementFailed, Gate: g.id}
		}
	}
	return Judgement{Outcome: JudgementPassed}
}

func approvedBefore(receipts []Receipt, g Gate) *Receipt {
	for i := range receipts {
		if r := &receipts[i]; r.root == g.root && r.gate == g.id && r.verdict == VerdictPass {
			return r
		}
	}
	return nil
}

func LatestReceipt(receipts []Receipt, key ReceiptKey) *Receipt {
	var latest *Receipt
	for i := range receipts {
		r := &receipts[i]
		if r.Key() == key && (latest == nil || r.endedAt.After(latest.endedAt)) {
			latest = r
		}
	}
	return latest
}
