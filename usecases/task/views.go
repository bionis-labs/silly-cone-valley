package task

import (
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type ProjectView struct {
	ID           string
	Name         string
	AutoApproval domain.AutoApprovalSettingsInput
	LastCheck    *PlanCheckView
	Roots        []RootView
}

type RootView struct {
	ID     string
	Kind   string
	Path   string
	Branch string
}

type PlanCheckView struct {
	GoalID     string
	Brief      string
	State      string
	Qualified  bool
	Reason     string
	Held       bool
	ApprovedBy string
}

type CriterionView struct {
	ID   string
	Text string
}

type ChecklistView struct {
	Criterion string
	Met       bool
	Evidence  string
}

type TaskView struct {
	ID          string
	ProjectID   string
	Title       string
	Objective   string
	Criteria    []CriterionView
	Constraints []string
	Scope       []string
	State       string
	Persona     string
	Run         string
	Attempts    int
	Branch      string
	Blocker     string
	Frozen      string
	Bases       []RootCommitView
	Commit      string
	Delivery    []DeliveryView
	Landings    []LandingView
	Checklist   []ChecklistView
	Attention   string
	Goal        string
	Deps        []string
	Role        string
	Kind        string
	Size        string
	WorkType    string
	Owner       string
	Stalled     string
	Merge       string
	Record      string
	CommentsTo  string
	Review      ReviewLevelView
	StateSince  time.Time
}

type ReviewLevelView struct {
	Level    string
	By       string
	Reason   string
	Consults []ConsultView
}

type ConsultView struct {
	Role string
	Ask  string
}

func ViewOfReviewLevel(c domain.ReviewChoice) ReviewLevelView {
	view := ReviewLevelView{Level: c.Level().String(), By: string(c.By()), Reason: c.Reason()}
	for _, consult := range c.Consults() {
		view.Consults = append(view.Consults, ConsultView{Role: consult.Role().String(), Ask: consult.Ask()})
	}
	return view
}

type RootCommitView struct {
	Root   string
	Commit string
}

type DeliveryView struct {
	Root    string
	Commit  string
	Tree    string
	Changes *domain.FolderChanges
}

type LandingView struct {
	Root        string
	Branch      string
	Pushed      bool
	PullRequest string
	Compare     string
}

func ViewOfLandings(landings []domain.RootLanding) []LandingView {
	views := make([]LandingView, 0, len(landings))
	for _, l := range landings {
		views = append(views, LandingView{Root: l.Root.String(), Branch: l.Landing.Branch().String(), Pushed: l.Landing.Pushed(), PullRequest: l.Landing.PullRequest(), Compare: l.Landing.Compare()})
	}
	return views
}

func deliveryView(r domain.RootSubject) DeliveryView {
	view := DeliveryView{Root: r.Root.String(), Commit: r.Subject.Commit().String(), Tree: r.Subject.Tree().String()}
	if r.InFolder() {
		view.Changes = &r.Changes
	}
	return view
}

func ViewOfDelivery(d domain.Delivery) []DeliveryView {
	views := make([]DeliveryView, 0, len(d.Roots()))
	for _, r := range d.Roots() {
		views = append(views, deliveryView(r))
	}
	return views
}

func ViewOfRootCommits(list []domain.RootCommit) []RootCommitView {
	views := make([]RootCommitView, 0, len(list))
	for _, c := range list {
		views = append(views, RootCommitView{Root: c.Root.String(), Commit: c.Commit.String()})
	}
	return views
}

type EvidenceView struct {
	Kind    string
	Ref     string
	Summary string
	Notes   []string
}

type CitationView struct {
	Path  string
	Line  int
	Quote string
}

type CategoryResultView struct {
	Category string
	Result   string
	Evidence []CitationView
}

type FindingView struct {
	Severity string
	Category string
	Path     string
	Line     int
	Text     string
	Fix      string
}

type ReviewReceiptView struct {
	Reviewer   string
	Verdict    string
	Categories []CategoryResultView
	Findings   []FindingView
	Dropped    int
	Reasoning  string
}

type ReceiptView struct {
	ID        string
	Root      string
	Gate      string
	Verdict   string
	Commit    string
	StartedAt time.Time
	EndedAt   time.Time
	Evidence  []EvidenceView
	Review    *ReviewReceiptView
}

type ClaimPatternsView struct {
	First  string
	Second string
}

type ClaimView struct {
	First    string
	Second   string
	Patterns []ClaimPatternsView
	More     int
}

type ClaimsView struct {
	Overlaps []ClaimView
	TooMany  bool
}

func ViewOfClaims(report domain.ClaimsReport) ClaimsView {
	view := ClaimsView{Overlaps: []ClaimView{}, TooMany: report.TooMany}
	for _, o := range report.Overlaps {
		claim := ClaimView{First: o.First.String(), Second: o.Second.String(), Patterns: []ClaimPatternsView{}, More: o.More}
		for _, pair := range o.Pairs {
			claim.Patterns = append(claim.Patterns, ClaimPatternsView{First: pair.First.String(), Second: pair.Second.String()})
		}
		view.Overlaps = append(view.Overlaps, claim)
	}
	return view
}

type BoardView struct {
	AsOf     uint64
	Projects []ProjectView
	Tasks    []TaskView
}

type ReviewView struct {
	Commit    string
	Files     []FileStat
	Text      string
	Truncated bool
}

type ImageView struct {
	Type  string
	Bytes []byte
}

const (
	AttentionBlocked = "blocked"
	AttentionFrozen  = "frozen"
	AttentionApprove = "approve"
	AttentionStalled = "stalled"
)

func ViewOfProject(p domain.Project, goals []domain.Goal) ProjectView {
	view := ProjectView{ID: p.ID().String(), Name: p.Name().String(), AutoApproval: p.AutoApproval().Input()}
	for _, r := range p.Roots() {
		view.Roots = append(view.Roots, RootView{ID: r.ID().String(), Kind: string(r.Kind()), Path: r.Repository().String(), Branch: r.Branch().String()})
	}
	var latest *domain.Goal
	for _, g := range goals {
		if g.ProjectID() != p.ID() || !g.AutoApprovalCheck().Checked() {
			continue
		}
		if latest == nil || !g.AutoApprovalCheckedAt().Before(latest.AutoApprovalCheckedAt()) {
			latest = &g
		}
	}
	if latest != nil {
		check := latest.AutoApprovalCheck()
		view.LastCheck = &PlanCheckView{
			GoalID: latest.ID().String(), Brief: latest.Brief().String(), State: string(latest.State()), Qualified: check.Qualifies(), Reason: check.Reason(),
			Held: latest.Held(), ApprovedBy: string(latest.ApprovedBy()),
		}
	}
	return view
}

func ViewOfTask(t domain.Task) TaskView {
	contract := t.Contract()
	view := TaskView{
		ID: t.ID().String(), ProjectID: t.ProjectID().String(), Title: contract.Title().String(), Objective: contract.Objective(),
		Criteria: []CriterionView{}, Constraints: contract.Constraints(), Scope: []string{}, State: string(t.State()),
		Persona: t.Persona().String(), Run: t.Run().String(), Attempts: t.Attempts(), Branch: t.Branch().String(),
		Blocker: t.Blocker(), Frozen: t.FrozenBecause(), Bases: ViewOfRootCommits(t.Pin().Bases()), Commit: t.Submitted().Commit().String(), Delivery: ViewOfDelivery(t.Delivery()), Landings: ViewOfLandings(t.Landings()),
		Checklist: []ChecklistView{}, Attention: attentionOf(t),
		Goal: t.GoalID().String(), Deps: []string{}, Kind: t.Kind().String(), Stalled: t.Stalled(), Merge: t.MergeReport(), Record: t.Record().String(),
	}
	view.Size, view.WorkType, view.Owner, view.Review = t.Size().String(), t.WorkType().String(), t.Owner().String(), ViewOfReviewLevel(t.Review())
	if t.InGoal() || t.Role() != domain.RoleBuilder {
		view.Role = t.Role().String()
	}
	for _, dep := range t.Deps() {
		view.Deps = append(view.Deps, dep.String())
	}
	if view.Constraints == nil {
		view.Constraints = []string{}
	}
	for _, c := range contract.Criteria() {
		view.Criteria = append(view.Criteria, CriterionView{ID: c.ID, Text: c.Text})
	}
	for _, p := range contract.Scope() {
		view.Scope = append(view.Scope, p.String())
	}
	for _, e := range t.Checklist().Entries() {
		view.Checklist = append(view.Checklist, ChecklistView{Criterion: e.Criterion, Met: e.Met, Evidence: e.Evidence})
	}
	return view
}

func attentionOf(t domain.Task) string {
	switch {
	case t.Blocked():
		return AttentionBlocked
	case t.State() == domain.TaskStateFrozen:
		return AttentionFrozen
	case t.Stalled() != "":
		return AttentionStalled
	case t.State() == domain.TaskStateVerified && !t.InGoal():
		return AttentionApprove
	}
	return ""
}

func ViewOfReceipt(r domain.Receipt) ReceiptView {
	view := ReceiptView{
		ID: r.ID(), Root: r.Root().String(), Gate: r.Gate().String(), Verdict: string(r.Verdict()), Commit: r.Subject().Commit().String(),
		StartedAt: r.StartedAt(), EndedAt: r.EndedAt(), Evidence: []EvidenceView{},
	}
	for _, e := range r.Evidence() {
		view.Evidence = append(view.Evidence, EvidenceView{Kind: string(e.Kind), Ref: e.Ref, Summary: e.Summary, Notes: e.Notes})
	}
	if review := r.Review(); review.Verdict() != "" {
		view.Review = viewOfReview(review)
	}
	return view
}

func viewOfReview(review domain.Review) *ReviewReceiptView {
	view := &ReviewReceiptView{Reviewer: review.Reviewer().String(), Verdict: string(review.Verdict()), Categories: []CategoryResultView{}, Findings: []FindingView{}, Dropped: review.Dropped(), Reasoning: review.Reasoning()}
	for _, c := range review.Results() {
		result := CategoryResultView{Category: c.Category, Result: string(c.Result), Evidence: []CitationView{}}
		for _, e := range c.Evidence {
			result.Evidence = append(result.Evidence, CitationView(e))
		}
		view.Categories = append(view.Categories, result)
	}
	for _, f := range review.Findings() {
		view.Findings = append(view.Findings, FindingView{Severity: string(f.Severity), Category: f.Category, Path: f.Path, Line: f.Line, Text: f.Text, Fix: f.Fix})
	}
	return view
}

type PullStates interface {
	Merged(address string) bool
}

func (s *Service) commentsTo(t domain.Task, g domain.Goal) string {
	route, err := t.CommentsRoute(g)
	if err != nil {
		return ""
	}
	if route == domain.CommentsToPullRequest && s.allMerged(t, g) {
		route = domain.CommentsToNewGoal
	}
	return string(route)
}

func (s *Service) allMerged(t domain.Task, g domain.Goal) bool {
	landings := t.Landings()
	if t.InGoal() {
		landings = g.Landings()
	}
	return s.pulls != nil && !slices.ContainsFunc(landings, func(l domain.RootLanding) bool {
		return l.Landing.PullRequest() != "" && !s.pulls.Merged(l.Landing.PullRequest())
	})
}
