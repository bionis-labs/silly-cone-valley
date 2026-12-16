package standup

import (
	"context"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const historyPage = 500

type PersonaReader interface {
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
}

type ReasonReader interface {
	Reasons(ctx context.Context) map[domain.TaskID]schedule.Reason
}

type Histories interface {
	GoalHistory(ctx context.Context, id domain.GoalID, after uint64, limit int) ([]feed.Entry, error)
	TaskHistory(ctx context.Context, id domain.TaskID, after uint64, limit int) ([]feed.Entry, error)
}

type GoalReader interface {
	List(ctx context.Context) (goal.GoalList, error)
	Detail(ctx context.Context, id string) (goal.Detail, error)
}

type TaskReader interface {
	Board(ctx context.Context) (task.BoardView, error)
	Receipts(ctx context.Context, id string) ([]task.ReceiptView, error)
}

type RunReader interface {
	Snapshot(ctx context.Context) (run.DeskView, error)
	Usage(ctx context.Context, since time.Time) (run.UsageView, error)
}

type RosterReader interface {
	List(ctx context.Context) (roster.RosterView, error)
}

type Sources struct {
	Goals     GoalReader
	Tasks     TaskReader
	Runs      RunReader
	Roster    RosterReader
	Personas  PersonaReader
	Reasons   ReasonReader
	Histories Histories
}

type gathering struct {
	goals   goal.GoalList
	board   task.BoardView
	reasons map[domain.TaskID]schedule.Reason
	names   map[string]string
	hosts   []string
}

func (s Sources) Gather(ctx context.Context, w Window) (Gathered, error) {
	src, err := s.sources(ctx)
	if err != nil {
		return Gathered{}, err
	}
	var out Gathered
	if out.Needs, err = s.needs(ctx, src); err != nil {
		return Gathered{}, err
	}
	if out.Shipped, err = s.shipped(ctx, src, w); err != nil {
		return Gathered{}, err
	}
	out.Progress, out.Risks = progressAndRisks(src)
	if out.Usage, err = s.usage(ctx, w); err != nil {
		return Gathered{}, err
	}
	return out, nil
}

func (s Sources) sources(ctx context.Context) (gathering, error) {
	goals, err := s.Goals.List(ctx)
	if err != nil {
		return gathering{}, err
	}
	board, err := s.Tasks.Board(ctx)
	if err != nil {
		return gathering{}, err
	}
	team, err := s.Roster.List(ctx)
	if err != nil {
		return gathering{}, err
	}
	src := gathering{goals: goals, board: board, reasons: s.Reasons.Reasons(ctx), names: map[string]string{}}
	for _, p := range team.Personas {
		src.names[p.ID] = p.Name
		if p.Role == string(domain.RoleHost) {
			src.hosts = append(src.hosts, p.ID)
		}
	}
	for _, p := range team.Hirable {
		if p.Dismissed {
			src.names[p.ID] = p.Name
		}
	}
	return src, nil
}

func (s Sources) needs(ctx context.Context, src gathering) ([]Need, error) {
	var needs []Need
	for _, g := range src.goals.Goals {
		switch domain.GoalState(g.State) {
		case domain.GoalStatePlanning:
			if g.Problem != "" {
				needs = append(needs, Need{Kind: NeedReplan, ID: g.ID, Title: domain.FirstLine(g.Brief), Detail: g.Problem})
			}
		case domain.GoalStateProposed:
			needs = append(needs, Need{Kind: NeedPlan, ID: g.ID, Title: domain.FirstLine(g.Brief)})
		case domain.GoalStateReadyToShip:
			needs = append(needs, Need{Kind: NeedPushGoal, ID: g.ID, Title: domain.FirstLine(g.Brief)})
		}
	}
	for _, t := range src.board.Tasks {
		if need, ok := taskNeed(t, src.reasons[domain.TaskID(t.ID)]); ok {
			needs = append(needs, need)
		}
	}
	desk, err := s.Runs.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range desk.Runs {
		for _, a := range r.Approvals {
			needs = append(needs, Need{At: a.OpenedAt, Kind: NeedApproval, ID: a.ID, Title: a.Tool, Persona: src.names[r.PersonaID]})
		}
	}
	for _, id := range src.hosts {
		host, err := s.Personas.Get(ctx, domain.PersonaID(id))
		if err != nil {
			return nil, err
		}
		for _, g := range host.Suggestions() {
			by := id
			if g.From != "" {
				by = g.From.String()
			}
			needs = append(needs, Need{At: g.At, Kind: NeedSuggestion, ID: g.ID.String(), Title: g.Brief.String(), Persona: src.names[by]})
		}
	}
	return needs, nil
}

func taskNeed(t task.TaskView, reason schedule.Reason) (Need, bool) {
	if domain.TaskState(t.State).Terminal() {
		return Need{}, false
	}
	need := Need{ID: t.ID, Title: t.Title}
	switch {
	case t.Attention == task.AttentionApprove:
		need.Kind = NeedPushTask
	case t.Attention == task.AttentionBlocked:
		need.Kind, need.Detail = NeedBlocked, t.Blocker
	case t.Attention == task.AttentionFrozen:
		need.Kind, need.Detail = NeedFrozen, t.Frozen
	case reason.NeedsYou:
		need.Kind, need.Detail = NeedWaiting, reason.Text
	default:
		return Need{}, false
	}
	return need, true
}

func progressAndRisks(src gathering) ([]Progress, []Risk) {
	var progress []Progress
	var risks []Risk
	for _, g := range src.goals.Goals {
		if state := domain.GoalState(g.State); state == domain.GoalStatePlanning && g.Problem == "" || state == domain.GoalStateRunning {
			research, published := researchOf(g.Tasks)
			progress = append(progress, Progress{Goal: true, ID: g.ID, Title: domain.FirstLine(g.Brief), State: g.State, Done: g.Merged, Published: published, Research: research, Cancelled: g.Cancelled, Total: g.Total})
		}
	}
	for _, t := range src.board.Tasks {
		state := domain.TaskState(t.State)
		if state == domain.TaskStateActive || state == domain.TaskStateVerifying {
			progress = append(progress, Progress{ID: t.ID, Title: t.Title, State: t.State, Persona: src.names[t.Persona], Attempt: t.Attempts})
		}
		if risk, ok := taskRisk(t, state); ok {
			risks = append(risks, risk)
		}
	}
	return progress, risks
}

func researchOf(tasks []goal.TaskProgress) (live, published int) {
	for _, t := range tasks {
		if t.Kind != string(domain.KindResearch) || domain.TaskState(t.State) == domain.TaskStateCancelled {
			continue
		}
		live++
		if domain.TaskState(t.State) == domain.TaskStateDone {
			published++
		}
	}
	return live, published
}

func taskRisk(t task.TaskView, state domain.TaskState) (Risk, bool) {
	switch {
	case state.Terminal():
		return Risk{}, false
	case t.Stalled != "":
		return Risk{Kind: RiskStalled, ID: t.ID, Title: t.Title, Detail: t.Stalled}, true
	case t.Attempts >= 2 && slices.Contains([]domain.TaskState{domain.TaskStateReady, domain.TaskStateActive, domain.TaskStateVerifying, domain.TaskStateChangesRequested}, state):
		return Risk{Kind: RiskRetry, ID: t.ID, Title: t.Title, Attempt: t.Attempts}, true
	}
	return Risk{}, false
}

func (s Sources) shipped(ctx context.Context, src gathering, w Window) ([]Delivery, error) {
	var out []Delivery
	for _, g := range src.goals.Goals {
		if domain.GoalState(g.State) != domain.GoalStateShipped {
			continue
		}
		at, found, err := s.shippedAt(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		if !found || !within(at, w) {
			continue
		}
		delivery, err := s.goalDelivery(ctx, g, at)
		if err != nil {
			return nil, err
		}
		out = append(out, delivery)
	}
	for _, t := range src.board.Tasks {
		if t.Goal != "" || domain.TaskState(t.State) != domain.TaskStateDone {
			continue
		}
		at, found, err := s.landedAt(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		if !found || !within(at, w) {
			continue
		}
		receipts, err := s.Tasks.Receipts(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, Delivery{
			At: at, ID: t.ID, Title: t.Title, Branch: t.Branch, Landings: landingsOf(t.Landings),
			Tasks: []DeliveredTask{{ID: t.ID, Title: t.Title, Receipts: receiptsOf(latestAt(receipts, t.Commit))}},
		})
	}
	return out, nil
}

func landingsOf(views []task.LandingView) []Landing {
	var out []Landing
	for _, v := range views {
		out = append(out, Landing{Root: v.Root, PullRequest: v.PullRequest, Compare: v.Compare})
	}
	return out
}

func within(at time.Time, w Window) bool { return !at.Before(w.Since) && !at.After(w.Until) }

func (s Sources) goalDelivery(ctx context.Context, g goal.GoalView, at time.Time) (Delivery, error) {
	detail, err := s.Goals.Detail(ctx, g.ID)
	if err != nil {
		return Delivery{}, err
	}
	delivery := Delivery{At: at, Goal: true, Published: g.Published, ID: g.ID, Title: domain.FirstLine(g.Brief), Branch: g.Branch, Landings: landingsOf(g.Landings), Folders: g.FolderRoots}
	if g.Published {
		delivery.Branch = ""
	}
	if detail.Ship == nil {
		return delivery, nil
	}
	for _, t := range detail.Ship.Tasks {
		delivery.Tasks = append(delivery.Tasks, DeliveredTask{ID: t.Task, Title: t.Title, Receipts: receiptsOf(t.Own), Record: t.Record})
	}
	return delivery, nil
}

func latestAt(receipts []task.ReceiptView, commit string) []task.ReceiptView {
	var out []task.ReceiptView
	for _, r := range receipts {
		if r.Commit != commit {
			continue
		}
		i := slices.IndexFunc(out, func(o task.ReceiptView) bool { return o.Gate == r.Gate })
		switch {
		case i < 0:
			out = append(out, r)
		case !r.EndedAt.Before(out[i].EndedAt):
			out[i] = r
		}
	}
	return out
}

func receiptsOf(views []task.ReceiptView) []Receipt {
	out := make([]Receipt, 0, len(views))
	for _, r := range views {
		out = append(out, Receipt{ID: r.ID, Gate: r.Gate, Passed: r.Verdict == string(domain.VerdictPass)})
	}
	return out
}

func (s Sources) shippedAt(ctx context.Context, id string) (time.Time, bool, error) {
	var at time.Time
	var found bool
	for after := uint64(0); ; {
		page, err := s.Histories.GoalHistory(ctx, domain.GoalID(id), after, historyPage)
		if err != nil {
			return time.Time{}, false, err
		}
		for _, e := range page {
			switch ev := e.Event.(type) {
			case domain.GoalShipped:
				at, found = ev.At, true
			case domain.GoalPublished:
				at, found = ev.At, true
			}
			after = e.Seq
		}
		if len(page) < historyPage {
			return at, found, nil
		}
	}
}

func (s Sources) landedAt(ctx context.Context, id string) (time.Time, bool, error) {
	var at time.Time
	var found bool
	for after := uint64(0); ; {
		page, err := s.Histories.TaskHistory(ctx, domain.TaskID(id), after, historyPage)
		if err != nil {
			return time.Time{}, false, err
		}
		for _, e := range page {
			if landed, ok := e.Event.(domain.TaskLanded); ok {
				at, found = landed.At, true
			}
			after = e.Seq
		}
		if len(page) < historyPage {
			return at, found, nil
		}
	}
}

func (s Sources) usage(ctx context.Context, w Window) (Usage, error) {
	view, err := s.Runs.Usage(ctx, w.Since)
	if err != nil {
		return Usage{}, err
	}
	out := Usage{LimitPauses: view.Limits, LaneResumes: view.Lane.ResumesAt, Lane: laneOf(view.Lane)}
	for _, p := range view.Personas {
		out.Runs += p.Runs
		out.Turns += p.Turns
		out.InputTokens += p.Input
		out.OutputTokens += p.Output
	}
	return out, nil
}

func laneOf(lane run.LaneView) Lane {
	if !lane.Paused {
		return LaneOpen
	}
	switch lane.Reason {
	case run.LaneUsage:
		return LaneUsageLimit
	case run.LaneLogin:
		return LaneLogin
	case run.LaneOwner:
		return LaneOwner
	}
	return LanePaused
}
