package land

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxBodyRunes    = 20000
	maxBodyBytes    = 60 << 10
	prEvidenceRunes = 500
)

type Service struct {
	repo     Repository
	personas task.Personas
	lander   task.Lander
	pulls    PullRequests
	targets  DeliveryTargets
	after    func(ctx context.Context, t domain.Task)
	env      task.Environment
	mu       sync.Mutex
	busy     map[domain.TaskID]struct{}
}

func New(repo Repository, lander task.Lander, env task.Environment) *Service {
	return &Service{repo: repo, lander: lander, env: env, busy: map[domain.TaskID]struct{}{}}
}

func (s *Service) WithPersonas(personas task.Personas) *Service {
	s.personas = personas
	return s
}

func (s *Service) WithPullRequests(pulls PullRequests) *Service {
	s.pulls = pulls
	return s
}

func (s *Service) WithDeliveryTargets(targets DeliveryTargets) *Service {
	s.targets = targets
	return s
}

func (s *Service) AfterLand(after func(ctx context.Context, t domain.Task)) *Service {
	s.after = after
	return s
}

type Result struct {
	Task task.TaskView
	Note string
}

func (s *Service) Approve(ctx context.Context, taskID string, target domain.DeliveryStage) (Result, error) {
	id, err := domain.ParseTaskID(taskID)
	if err != nil {
		return Result{}, err
	}
	if !s.claim(id) {
		return Result{}, fmt.Errorf("%w: this task is already being pushed", domain.ErrConflict)
	}
	defer s.release(id)
	current, err := s.repo.GetTask(ctx, id)
	if err != nil {
		return Result{}, err
	}
	landed := current.State() == domain.TaskStateDone && len(current.Landings()) > 0
	if current.State() != domain.TaskStateVerified && !landed {
		return Result{}, fmt.Errorf("%w: a %s task has nothing to push", domain.ErrConflict, current.State())
	}
	if current.InGoal() {
		return Result{}, fmt.Errorf("%w: a task of a goal is merged into its goal and shipped with it, not pushed alone", domain.ErrConflict)
	}
	if target == "" {
		target = s.deliveryTarget(ctx)
	}
	project, err := s.repo.GetProject(ctx, current.ProjectID())
	if err != nil {
		return Result{}, err
	}
	receipts, err := s.repo.Receipts(ctx, id)
	if err != nil {
		return Result{}, err
	}
	body := BuildBody(current, receipts, NamesOf(ctx, s.personas))
	ladder := Ladder{Lander: s.lander, Pulls: s.pulls}
	var landings []domain.RootLanding
	var notes []RootNote
	for _, d := range current.Delivery().Roots() {
		if !d.Changed() || d.InFolder() {
			continue
		}
		root, ok := project.Root(d.Root)
		if !ok {
			return Result{}, fmt.Errorf("%w: the root %s this task changed is no longer in the project, nothing more was pushed", domain.ErrConflict, d.Root)
		}
		step := Step{
			Current: domain.LandingIn(current.Landings(), d.Root), Branch: current.Branch(), Tip: KnownTip(d.Subject.Commit()),
			Request: task.LandRequest{Repository: root.Repository(), Task: id, Base: root.Branch(), Title: current.Contract().Title().String(), Body: body},
		}
		landing, note, err := ladder.Reach(ctx, step, target)
		if err != nil {
			return Result{}, fmt.Errorf("land: deliver the branch of the root %s: %w", d.Root, err)
		}
		landings = append(landings, domain.RootLanding{Root: d.Root, Landing: landing})
		notes = append(notes, RootNote{Root: d.Root, Note: note})
	}
	done, err := s.repo.UpdateTask(context.WithoutCancel(ctx), id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		if landed {
			return t.Deliver(landings, s.env.Now())
		}
		return t.Land(landings, s.env.Now())
	})
	if err != nil {
		return Result{}, err
	}
	if s.after != nil && !landed {
		s.after(context.WithoutCancel(ctx), done)
	}
	return Result{Task: task.ViewOfTask(done), Note: JoinNotes(notes)}, nil
}

func (s *Service) deliveryTarget(ctx context.Context) domain.DeliveryStage {
	if s.targets == nil {
		return domain.DefaultDeliveryTarget
	}
	return s.targets.DeliveryTarget(ctx)
}

func (s *Service) claim(id domain.TaskID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, taken := s.busy[id]; taken {
		return false
	}
	s.busy[id] = struct{}{}
	return true
}

func (s *Service) Hold(id domain.TaskID) (release func(), ok bool) {
	if !s.claim(id) {
		return nil, false
	}
	return func() { s.release(id) }, true
}

func (s *Service) release(id domain.TaskID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.busy, id)
}

type Names func(domain.PersonaID) string

func NamesOf(ctx context.Context, personas task.Personas) Names {
	return func(id domain.PersonaID) string {
		if personas == nil {
			return ""
		}
		persona, err := personas.Get(ctx, id)
		if err != nil {
			return ""
		}
		return persona.Name().String()
	}
}

func BuildBody(t domain.Task, receipts []domain.Receipt, names Names) string {
	var b strings.Builder
	contract := t.Contract()
	fmt.Fprintf(&b, "%s\n\nAcceptance criteria\n", contract.Objective())
	evidence := map[string]domain.ChecklistEntry{}
	for _, e := range t.Checklist().Entries() {
		evidence[e.Criterion] = e
	}
	for _, c := range contract.Criteria() {
		entry := evidence[c.ID]
		mark := " "
		if entry.Met {
			mark = "x"
		}
		fmt.Fprintf(&b, "- [%s] %s. %s: %s\n", mark, c.ID, c.Text, codeSpan(domain.ClipAtWord(domain.FirstLine(entry.Evidence), prEvidenceRunes)))
	}
	fmt.Fprintf(&b, "\nChecks on %s\n", shortDelivery(t.Delivery()))
	for _, r := range receipts {
		if !r.On(t.Delivery()) {
			continue
		}
		fmt.Fprintf(&b, "- %s\n", receiptLine(r))
	}
	fmt.Fprintf(&b, "%s\n", reviewLine(t, receipts, names))
	fmt.Fprintf(&b, "\nMade by %s in Silly-Cone Valley, task %s.\n", t.Persona(), t.ID())
	return domain.ClipRunes(b.String(), maxBodyRunes)
}

func BuildGoalBody(g domain.Goal, tasks []domain.Task, receipts map[domain.TaskID][]domain.Receipt, names Names) string {
	var b strings.Builder
	if g.Issue().IsZero() {
		fmt.Fprintf(&b, "%s\n", g.Brief())
	} else {
		b.WriteString(domain.FencedBlock(g.Brief().String()))
	}
	for i, t := range tasks {
		fmt.Fprintf(&b, "\nTask %d of %d: %s%s\n", i+1, len(tasks), codeSpan(t.Contract().Title().String()), kindNote(t))
		fmt.Fprintf(&b, "Checks on %s\n", shortDelivery(t.Delivery()))
		for _, r := range receipts[t.ID()] {
			if r.On(t.Delivery()) {
				fmt.Fprintf(&b, "- %s\n", receiptLine(r))
			}
		}
		fmt.Fprintln(&b, reviewLine(t, receipts[t.ID()], names))
		fmt.Fprintln(&b, outcomeLine(g, t))
	}
	fmt.Fprintf(&b, "\nMade in Silly-Cone Valley, goal %s.\n", g.ID())
	return domain.ClipRunes(b.String(), maxBodyRunes)
}

func EndBody(body, line string) string {
	room := maxBodyBytes - len(line) - len("\n\n\n")
	if len(body) > room {
		body = strings.ToValidUTF8(body[:room], "")
	}
	return strings.TrimRight(body, "\n") + "\n\n" + line + "\n"
}

func outcomeLine(g domain.Goal, t domain.Task) string {
	switch {
	case t.State() != domain.TaskStateDone:
		return fmt.Sprintf("Not merged: the task is %s.", t.State())
	case t.Kind().InRepository():
		return fmt.Sprintf("Merged into %s.", g.Branch())
	}
	return fmt.Sprintf("Published to Records as %s. It is not part of this branch.", codeSpan(t.Record().String()))
}

var choosers = map[domain.ReviewChooser]string{
	domain.ChosenByHost:    "the host's choice",
	domain.ChosenByBuilder: "the builder asked for it",
	domain.ChosenByEngine:  "the engine raised it",
	domain.ChosenByOwner:   "the owner's choice",
}

func reviewLine(t domain.Task, receipts []domain.Receipt, names Names) string {
	choice := t.Review()
	level := choice.Level().String()
	who, chosen := choosers[choice.By()]
	by := reviewerOf(t, receipts, names)
	detail := ""
	switch {
	case !chosen:
	case choice.Reason() == "":
		if by == "" {
			detail = who
		}
	default:
		detail = who + ": " + codeSpan(choice.Reason())
	}
	if by != "" {
		level += ", by " + by
	}
	if detail == "" {
		return "Review: " + level + "."
	}
	return "Review: " + level + " (" + detail + ")."
}

func reviewerOf(t domain.Task, receipts []domain.Receipt, names Names) string {
	for _, r := range slices.Backward(receipts) {
		if r.Gate().String() != "review" || r.Review().Reviewer() == "" || !r.On(t.Delivery()) {
			continue
		}
		if names == nil {
			return "a reviewer"
		}
		if name := names(r.Review().Reviewer()); name != "" {
			return name
		}
		return "a reviewer"
	}
	return ""
}

func kindNote(t domain.Task) string {
	if t.Kind() == domain.KindCode {
		return ""
	}
	return " (" + t.Kind().String() + ")"
}

func shortDelivery(d domain.Delivery) string {
	roots := d.Roots()
	if len(roots) < 2 {
		return short(d.Subject().Commit())
	}
	parts := make([]string, 0, len(roots))
	for _, r := range roots {
		switch {
		case r.InFolder():
			parts = append(parts, r.Root.String()+" changed in place")
		case r.Changed():
			parts = append(parts, r.Root.String()+" "+short(r.Subject.Commit()))
		default:
			parts = append(parts, r.Root.String()+" unchanged")
		}
	}
	return strings.Join(parts, ", ")
}

type RootNote struct {
	Root domain.RootID
	Note string
}

func JoinNotes(notes []RootNote) string {
	var parts []string
	for _, n := range notes {
		switch {
		case n.Note == "":
		case len(notes) > 1:
			parts = append(parts, n.Root.String()+": "+n.Note)
		default:
			parts = append(parts, n.Note)
		}
	}
	return strings.Join(parts, " ")
}

func receiptLine(r domain.Receipt) string {
	name := r.Gate().String()
	if r.Root() != "" {
		name = r.Root().String() + " " + name
	}
	line := fmt.Sprintf("%s: %s", name, r.Verdict())
	if first := firstEvidence(r); first != "" {
		line += " (" + codeSpan(first) + ")"
	}
	return line
}

func codeSpan(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	longest, run := 0, 0
	for _, r := range s {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return fence + s + fence
}

func firstEvidence(r domain.Receipt) string {
	for _, e := range r.Evidence() {
		if line := domain.FirstLine(e.Summary); line != "" {
			return line
		}
	}
	return ""
}

func short(h domain.GitHash) string {
	if s := h.String(); len(s) > 12 {
		return s[:12]
	}
	return h.String()
}
