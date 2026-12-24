package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type projectDTO struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	AutoApproval autoApprovalData `json:"auto_approval"`
	LastCheck    *planCheckDTO    `json:"last_check"`
	Roots        []rootDTO        `json:"roots"`
}

type planCheckDTO struct {
	GoalID     string `json:"goal_id"`
	Brief      string `json:"brief"`
	State      string `json:"state"`
	Qualified  bool   `json:"qualified"`
	Reason     string `json:"reason"`
	Held       bool   `json:"held"`
	ApprovedBy string `json:"approved_by"`
}

type autoApprovalPayload struct {
	ProjectID   string   `json:"project_id"`
	On          bool     `json:"on"`
	MaxItems    int      `json:"max_items"`
	MaxSize     string   `json:"max_size"`
	Kinds       []string `json:"kinds"`
	HoldSeconds *int     `json:"hold_seconds"`
}

func (p autoApprovalPayload) settings() domain.AutoApprovalSettingsInput {
	in := domain.AutoApprovalSettingsInput{On: p.On, MaxItems: p.MaxItems, MaxSize: p.MaxSize, Kinds: p.Kinds}
	if p.HoldSeconds != nil {
		in.HoldSeconds = *p.HoldSeconds
	}
	return in
}

func toProjectDTO(v task.ProjectView) projectDTO {
	dto := projectDTO{ID: v.ID, Name: v.Name, AutoApproval: autoApprovalWire(v.AutoApproval), Roots: toRootDTOs(v.Roots)}
	if v.LastCheck != nil {
		dto.LastCheck = &planCheckDTO{
			GoalID: v.LastCheck.GoalID, Brief: v.LastCheck.Brief, State: v.LastCheck.State, Qualified: v.LastCheck.Qualified, Reason: v.LastCheck.Reason, Held: v.LastCheck.Held, ApprovedBy: v.LastCheck.ApprovedBy,
		}
	}
	return dto
}

type projectSettingsDTO struct {
	projectDTO `json:",inline"`
	EndedHolds int `json:"ended_holds"`
}

func (s *Server) setAutoApproval(ctx context.Context, p autoApprovalPayload) (any, error) {
	set, err := s.opts.Goal.SetAutoApproval(ctx, goal.SetAutoApprovalInput{ProjectID: p.ProjectID, Settings: p.settings(), KeepHold: p.HoldSeconds == nil})
	if err != nil {
		return nil, err
	}
	return projectSettingsDTO{projectDTO: toProjectDTO(set.Project), EndedHolds: set.EndedHolds}, nil
}

type criterionDTO struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type checklistDTO struct {
	Criterion string `json:"criterion"`
	Met       bool   `json:"met"`
	Evidence  string `json:"evidence"`
}

type taskDTO struct {
	ID              string          `json:"id"`
	ProjectID       string          `json:"project_id"`
	Title           string          `json:"title"`
	Objective       string          `json:"objective"`
	Criteria        []criterionDTO  `json:"criteria"`
	Constraints     []string        `json:"constraints"`
	Scope           []string        `json:"scope"`
	State           string          `json:"state"`
	Persona         string          `json:"persona_id"`
	Run             string          `json:"run_id"`
	Attempts        int             `json:"attempts"`
	Branch          string          `json:"branch"`
	Blocker         string          `json:"blocker"`
	Frozen          string          `json:"frozen"`
	Bases           []rootCommitDTO `json:"bases"`
	Commit          string          `json:"commit"`
	Delivery        []deliveryDTO   `json:"delivery"`
	Checklist       []checklistDTO  `json:"checklist"`
	Landings        []landingDTO    `json:"landings"`
	Attention       string          `json:"attention"`
	GoalID          string          `json:"goal_id"`
	Deps            []string        `json:"deps"`
	Role            string          `json:"role"`
	Kind            string          `json:"kind"`
	Size            string          `json:"size"`
	WorkType        string          `json:"work_type"`
	Owner           string          `json:"owner"`
	Stalled         string          `json:"stalled"`
	Merge           string          `json:"merge"`
	Record          string          `json:"record,omitempty"`
	CommentsTo      string          `json:"comments_to"`
	Waiting         string          `json:"waiting"`
	WaitingNeedsYou bool            `json:"waiting_needs_you"`
	StateSince      string          `json:"state_since"`
	Progress        *progressDTO    `json:"progress"`
	Review          reviewLevelDTO  `json:"review"`
}

type reviewLevelDTO struct {
	Level    string       `json:"level"`
	By       string       `json:"by"`
	Reason   string       `json:"reason"`
	Consults []consultDTO `json:"consults,omitempty"`
}

type consultDTO struct {
	Role string `json:"role"`
	Ask  string `json:"ask"`
}

func toReviewLevelDTO(v task.ReviewLevelView) reviewLevelDTO {
	dto := reviewLevelDTO{Level: v.Level, By: v.By, Reason: v.Reason}
	for _, c := range v.Consults {
		dto.Consults = append(dto.Consults, consultDTO(c))
	}
	return dto
}

type evidenceDTO struct {
	Kind    string   `json:"kind"`
	Ref     string   `json:"ref"`
	Summary string   `json:"summary"`
	Notes   []string `json:"notes"`
}

type citationDTO struct {
	Path  string `json:"path"`
	Line  int    `json:"line"`
	Quote string `json:"quote"`
}

type categoryResultDTO struct {
	Category string        `json:"category"`
	Result   string        `json:"result"`
	Evidence []citationDTO `json:"evidence"`
}

type findingDTO struct {
	Severity string `json:"severity"`
	Category string `json:"category"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Text     string `json:"text"`
	Fix      string `json:"fix"`
}

type reviewReceiptDTO struct {
	Verdict    string              `json:"verdict"`
	Categories []categoryResultDTO `json:"categories"`
	Findings   []findingDTO        `json:"findings"`
	Dropped    int                 `json:"dropped"`
	Reasoning  string              `json:"reasoning"`
}

type receiptDTO struct {
	ID        string            `json:"id"`
	Root      string            `json:"root,omitempty"`
	Gate      string            `json:"gate"`
	Verdict   string            `json:"verdict"`
	Commit    string            `json:"commit"`
	StartedAt string            `json:"started_at"`
	EndedAt   string            `json:"ended_at"`
	Evidence  []evidenceDTO     `json:"evidence"`
	Review    *reviewReceiptDTO `json:"review"`
}

type hireNeedTaskDTO struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type hireNeedDTO struct {
	Role       string            `json:"role"`
	Reason     string            `json:"reason"`
	Tasks      []hireNeedTaskDTO `json:"tasks"`
	Candidates []string          `json:"candidates"`
}

type boardResponse struct {
	AsOfSeq  uint64        `json:"as_of_seq"`
	Projects []projectDTO  `json:"projects"`
	Tasks    []taskDTO     `json:"tasks"`
	Hires    []hireNeedDTO `json:"hires"`
	Claims   []claimDTO    `json:"claims"`
	TooMany  bool          `json:"claims_too_many"`
}

type claimPatternsDTO struct {
	First  string `json:"first"`
	Second string `json:"second"`
}

type claimDTO struct {
	First    string             `json:"first"`
	Second   string             `json:"second"`
	Patterns []claimPatternsDTO `json:"patterns"`
	More     int                `json:"more"`
}

type taskResponse struct {
	Task      taskDTO         `json:"task"`
	Receipts  []receiptDTO    `json:"receipts"`
	Events    []eventEnvelope `json:"events"`
	NextAfter uint64          `json:"next_after"`
	More      bool            `json:"more"`
}

type fileStatDTO struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	InPlace bool   `json:"in_place,omitempty"`
}

type reviewResponse struct {
	Commit    string        `json:"commit"`
	Files     []fileStatDTO `json:"files"`
	Text      string        `json:"text"`
	Truncated bool          `json:"truncated"`
}

type approveDTO struct {
	Task taskDTO `json:"task"`
	Note string  `json:"note"`
}

type addProjectPayload struct {
	Name       string `json:"name"`
	Root       string `json:"root,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Repository string `json:"repository"`
	BaseBranch string `json:"base_branch"`
}

type contractPayload struct {
	Title       string   `json:"title"`
	Objective   string   `json:"objective"`
	Criteria    []string `json:"criteria"`
	Constraints []string `json:"constraints"`
	Scope       []string `json:"scope"`
}

type createTaskPayload struct {
	ProjectID string `json:"project_id"`
	contractPayload
	WorkType string `json:"work_type"`
	Owner    string `json:"owner"`
	Size     string `json:"size"`
	Review   string `json:"review"`
}

type setReviewPayload struct {
	TaskID   string        `json:"task_id"`
	Level    string        `json:"level"`
	Reason   string        `json:"reason"`
	Consults *[]consultDTO `json:"consults,omitempty"`
}

type editTaskPayload struct {
	TaskID string `json:"task_id"`
	Role   string `json:"role"`
	contractPayload
}

type taskRef struct {
	TaskID string `json:"task_id"`
}

type startTaskPayload struct {
	TaskID    string `json:"task_id"`
	PersonaID string `json:"persona_id"`
}

func toTaskDTO(v task.TaskView) taskDTO {
	dto := taskDTO{
		ID: v.ID, ProjectID: v.ProjectID, Title: v.Title, Objective: v.Objective, Criteria: []criterionDTO{}, Constraints: nonNil(v.Constraints),
		Scope: nonNil(v.Scope), State: v.State, Persona: v.Persona, Run: v.Run, Attempts: v.Attempts, Branch: v.Branch, Blocker: v.Blocker,
		Frozen: v.Frozen, Bases: toRootCommitDTOs(v.Bases), Commit: v.Commit, Delivery: toDeliveryDTOs(v.Delivery), Checklist: []checklistDTO{}, Landings: toLandingDTOs(v.Landings), Attention: v.Attention,
		GoalID: v.Goal, Deps: nonNil(v.Deps), Role: v.Role, Kind: v.Kind, Size: v.Size, WorkType: v.WorkType, Owner: v.Owner, Stalled: v.Stalled, Merge: v.Merge, Record: v.Record, CommentsTo: v.CommentsTo,
		Review: toReviewLevelDTO(v.Review),
	}
	if !v.StateSince.IsZero() {
		dto.StateSince = v.StateSince.UTC().Format(time.RFC3339Nano)
	}
	for _, c := range v.Criteria {
		dto.Criteria = append(dto.Criteria, criterionDTO{ID: c.ID, Text: c.Text})
	}
	for _, c := range v.Checklist {
		dto.Checklist = append(dto.Checklist, checklistDTO{Criterion: c.Criterion, Met: c.Met, Evidence: c.Evidence})
	}
	return dto
}

type rootCommitDTO struct {
	Root   string `json:"root"`
	Commit string `json:"commit"`
}

type deliveryDTO struct {
	Root    string            `json:"root"`
	Commit  string            `json:"commit,omitempty"`
	Tree    string            `json:"tree,omitempty"`
	Changes *folderChangesDTO `json:"changes,omitempty"`
}

type folderChangesDTO struct {
	Added   []string `json:"added"`
	Changed []string `json:"changed"`
	Removed []string `json:"removed"`
	Left    int      `json:"left"`
}

func toFolderChangesDTO(c *domain.FolderChanges) *folderChangesDTO {
	if c == nil {
		return nil
	}
	return &folderChangesDTO{Added: nonNil(c.Added), Changed: nonNil(c.Changed), Removed: nonNil(c.Removed), Left: c.Left}
}

type landingDTO struct {
	Root        string `json:"root"`
	Branch      string `json:"branch"`
	Pushed      bool   `json:"pushed"`
	PullRequest string `json:"pull_request"`
	Compare     string `json:"compare"`
}

func toLandingDTOs(in []task.LandingView) []landingDTO {
	out := make([]landingDTO, 0, len(in))
	for _, l := range in {
		out = append(out, landingDTO(l))
	}
	return out
}

func landingWire(landings []domain.RootLanding) []landingDTO {
	return toLandingDTOs(task.ViewOfLandings(landings))
}

func toDeliveryDTOs(in []task.DeliveryView) []deliveryDTO {
	out := make([]deliveryDTO, 0, len(in))
	for _, d := range in {
		out = append(out, deliveryDTO{Root: d.Root, Commit: d.Commit, Tree: d.Tree, Changes: toFolderChangesDTO(d.Changes)})
	}
	return out
}

func deliveryWire(roots []domain.RootSubject) []deliveryDTO {
	out := make([]deliveryDTO, 0, len(roots))
	for _, r := range roots {
		dto := deliveryDTO{Root: r.Root.String(), Commit: r.Subject.Commit().String(), Tree: r.Subject.Tree().String()}
		if r.InFolder() {
			dto.Changes = toFolderChangesDTO(&r.Changes)
		}
		out = append(out, dto)
	}
	return out
}

func toRootCommitDTOs(in []task.RootCommitView) []rootCommitDTO {
	out := make([]rootCommitDTO, 0, len(in))
	for _, c := range in {
		out = append(out, rootCommitDTO(c))
	}
	return out
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func toReceiptDTO(r task.ReceiptView) receiptDTO {
	dto := receiptDTO{
		ID: r.ID, Root: r.Root, Gate: r.Gate, Verdict: r.Verdict, Commit: r.Commit, Evidence: []evidenceDTO{},
		StartedAt: r.StartedAt.UTC().Format(time.RFC3339Nano), EndedAt: r.EndedAt.UTC().Format(time.RFC3339Nano),
	}
	for _, e := range r.Evidence {
		dto.Evidence = append(dto.Evidence, evidenceDTO{Kind: e.Kind, Ref: e.Ref, Summary: e.Summary, Notes: nonNil(e.Notes)})
	}
	if r.Review != nil {
		dto.Review = toReviewReceiptDTO(r.Review)
	}
	return dto
}

func toReviewReceiptDTO(r *task.ReviewReceiptView) *reviewReceiptDTO {
	dto := &reviewReceiptDTO{Verdict: r.Verdict, Categories: []categoryResultDTO{}, Findings: []findingDTO{}, Dropped: r.Dropped, Reasoning: r.Reasoning}
	for _, c := range r.Categories {
		result := categoryResultDTO{Category: c.Category, Result: c.Result, Evidence: []citationDTO{}}
		for _, e := range c.Evidence {
			result.Evidence = append(result.Evidence, citationDTO(e))
		}
		dto.Categories = append(dto.Categories, result)
	}
	for _, f := range r.Findings {
		dto.Findings = append(dto.Findings, findingDTO(f))
	}
	return dto
}

func receiptDTOs(views []task.ReceiptView) []receiptDTO {
	out := make([]receiptDTO, 0, len(views))
	for _, v := range views {
		out = append(out, toReceiptDTO(v))
	}
	return out
}

func (p contractPayload) input() domain.ContractInput {
	return domain.ContractInput{Title: p.Title, Objective: p.Objective, Criteria: p.Criteria, Constraints: p.Constraints, Scope: p.Scope}
}

func (s *Server) addProject(ctx context.Context, p addProjectPayload) (any, error) {
	view, err := s.opts.Task.AddProject(ctx, task.AddProjectInput{Name: p.Name, Root: p.Root, Kind: p.Kind, Repository: p.Repository, BaseBranch: p.BaseBranch})
	if err != nil {
		return nil, err
	}
	return toProjectDTO(view), nil
}

func (s *Server) createTask(ctx context.Context, p createTaskPayload) (any, error) {
	view, err := s.opts.Task.CreateTask(ctx, task.CreateTaskInput{ProjectID: p.ProjectID, Contract: p.input(), Labels: domain.TaskLabelsInput{WorkType: p.WorkType, Owner: p.Owner, Size: p.Size, Review: p.Review}})
	if err != nil {
		return nil, err
	}
	return toTaskDTO(view), nil
}

func (s *Server) setReview(ctx context.Context, p setReviewPayload) (any, error) {
	in := task.SetReviewInput{TaskID: p.TaskID, Level: p.Level, Reason: p.Reason}
	if p.Consults != nil {
		consults := []domain.ConsultInput{}
		for _, c := range *p.Consults {
			consults = append(consults, domain.ConsultInput(c))
		}
		in.Consults = &consults
	}
	view, err := s.opts.Task.SetReview(ctx, in)
	if err != nil {
		return nil, err
	}
	return toTaskDTO(view), nil
}

func (s *Server) editTask(ctx context.Context, p editTaskPayload) (any, error) {
	view, err := s.opts.Task.EditTask(ctx, task.EditTaskInput{TaskID: p.TaskID, Contract: p.input(), Role: p.Role})
	if err != nil {
		return nil, err
	}
	return toTaskDTO(view), nil
}

func (s *Server) taskMove(move func(*task.Service, context.Context, string) (task.TaskView, error)) func(context.Context, taskRef) (any, error) {
	return func(ctx context.Context, p taskRef) (any, error) {
		view, err := move(s.opts.Task, ctx, p.TaskID)
		if err != nil {
			return nil, err
		}
		return toTaskDTO(view), nil
	}
}

func (s *Server) startTask(ctx context.Context, p startTaskPayload) (any, error) {
	view, err := s.opts.Work.Start(ctx, work.StartInput{TaskID: p.TaskID, PersonaID: p.PersonaID})
	if err != nil {
		return nil, err
	}
	return toTaskDTO(view), nil
}

func (s *Server) resumeTask(ctx context.Context, p taskRef) (any, error) {
	view, err := s.opts.Work.Resume(ctx, p.TaskID)
	if err != nil {
		return nil, err
	}
	return toTaskDTO(view), nil
}

func (s *Server) stopTask(ctx context.Context, p taskRef) (any, error) {
	view, err := s.opts.Work.Stop(ctx, p.TaskID)
	if err != nil {
		return nil, err
	}
	return toTaskDTO(view), nil
}

type approvePayloadTask struct {
	TaskID string `json:"task_id"`
	Stage  string `json:"stage"`
}

func (s *Server) approveTask(ctx context.Context, p approvePayloadTask) (any, error) {
	stage, err := s.deliveryStageOf(ctx, p.Stage)
	if err != nil {
		return nil, err
	}
	result, err := s.opts.Land.Approve(ctx, p.TaskID, stage)
	if err != nil {
		return nil, err
	}
	return landedDTO(result), nil
}

type openLinkPayload struct {
	TaskID string `json:"task_id"`
	Root   string `json:"root"`
	Link   string `json:"link"`
}

func (s *Server) openLink(ctx context.Context, p openLinkPayload) (any, error) {
	return none{}, s.opts.Task.OpenLink(ctx, p.TaskID, p.Root, p.Link)
}

func (s *Server) taskPullRequests(w http.ResponseWriter, r *http.Request) {
	views, err := s.opts.Land.PullRequests(r.Context(), r.PathValue("id"))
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

func landedDTO(r land.Result) approveDTO { return approveDTO{Task: toTaskDTO(r.Task), Note: r.Note} }

func (s *Server) boardSnapshot(w http.ResponseWriter, r *http.Request) {
	board, claims, err := s.opts.Task.BoardWithClaims(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := boardResponse{AsOfSeq: board.AsOf, Projects: []projectDTO{}, Tasks: []taskDTO{}, Hires: []hireNeedDTO{}, Claims: []claimDTO{}, TooMany: claims.TooMany}
	for _, c := range claims.Overlaps {
		dto := claimDTO{First: c.First, Second: c.Second, Patterns: []claimPatternsDTO{}, More: c.More}
		for _, pair := range c.Patterns {
			dto.Patterns = append(dto.Patterns, claimPatternsDTO(pair))
		}
		out.Claims = append(out.Claims, dto)
	}
	for _, p := range board.Projects {
		out.Projects = append(out.Projects, toProjectDTO(p))
	}
	waiting, hires := s.waits(r.Context())
	out.Hires = hireDTOs(hires)
	lists := s.taskLists(r.Context())
	for _, t := range board.Tasks {
		dto := toTaskDTO(t)
		dto.Waiting, dto.WaitingNeedsYou = waiting[t.ID].Text, waiting[t.ID].NeedsYou
		dto.Progress = progressDTOOf(lists[domain.TaskID(t.ID)])
		out.Tasks = append(out.Tasks, dto)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) taskSnapshot(w http.ResponseWriter, r *http.Request) {
	after, limit, err := pageFrom(r, "after")
	if err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "after and limit must be numbers")
		return
	}
	id := r.PathValue("id")
	view, err := s.opts.Task.Get(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	receipts, err := s.opts.Task.Receipts(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	limit = min(max(limit, 1), maxPage)
	if r.URL.Query().Get("limit") == "" {
		limit = defaultPage
	}
	entries, err := s.opts.Task.History(r.Context(), id, after, limit+1)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := taskResponse{Task: toTaskDTO(view), Receipts: receiptDTOs(receipts), Events: []eventEnvelope{}, NextAfter: after, More: len(entries) > limit}
	reason := s.waiting(r.Context())[id]
	out.Task.Waiting, out.Task.WaitingNeedsYou = reason.Text, reason.NeedsYou
	out.Task.Progress = progressDTOOf(s.taskList(r.Context(), id))
	for _, entry := range entries[:min(len(entries), limit)] {
		if env, err := envelopeOf(entry); err != nil {
			s.opts.Logger.WarnContext(r.Context(), "event skipped", "seq", entry.Seq, "error", err)
		} else {
			out.Events = append(out.Events, env)
		}
		out.NextAfter = entry.Seq
	}
	writeJSON(w, http.StatusOK, out)
}

func hireDTOs(needs []schedule.HireNeed) []hireNeedDTO {
	out := []hireNeedDTO{}
	for _, need := range needs {
		dto := hireNeedDTO{Role: need.Role.String(), Reason: need.Reason, Tasks: []hireNeedTaskDTO{}, Candidates: []string{}}
		for _, t := range need.Tasks {
			dto.Tasks = append(dto.Tasks, hireNeedTaskDTO{ID: t.ID.String(), Title: t.Title})
		}
		for _, c := range need.Candidates {
			dto.Candidates = append(dto.Candidates, c.String())
		}
		out = append(out, dto)
	}
	return out
}

func (s *Server) waits(ctx context.Context) (map[string]schedule.Reason, []schedule.HireNeed) {
	out := map[string]schedule.Reason{}
	if s.opts.Schedule == nil {
		return out, nil
	}
	reasons, hires := s.opts.Schedule.Waits(ctx)
	for id, reason := range reasons {
		out[id.String()] = reason
	}
	return out, hires
}

func (s *Server) waiting(ctx context.Context) map[string]schedule.Reason {
	out := map[string]schedule.Reason{}
	if s.opts.Schedule == nil {
		return out
	}
	for id, reason := range s.opts.Schedule.Reasons(ctx) {
		out[id.String()] = reason
	}
	return out
}

const (
	defaultPage = 500
	maxPage     = 1000
)

func (s *Server) reviewSnapshot(w http.ResponseWriter, r *http.Request) {
	review, err := s.opts.Task.Review(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := reviewResponse{Commit: review.Commit, Files: []fileStatDTO{}, Text: review.Text, Truncated: review.Truncated}
	for _, f := range review.Files {
		out.Files = append(out.Files, fileStatDTO{Path: f.Path, Kind: string(f.Kind), Added: f.Added, Removed: f.Removed, InPlace: f.InPlace})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) taskImage(w http.ResponseWriter, r *http.Request) {
	image, err := s.opts.Task.Image(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	shareHeaders{ContentType: image.Type, Security: shareImageOnly}.apply(w, "")
	_, _ = w.Write(image.Bytes)
}

func rootCommitsWire(in []domain.RootCommit) []rootCommitDTO {
	out := make([]rootCommitDTO, 0, len(in))
	for _, c := range in {
		out = append(out, rootCommitDTO{Root: c.Root.String(), Commit: c.Commit.String()})
	}
	return out
}
