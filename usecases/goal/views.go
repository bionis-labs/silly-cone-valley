package goal

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type PlanItemView struct {
	Key           string
	Title         string
	Objective     string
	Criteria      []string
	Constraints   []string
	Scope         []string
	Size          string
	Role          string
	Kind          string
	DependsOn     []string
	DependsOnKeys []string
	Task          string
	Review        task.ReviewLevelView
}

type TeamNeedView struct {
	Role   string
	Count  int
	Reason string
}

type PlanView struct {
	Rationale string
	Items     []PlanItemView
	TeamNeeds []TeamNeedView
}

type TaskProgress struct {
	Task      string
	Key       string
	Title     string
	State     string
	Persona   string
	Kind      string
	Attempts  int
	Attention string
	Record    string
}

const (
	PlanWaitPersona = "persona_busy"
	PlanWaitSlots   = "slots_full"
	PlanWaitPaused  = "lane_paused"
	PlanWaitRuntime = "runtime_unusable"
	PlanWaitAnswer  = "answer"
)

type GoalView struct {
	ID          string
	Project     string
	Brief       string
	State       string
	Branch      string
	RootBase    string
	Problem     string
	Note        string
	Answer      string
	Answered    bool
	Plan        PlanView
	Tasks       []TaskProgress
	Total       int
	Merged      int
	Cancelled   int
	Landings    []task.LandingView
	ShipRoots   []string
	FolderRoots []string
	Published   bool
	PlanWait    string
	PullRequest string
	Issue       domain.IssueRef
	Existing    bool
	ShipFailure string
	Schedule    string
	Auto        AutoApprovalView
	Amendment   *AmendmentView
}

type DroppedTaskView struct {
	Key   string
	Title string
	Task  string
}

type AmendmentView struct {
	Reason  string
	Brief   string
	Added   []PlanItemView
	Dropped []DroppedTaskView
}

type AutoApprovalView struct {
	Checked    bool
	Reason     string
	HeldUntil  time.Time
	ApprovedBy string
	Note       string
}

func (s *Service) view(ctx context.Context, g domain.Goal) (GoalView, error) {
	tasks, err := s.loadTasks(ctx, g)
	if err != nil {
		return GoalView{}, err
	}
	return s.viewWithWait(g, tasks), nil
}

func (s *Service) viewWithWait(g domain.Goal, tasks map[domain.TaskID]domain.Task) GoalView {
	v := viewOf(g, tasks)
	v.PlanWait = s.planWait(g.ID())
	if s.ships != nil {
		v.ShipFailure = s.ships.ShipFailure(g.ID())
	}
	return v
}

func (s *Service) loadTasks(ctx context.Context, g domain.Goal) (map[domain.TaskID]domain.Task, error) {
	tasks := make(map[domain.TaskID]domain.Task, len(g.Tasks()))
	for _, id := range g.Tasks() {
		t, err := s.store.GetTask(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		tasks[id] = t
	}
	return tasks, nil
}

func shipRoots(g domain.Goal, tasks map[domain.TaskID]domain.Task) []string {
	return changedRoots(g, tasks, false)
}

func folderRoots(g domain.Goal, tasks map[domain.TaskID]domain.Task) []string {
	return changedRoots(g, tasks, true)
}

func changedRoots(g domain.Goal, tasks map[domain.TaskID]domain.Task, inFolder bool) []string {
	changed := map[domain.RootID]bool{}
	var order []domain.RootID
	for _, id := range g.Tasks() {
		t, found := tasks[id]
		if !found || t.State() != domain.TaskStateDone || !t.Kind().InRepository() {
			continue
		}
		for _, d := range t.Delivery().Roots() {
			if _, seen := changed[d.Root]; !seen {
				order = append(order, d.Root)
			}
			changed[d.Root] = changed[d.Root] || d.Changed() && d.InFolder() == inFolder
		}
	}
	var roots []string
	for _, id := range order {
		if changed[id] {
			roots = append(roots, id.String())
		}
	}
	return roots
}

func viewOf(g domain.Goal, tasks map[domain.TaskID]domain.Task) GoalView {
	plan := g.Plan()
	view := GoalView{
		ID: g.ID().String(), Project: g.ProjectID().String(), Brief: g.Brief().String(), State: string(g.State()), Branch: g.Branch().String(),
		RootBase: g.RootBase().String(), Problem: g.Problem(), Note: g.SendBackNote(), Answer: g.Answer(), Answered: g.Answered(), Plan: PlanView{Rationale: plan.Rationale(), Items: []PlanItemView{}, TeamNeeds: teamNeedViews(plan)}, Tasks: []TaskProgress{},
		Landings: task.ViewOfLandings(g.Landings()), ShipRoots: shipRoots(g, tasks), FolderRoots: folderRoots(g, tasks), Published: g.Published(), PullRequest: g.PullTarget().Address(), Issue: g.Issue(), Schedule: g.Schedule().String(),
		Auto: AutoApprovalView{
			Checked: g.AutoApprovalCheck().Checked(), Reason: g.AutoApprovalCheck().Reason(), HeldUntil: g.HeldUntil(), ApprovedBy: string(g.ApprovedBy()), Note: g.ApprovalNote(),
		},
	}
	items := plan.Items()
	titles := make(map[domain.PlanKey]string, len(items))
	for _, item := range items {
		titles[item.Key()] = item.Contract().Title().String()
	}
	ids := g.Tasks()
	for i, item := range items {
		entry := planItemView(item, titles)
		if i < len(ids) {
			entry.Task = ids[i].String()
		}
		view.Plan.Items = append(view.Plan.Items, entry)
	}
	for i, id := range ids {
		t, found := tasks[id]
		if !found {
			continue
		}
		progress := TaskProgress{
			Task: id.String(), Title: t.Contract().Title().String(), State: string(t.State()), Persona: t.Persona().String(), Kind: t.Kind().String(), Attempts: t.Attempts(),
			Attention: task.ViewOfTask(t).Attention, Record: t.Record().String(),
		}
		if i < len(items) {
			progress.Key = items[i].Key().String()
		}
		view.Tasks = append(view.Tasks, progress)
		switch t.State() {
		case domain.TaskStateDone:
			view.Merged++
		case domain.TaskStateCancelled:
			view.Cancelled++
		}
	}
	view.Total = len(view.Tasks)
	view.Amendment = amendmentView(g, titles)
	if g.State() == domain.GoalStateCancelled && view.Problem == "" {
		view.Problem = openAfterCancel(view.Tasks)
	}
	return view
}

func openAfterCancel(tasks []TaskProgress) string {
	var titles []string
	for _, t := range tasks {
		if state := domain.TaskState(t.State); !state.Terminal() {
			titles = append(titles, t.Title)
		}
	}
	switch len(titles) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("The goal is cancelled, but 1 of its tasks is still open: %s. Cancel the goal again to stop it.", titles[0])
	}
	shown := titles[:min(len(titles), 3)]
	more := ""
	if len(titles) > len(shown) {
		more = fmt.Sprintf(" and %d more", len(titles)-len(shown))
	}
	return fmt.Sprintf("The goal is cancelled, but %d of its tasks are still open: %s%s. Cancel the goal again to stop them.", len(titles), strings.Join(shown, ", "), more)
}

type GoalList struct {
	AsOf  uint64
	Goals []GoalView
}

func (s *Service) List(ctx context.Context) (GoalList, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return GoalList{}, err
	}
	byID := make(map[domain.TaskID]domain.Task, len(board.Tasks))
	for _, t := range board.Tasks {
		byID[t.ID()] = t
	}
	views := make([]GoalView, 0, len(board.Goals))
	for _, g := range board.Goals {
		views = append(views, s.viewWithWait(g, byID))
	}
	return GoalList{AsOf: board.AsOf, Goals: views}, nil
}

func planItemView(item domain.PlanItem, titles map[domain.PlanKey]string) PlanItemView {
	contract := item.Contract()
	entry := PlanItemView{
		Key: item.Key().String(), Title: contract.Title().String(), Objective: contract.Objective(), Constraints: contract.Constraints(),
		Size: item.Size().String(), Role: item.Role().String(), Kind: item.Kind().String(), Criteria: []string{}, DependsOn: []string{}, DependsOnKeys: []string{},
		Review: task.ViewOfReviewLevel(item.Review()),
	}
	for _, c := range contract.Criteria() {
		entry.Criteria = append(entry.Criteria, c.Text)
	}
	for _, p := range contract.Scope() {
		entry.Scope = append(entry.Scope, p.String())
	}
	for _, dep := range item.DependsOn() {
		entry.DependsOnKeys = append(entry.DependsOnKeys, dep.String())
		entry.DependsOn = append(entry.DependsOn, titles[dep])
	}
	return entry
}

func teamNeedViews(plan domain.Plan) []TeamNeedView {
	views := []TeamNeedView{}
	for _, need := range plan.TeamNeeds() {
		views = append(views, TeamNeedView{Role: need.Role().String(), Count: need.Count(), Reason: need.Reason()})
	}
	return views
}

func amendmentView(g domain.Goal, titles map[domain.PlanKey]string) *AmendmentView {
	a, waiting := g.Amendment()
	if !waiting {
		return nil
	}
	view := &AmendmentView{Reason: a.Reason(), Added: []PlanItemView{}, Dropped: []DroppedTaskView{}}
	if brief, changed := a.Brief(); changed {
		view.Brief = brief.String()
	}
	added := a.Added()
	known := make(map[domain.PlanKey]string, len(titles)+len(added))
	maps.Copy(known, titles)
	for _, item := range added {
		known[item.Key()] = item.Contract().Title().String()
	}
	for _, item := range added {
		view.Added = append(view.Added, planItemView(item, known))
	}
	for _, key := range a.Dropped() {
		id, _ := g.TaskOf(key)
		view.Dropped = append(view.Dropped, DroppedTaskView{Key: key.String(), Title: titles[key], Task: id.String()})
	}
	return view
}
