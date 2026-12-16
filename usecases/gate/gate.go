package gate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	summaryRunes   = 480
	violationsKept = 5
)

var ErrReviewGate = errors.New("gate: a review gate is run by the reviewer, never by the gate service")

type Service struct {
	tree  Tree
	clock Clock
	facts Facts
}

func New(tree Tree, clock Clock) *Service {
	return &Service{tree: tree, clock: clock}
}

func (s *Service) WithFacts(facts Facts) *Service {
	s.facts = facts
	return s
}

type Job struct {
	Task    domain.Task
	Root    string
	InPlace bool
	Profile domain.GateProfile
	Subject domain.Subject
	Known   []domain.Receipt
	Roots   map[domain.RootID]Place
}

type Place struct {
	Repository string
	Subject    domain.Subject
	Base       domain.GitHash
	InPlace    bool
	Changes    domain.FolderChanges
}

func HomeJob(t domain.Task, p domain.Project) Job {
	home := p.Home()
	return Job{Task: t, Root: home.Repository().String(), InPlace: home.IsFolder(), Subject: t.Submitted(), Roots: TaskPlaces(t, p)}
}

func TaskPlaces(t domain.Task, p domain.Project) map[domain.RootID]Place {
	delivered := t.Delivery().Roots()
	if len(delivered) < 2 {
		return nil
	}
	places := map[domain.RootID]Place{}
	for _, d := range delivered {
		root, ok := p.Root(d.Root)
		if !ok || !d.Changed() {
			continue
		}
		repository := root.Repository()
		place := Place{Repository: repository.String(), Subject: d.Subject, Base: t.Pin().Base(d.Root)}
		if root.IsFolder() {
			place.InPlace, place.Changes = true, d.Changes
		}
		places[d.Root] = place
	}
	return places
}

func (j Job) placeOf(root domain.RootID) (Place, bool) {
	if root == "" {
		place := Place{Repository: j.Root, Subject: j.Subject, Base: j.Task.Pin().Base(""), InPlace: j.InPlace}
		if j.InPlace {
			place.Changes = j.Task.Delivery().ChangesOf("")
		}
		return place, true
	}
	place, ok := j.Roots[root]
	return place, ok
}

type run struct {
	job     Job
	changes map[domain.RootID][]domain.FileChange
	root    domain.RootID
	place   Place
}

func (s *Service) Run(ctx context.Context, job Job) ([]domain.Receipt, error) {
	if err := check(job); err != nil {
		return nil, err
	}
	r := &run{job: job, changes: map[domain.RootID][]domain.FileChange{}}
	var made []domain.Receipt
	for _, g := range job.Profile.Gates() {
		if g.Kind() == domain.GateReview {
			return made, nil
		}
		place, changed := job.placeOf(g.Root())
		if !changed {
			continue
		}
		r.root, r.place = g.Root(), place
		if known := domain.LatestReceipt(job.Known, domain.ReceiptKey{Root: g.Root(), Gate: g.ID(), Commit: place.Subject.Commit()}); known != nil {
			if known.Verdict() != domain.VerdictPass {
				return made, nil
			}
			continue
		}
		receipt, err := s.evaluate(ctx, r, g)
		if err != nil {
			return made, err
		}
		made = append(made, receipt)
		if receipt.Verdict() == domain.VerdictFail {
			return made, nil
		}
	}
	return made, nil
}

func check(job Job) error {
	switch {
	case job.Task.State() != domain.TaskStateVerifying:
		return fmt.Errorf("%w: a %s task has nothing to check", domain.ErrConflict, job.Task.State())
	case job.Subject != job.Task.Submitted():
		return fmt.Errorf("%w: the commit is not the one the task submitted", domain.ErrConflict)
	}
	for root, place := range job.Roots {
		if place.Subject != job.Task.Delivery().Of(root) {
			return fmt.Errorf("%w: the commit of the root %s is not the one the task submitted", domain.ErrConflict, root)
		}
	}
	return nil
}

func (s *Service) evaluate(ctx context.Context, r *run, g domain.Gate) (domain.Receipt, error) {
	started := s.clock.Now()
	var verdict domain.ReceiptVerdict
	var evidence []domain.Evidence
	var err error
	switch g.Kind() {
	case domain.GateDiffGuard:
		verdict, evidence, err = s.guard(ctx, r, g)
	case domain.GateChecklist:
		verdict, evidence = checklist(r.job.Task)
	case domain.GateArtifact:
		verdict, evidence, err = s.artifact(ctx, r, g.Target())
	case domain.GateReview:
		err = ErrReviewGate
	}
	if err != nil {
		return domain.Receipt{}, fmt.Errorf("gate %s: %w", g.ID(), err)
	}
	receipt, err := domain.NewReceipt(r.job.Task.ID(), g.ID(), r.place.Subject, verdict, evidence, started, s.clock.Now())
	return receipt.In(r.root), err
}

func (s *Service) guard(ctx context.Context, r *run, g domain.Gate) (domain.ReceiptVerdict, []domain.Evidence, error) {
	changes, err := s.changesOf(ctx, r)
	if err != nil {
		return "", nil, err
	}
	violations := domain.CheckDiff(g.Guard(), r.job.Task.Contract().Scope(), r.root, changes)
	evidence := domain.Evidence{Kind: domain.EvidenceDiff, Rules: domain.TallyGuard(g.Guard(), changes, violations), Notes: domain.GuardNotes(violations)}
	failing := slices.DeleteFunc(violations, func(v domain.Violation) bool { return !v.Fails() })
	if len(failing) == 0 {
		files := fmt.Sprintf("%d files", len(changes))
		if len(changes) == 1 {
			files = "1 file"
		}
		evidence.Summary = files + " changed, no violations"
		if len(evidence.Notes) > 0 {
			evidence.Summary = files + " changed, with notes for the reviewer"
		}
		return domain.VerdictPass, []domain.Evidence{evidence}, nil
	}
	lines := make([]string, 0, violationsKept+1)
	for i, v := range failing {
		if i == violationsKept {
			lines = append(lines, fmt.Sprintf("and %d more", len(failing)-violationsKept))
			break
		}
		lines = append(lines, strings.TrimSpace(fmt.Sprintf("%s %s: %s", v.Rule, domain.EchoPath(v.Path), v.Detail)))
	}
	evidence.Summary = clip(strings.Join(lines, "\n"))
	return domain.VerdictFail, []domain.Evidence{evidence}, nil
}

func checklist(task domain.Task) (domain.ReceiptVerdict, []domain.Evidence) {
	unmet := task.Checklist().Unmet()
	if len(unmet) == 0 {
		return domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceChecklist, Summary: "every criterion is marked met with evidence"}}
	}
	return domain.VerdictFail, []domain.Evidence{{Kind: domain.EvidenceChecklist, Summary: "not met: " + strings.Join(unmet, ", ")}}
}

func clip(s string) string {
	if utf8.RuneCountInString(s) <= summaryRunes {
		return s
	}
	return string([]rune(s)[:summaryRunes]) + "…"
}
