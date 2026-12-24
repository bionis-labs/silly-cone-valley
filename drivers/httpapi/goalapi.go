package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

type planItemDTO struct {
	Key           string         `json:"key"`
	Title         string         `json:"title"`
	Objective     string         `json:"objective"`
	Criteria      []string       `json:"criteria"`
	Constraints   []string       `json:"constraints"`
	Scope         []string       `json:"scope"`
	Size          string         `json:"size"`
	Role          string         `json:"role"`
	Kind          string         `json:"kind"`
	DependsOn     []string       `json:"depends_on"`
	DependsOnKeys []string       `json:"depends_on_keys"`
	TaskID        string         `json:"task_id"`
	Review        reviewLevelDTO `json:"review"`
}

type teamNeedDTO struct {
	Role   string `json:"role"`
	Count  int    `json:"count"`
	Reason string `json:"reason"`
}

type planDTO struct {
	Rationale string        `json:"rationale"`
	Items     []planItemDTO `json:"items"`
	TeamNeeds []teamNeedDTO `json:"team_needs"`
}

type goalTaskDTO struct {
	TaskID    string `json:"task_id"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Persona   string `json:"persona_id"`
	Kind      string `json:"kind"`
	Attempts  int    `json:"attempts"`
	Attention string `json:"attention"`
	Record    string `json:"record,omitempty"`
}

type goalDTO struct {
	ID          string        `json:"id"`
	ProjectID   string        `json:"project_id"`
	Brief       string        `json:"brief"`
	State       string        `json:"state"`
	Branch      string        `json:"branch"`
	Problem     string        `json:"problem"`
	Note        string        `json:"note"`
	Answer      string        `json:"answer"`
	Answered    bool          `json:"answered"`
	Plan        planDTO       `json:"plan"`
	Tasks       []goalTaskDTO `json:"tasks"`
	Total       int           `json:"total"`
	Merged      int           `json:"merged"`
	Cancelled   int           `json:"cancelled"`
	Landings    []landingDTO  `json:"landings"`
	Published   bool          `json:"published"`
	Folders     []string      `json:"folder_roots"`
	PlanWait    string        `json:"plan_wait"`
	PullRequest string        `json:"pull_request"`
	Issue       *issueRefDTO  `json:"issue"`
	ShipFailure string        `json:"ship_failure"`
	Auto        goalAutoDTO   `json:"auto_approval"`
	Amendment   *amendmentDTO `json:"amendment"`
	Existing    bool          `json:"existing,omitzero"`
	ScheduleID  string        `json:"schedule_id,omitempty"`
}

type issueRefDTO struct {
	Address string `json:"address"`
	Repo    string `json:"repo"`
	Number  int    `json:"number"`
}

type droppedTaskDTO struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	TaskID string `json:"task_id"`
}

type amendmentDTO struct {
	Reason  string           `json:"reason"`
	Brief   string           `json:"brief"`
	Added   []planItemDTO    `json:"added"`
	Dropped []droppedTaskDTO `json:"dropped"`
}

type goalAutoDTO struct {
	Checked    bool    `json:"checked"`
	Reason     string  `json:"reason"`
	HeldUntil  *string `json:"held_until"`
	ApprovedBy string  `json:"approved_by"`
	Note       string  `json:"note"`
}

func toGoalAutoDTO(v goal.AutoApprovalView) goalAutoDTO {
	dto := goalAutoDTO{Checked: v.Checked, Reason: v.Reason, ApprovedBy: v.ApprovedBy, Note: v.Note}
	if !v.HeldUntil.IsZero() {
		dto.HeldUntil = new(v.HeldUntil.UTC().Format(time.RFC3339Nano))
	}
	return dto
}

type goalsResponse struct {
	AsOfSeq uint64    `json:"as_of_seq"`
	Goals   []goalDTO `json:"goals"`
}

type reviewSummaryDTO struct {
	Verdict  string `json:"verdict"`
	Findings int    `json:"findings"`
	Dropped  int    `json:"dropped"`
}

type goalTaskDetailDTO struct {
	goalTaskDTO
	Deps            []string          `json:"deps"`
	Size            string            `json:"size"`
	Role            string            `json:"role"`
	Waiting         string            `json:"waiting"`
	WaitingNeedsYou bool              `json:"waiting_needs_you"`
	Merge           string            `json:"merge"`
	Stalled         string            `json:"stalled"`
	Review          *reviewSummaryDTO `json:"review"`
}

type shipTaskDTO struct {
	TaskID string       `json:"task_id"`
	Title  string       `json:"title"`
	Commit string       `json:"commit"`
	Own    []receiptDTO `json:"own"`
}

type diffFileDTO struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

type diffStatsDTO struct {
	Files     []diffFileDTO `json:"files"`
	Total     int           `json:"total"`
	Added     int           `json:"added"`
	Removed   int           `json:"removed"`
	Truncated bool          `json:"truncated"`
}

type shipDTO struct {
	Roots       []string      `json:"roots"`
	FolderRoots []string      `json:"folder_roots"`
	Tasks       []shipTaskDTO `json:"tasks"`
	Diff        *diffStatsDTO `json:"diff"`
	DiffProblem string        `json:"diff_problem"`
}

type goalDetailResponse struct {
	Goal  goalDTO             `json:"goal"`
	Tasks []goalTaskDetailDTO `json:"tasks"`
	Ship  *shipDTO            `json:"ship"`
}

type shippedDTO struct {
	Goal goalDTO `json:"goal"`
	Note string  `json:"note"`
}

type submitGoalPayload struct {
	ProjectID string `json:"project_id"`
	Brief     string `json:"brief"`
	Issue     string `json:"issue,omitempty"`
}

type goalRef struct {
	GoalID string `json:"goal_id"`
}

type approvePayload struct {
	GoalID  string            `json:"goal_id"`
	Reviews map[string]string `json:"reviews"`
}

func (s *Server) approveGoal(ctx context.Context, p approvePayload) (any, error) {
	view, err := s.opts.Goal.ApproveWith(ctx, goal.ApproveInput{GoalID: p.GoalID, Reviews: p.Reviews})
	if err != nil {
		return nil, err
	}
	return toGoalDTO(view), nil
}

type sendBackPayload struct {
	GoalID string `json:"goal_id"`
	Note   string `json:"note"`
}

type goalLinkPayload struct {
	GoalID string `json:"goal_id"`
	Root   string `json:"root"`
	Link   string `json:"link"`
}

func toGoalDTO(v goal.GoalView) goalDTO {
	dto := goalDTO{
		ID: v.ID, ProjectID: v.Project, Brief: v.Brief, State: v.State, Branch: v.Branch, Problem: v.Problem, Note: v.Note, Answer: v.Answer, Answered: v.Answered,
		Plan: planDTO{Rationale: v.Plan.Rationale, Items: []planItemDTO{}, TeamNeeds: []teamNeedDTO{}}, Tasks: []goalTaskDTO{},
		Total: v.Total, Merged: v.Merged, Cancelled: v.Cancelled, Landings: toLandingDTOs(v.Landings), Published: v.Published, Folders: append([]string{}, v.FolderRoots...), PlanWait: v.PlanWait, PullRequest: v.PullRequest, ShipFailure: v.ShipFailure,
		Auto: toGoalAutoDTO(v.Auto), Existing: v.Existing, ScheduleID: v.Schedule,
	}
	for _, need := range v.Plan.TeamNeeds {
		dto.Plan.TeamNeeds = append(dto.Plan.TeamNeeds, teamNeedDTO{Role: need.Role, Count: need.Count, Reason: need.Reason})
	}
	for _, item := range v.Plan.Items {
		dto.Plan.Items = append(dto.Plan.Items, toPlanItemDTO(item))
	}
	if !v.Issue.IsZero() {
		dto.Issue = &issueRefDTO{Address: v.Issue.Address(), Repo: v.Issue.Repo, Number: v.Issue.Number}
	}
	if v.Amendment != nil {
		dto.Amendment = toAmendmentDTO(*v.Amendment)
	}
	for _, t := range v.Tasks {
		dto.Tasks = append(dto.Tasks, toGoalTaskDTO(t))
	}
	return dto
}

func toGoalTaskDTO(t goal.TaskProgress) goalTaskDTO {
	return goalTaskDTO{TaskID: t.Task, Key: t.Key, Title: t.Title, State: t.State, Persona: t.Persona, Kind: t.Kind, Attempts: t.Attempts, Attention: t.Attention, Record: t.Record}
}

func toGoalDetailDTO(d goal.Detail) goalDetailResponse {
	out := goalDetailResponse{Goal: toGoalDTO(d.Goal), Tasks: []goalTaskDetailDTO{}}
	for _, t := range d.Tasks {
		entry := goalTaskDetailDTO{
			goalTaskDTO: toGoalTaskDTO(t.TaskProgress), Deps: nonNil(t.Deps), Size: t.Size, Role: t.Role, Waiting: t.Waiting, WaitingNeedsYou: t.NeedsYou, Merge: t.Merge, Stalled: t.Stalled,
		}
		if t.Review != nil {
			entry.Review = &reviewSummaryDTO{Verdict: t.Review.Verdict, Findings: t.Review.Findings, Dropped: t.Review.Dropped}
		}
		out.Tasks = append(out.Tasks, entry)
	}
	if d.Ship != nil {
		out.Ship = toShipDTO(d.Ship)
	}
	return out
}

func toShipDTO(card *goal.ShipCard) *shipDTO {
	out := &shipDTO{Roots: append([]string{}, card.Roots...), FolderRoots: append([]string{}, card.FolderRoots...), Tasks: []shipTaskDTO{}, DiffProblem: card.DiffProblem}
	for _, t := range card.Tasks {
		out.Tasks = append(out.Tasks, shipTaskDTO{TaskID: t.Task, Title: t.Title, Commit: t.Commit, Own: receiptDTOs(t.Own)})
	}
	if card.Diff != nil {
		out.Diff = &diffStatsDTO{Files: []diffFileDTO{}, Total: card.Diff.Total, Added: card.Diff.Added, Removed: card.Diff.Removed, Truncated: card.Diff.Truncated}
		for _, f := range card.Diff.Files {
			out.Diff.Files = append(out.Diff.Files, diffFileDTO(f))
		}
	}
	return out
}

func (s *Server) submitGoal(ctx context.Context, p submitGoalPayload) (any, error) {
	view, err := s.submitted(ctx, p)
	if err != nil {
		return nil, err
	}
	return toGoalDTO(view), nil
}

func (s *Server) submitted(ctx context.Context, p submitGoalPayload) (goal.GoalView, error) {
	if p.Issue == "" {
		return s.opts.Goal.Submit(ctx, p.ProjectID, p.Brief)
	}
	return s.opts.Goal.SubmitFromIssue(ctx, p.ProjectID, p.Brief, p.Issue)
}

func (s *Server) goalMove(move func(*goal.Service, context.Context, string) (goal.GoalView, error)) func(context.Context, goalRef) (any, error) {
	return func(ctx context.Context, p goalRef) (any, error) {
		view, err := move(s.opts.Goal, ctx, p.GoalID)
		if err != nil {
			return nil, err
		}
		return toGoalDTO(view), nil
	}
}

func (s *Server) sendGoalBack(ctx context.Context, p sendBackPayload) (any, error) {
	view, err := s.opts.Goal.SendBack(ctx, p.GoalID, p.Note)
	if err != nil {
		return nil, err
	}
	return toGoalDTO(view), nil
}

type shipPayload struct {
	GoalID string `json:"goal_id"`
	Stage  string `json:"stage"`
}

func (s *Server) shipGoal(ctx context.Context, p shipPayload) (any, error) {
	goalID, err := domain.ParseGoalID(p.GoalID)
	if err != nil {
		return nil, err
	}
	stage, err := s.deliveryStageOf(ctx, p.Stage)
	if err != nil {
		return nil, err
	}
	result, err := s.opts.Integrate.Ship(ctx, goalID, stage)
	if err != nil {
		return nil, err
	}
	view, err := s.opts.Goal.Get(ctx, p.GoalID)
	if err != nil {
		return nil, err
	}
	return shippedDTO{Goal: toGoalDTO(view), Note: result.Note}, nil
}

func (s *Server) openGoalLink(ctx context.Context, p goalLinkPayload) (any, error) {
	return none{}, s.opts.Goal.OpenLink(ctx, p.GoalID, p.Root, p.Link)
}

func (s *Server) deliveryStageOf(ctx context.Context, raw string) (domain.DeliveryStage, error) {
	if raw == "" {
		return s.opts.PullWatch.DeliveryTarget(ctx), nil
	}
	return domain.ParseDeliveryStage(raw)
}

type pullRequestDTO struct {
	Root    string `json:"root"`
	Address string `json:"address"`
	Phase   string `json:"phase"`
}

func (s *Server) goalPullRequests(w http.ResponseWriter, r *http.Request) {
	views, err := s.opts.Goal.PullRequests(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]pullRequestDTO, 0, len(views))
	for _, v := range views {
		out = append(out, pullRequestDTO{Root: v.Root, Address: v.Address, Phase: v.Phase})
	}
	writeJSON(w, http.StatusOK, struct {
		PullRequests []pullRequestDTO `json:"pull_requests"`
	}{out})
}

func (s *Server) recheckTask(ctx context.Context, p taskRef) (any, error) {
	view, err := s.opts.Recheck.Recheck(ctx, p.TaskID)
	if err != nil {
		return nil, err
	}
	return toTaskDTO(view), nil
}

func (s *Server) goalsSnapshot(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Goal.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := goalsResponse{AsOfSeq: list.AsOf, Goals: []goalDTO{}}
	for _, v := range list.Goals {
		out.Goals = append(out.Goals, toGoalDTO(v))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) goalSnapshot(w http.ResponseWriter, r *http.Request) {
	detail, err := s.opts.Goal.Detail(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toGoalDetailDTO(detail))
}

func toPlanItemDTO(item goal.PlanItemView) planItemDTO {
	return planItemDTO{
		Key: item.Key, Title: item.Title, Objective: item.Objective, Criteria: nonNil(item.Criteria), Constraints: nonNil(item.Constraints), Scope: nonNil(item.Scope),
		Size: item.Size, Role: item.Role, Kind: item.Kind, DependsOn: nonNil(item.DependsOn), DependsOnKeys: nonNil(item.DependsOnKeys), TaskID: item.Task, Review: toReviewLevelDTO(item.Review),
	}
}

func toAmendmentDTO(v goal.AmendmentView) *amendmentDTO {
	dto := &amendmentDTO{Reason: v.Reason, Brief: v.Brief, Added: []planItemDTO{}, Dropped: []droppedTaskDTO{}}
	for _, item := range v.Added {
		dto.Added = append(dto.Added, toPlanItemDTO(item))
	}
	for _, dropped := range v.Dropped {
		dto.Dropped = append(dto.Dropped, droppedTaskDTO{Key: dropped.Key, Title: dropped.Title, TaskID: dropped.Task})
	}
	return dto
}
