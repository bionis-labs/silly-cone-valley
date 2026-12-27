package work

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/lifecycle"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/web"
)

const (
	defaultMaxAttempts = 3
	stopGrace          = 15 * time.Second
	ReportRefusedLog   = "work: a research report was refused"
)

var ErrNoActiveRun = errors.New("work: no active task has this run")

type Store interface {
	task.Repository
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
}

type Prepared struct {
	Root    string
	Pin     domain.Pin
	Missing []domain.RootCommit
}

type Source interface {
	BaseCommit(ctx context.Context, root domain.Root) (domain.GitHash, error)
	Prepare(ctx context.Context, t domain.Task, p domain.Project, persona domain.Persona, goal domain.Goal) (Prepared, error)
	Head(ctx context.Context, repository domain.Repository, branch domain.Branch) (domain.Subject, error)
	Folder(ctx context.Context, t domain.Task, root domain.Root) (domain.RootSubject, error)
	CommitReport(ctx context.Context, t domain.Task, p domain.Project, author domain.Persona, report string) (domain.Subject, error)
}

type Place struct {
	Worktree string
	Shared   string
	Backup   string
	Roots    []domain.RootPlace
}

func PlaceOf(t domain.Task, p domain.Project) Place {
	repository := p.Home().Repository()
	place := Place{Shared: repository.Shared(), Backup: repository.Backup(t.ID())}
	for _, root := range p.RootsOf(t) {
		if root.IsFolder() {
			place.Roots = append(place.Roots, domain.RootPlace{Root: root.ID(), Folder: root.Repository().String(), InPlace: true})
			continue
		}
		place.Roots = append(place.Roots, domain.RootPlace{Root: root.ID(), Folder: root.Repository().TaskWorktree(t.ID()), Branch: t.Branch()})
	}
	if len(place.Roots) > 0 {
		place.Worktree = place.Roots[0].Folder
	}
	return place
}

func TaskRunOf(access run.GatewayAccess, place Place, author domain.Persona, runs []domain.RunID) run.TaskRun {
	env := append(slices.Clone(access.Env),
		"SCV_SHARED="+place.Shared, "SCV_BACKUP="+place.Backup,
		"GIT_AUTHOR_NAME="+author.Name().String(), "GIT_AUTHOR_EMAIL="+author.ID().String()+"@scv.local",
		"GIT_COMMITTER_NAME="+author.Name().String(), "GIT_COMMITTER_EMAIL="+author.ID().String()+"@scv.local",
	)
	task := run.TaskRun{Regular: true, ForTask: true, TaskRuns: runs, MCPConfig: access.MCPConfig, Env: env, Gateway: access.Tools, AddDirs: []string{place.Shared}}.InRoots(place.Roots)
	if len(place.Roots) > 1 {
		task.Excludes = []string{filepath.Join(place.Shared, "**")}
	}
	return task
}

type StartRun struct {
	RunID     domain.RunID
	TaskRuns  []domain.RunID
	Persona   domain.Persona
	Workspace string
	Place     Place
	Prompt    string
	Kind      domain.TaskKind
	Inputs    bool
	Agent     RunAgent
}

type RunAgent interface {
	Agent
	ResearchAgent
}

type Runs interface {
	Toolbox
	Start(ctx context.Context, req StartRun) error
	Stop(ctx context.Context, id domain.RunID) error
	Resume(ctx context.Context, id domain.RunID) error
	CanStart(ctx context.Context, persona domain.PersonaID) error
	State(ctx context.Context, id domain.RunID) (state string, found bool, err error)
}

type Settings struct {
	MaxAttempts int
	Logger      *slog.Logger
}

type Service struct {
	store    Store
	source   Source
	runs     Runs
	env      task.Environment
	settings Settings
	ctx      context.Context
	cancel   context.CancelFunc
	group    lifecycle.Group
	pumpMu   sync.Mutex
	submit   func(domain.TaskID)
	ended    func()
	startMu  sync.Mutex
	starting map[domain.TaskID]struct{}
	holdMu   sync.Mutex
	held     map[domain.TaskID]struct{}
	reportMu sync.Mutex
	inputs   Inputs
	web      web.Reader
	rooms    Decisions
	disputes Disputes
	tidier   Tidier
	goals    Goals
}

type Goals interface {
	Meet(ctx context.Context, t domain.Task, delivered []domain.RootSubject) (integrate.Meeting, error)
}

func (s *Service) WithGoals(goals Goals) *Service {
	s.goals = goals
	return s
}

type Decisions interface {
	Decided(ctx context.Context, id domain.TaskID) ([]Decision, error)
}

func (s *Service) WithDecisions(rooms Decisions) *Service {
	s.rooms = rooms
	return s
}

func New(store Store, source Source, runs Runs, env task.Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{store: store, source: source, runs: runs, env: env, settings: Settings{MaxAttempts: defaultMaxAttempts, Logger: slog.New(slog.DiscardHandler)}, ctx: ctx, cancel: cancel, starting: map[domain.TaskID]struct{}{}, held: map[domain.TaskID]struct{}{}}
}

func (s *Service) WithSettings(settings Settings) *Service {
	if settings.MaxAttempts > 0 {
		s.settings.MaxAttempts = settings.MaxAttempts
	}
	if settings.Logger != nil {
		s.settings.Logger = settings.Logger
	}
	return s
}

func (s *Service) AfterSubmit(queue func(domain.TaskID)) *Service {
	s.submit = queue
	return s
}

func (s *Service) MaxAttempts() int { return s.settings.MaxAttempts }

func (s *Service) AfterRunEnded(then func()) *Service {
	s.ended = then
	return s
}

type StartInput struct {
	TaskID    string
	PersonaID string
}

func (s *Service) Start(ctx context.Context, in StartInput) (task.TaskView, error) {
	id, err := domain.ParseTaskID(in.TaskID)
	if err != nil {
		return task.TaskView{}, err
	}
	personaID, err := domain.ParsePersonaID(in.PersonaID)
	if err != nil {
		return task.TaskView{}, err
	}
	persona, err := s.store.Get(ctx, personaID)
	if err != nil {
		return task.TaskView{}, err
	}
	if err := takesNewWork(persona); err != nil {
		return task.TaskView{}, err
	}
	if !s.beginStart(id) {
		return task.TaskView{}, fmt.Errorf("%w: the task is already being started", domain.ErrConflict)
	}
	defer s.endStart(id)
	current, err := s.store.GetTask(ctx, id)
	if err != nil {
		return task.TaskView{}, err
	}
	project, err := s.store.GetProject(ctx, current.ProjectID())
	if err != nil {
		return task.TaskView{}, err
	}
	if err := startable(current, project); err != nil {
		return task.TaskView{}, err
	}
	if err := s.runs.CanStart(ctx, personaID); err != nil {
		return task.TaskView{}, err
	}
	goal, err := s.goalOf(ctx, current)
	if err != nil {
		return task.TaskView{}, err
	}
	if current.InGoal() {
		if err := goal.Admits(id); err != nil {
			return task.TaskView{}, err
		}
		if goal, err = s.coverRoots(ctx, goal, current, project); err != nil {
			return task.TaskView{}, err
		}
	}
	brief, err := s.briefOf(ctx, current, goal)
	if err != nil {
		return task.TaskView{}, err
	}
	earlier, err := s.runsOf(ctx, id)
	if err != nil {
		return task.TaskView{}, err
	}
	prepared, err := s.source.Prepare(ctx, current, project, persona, goal)
	if err != nil {
		return task.TaskView{}, fmt.Errorf("work: prepare the workspace: %w", err)
	}
	runID, err := domain.ParseRunID(s.env.NewID())
	if err != nil {
		return task.TaskView{}, err
	}
	started, err := s.store.UpdateTask(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Start(personaID, runID, prepared.Pin, s.env.Now())
	})
	if err != nil {
		return task.TaskView{}, err
	}
	prompt := promptOf(started, project, s.failuresOf(ctx, started), brief, prepared.Missing)
	err = s.runs.Start(ctx, StartRun{RunID: runID, TaskRuns: append(earlier, runID), Persona: persona, Workspace: prepared.Root, Place: PlaceOf(started, project), Prompt: prompt, Kind: started.Kind(), Inputs: len(brief.inputs) > 0, Agent: s})
	if err != nil {
		s.release(context.WithoutCancel(ctx), runID, domain.ReleaseRunNotStarted)
		return task.TaskView{}, err
	}
	if !s.stillHolds(ctx, id, runID) {
		s.stopLateRun(runID)
		return task.TaskView{}, fmt.Errorf("%w: the task was stopped or cancelled while its run was starting", domain.ErrConflict)
	}
	return task.ViewOfTask(started), nil
}

func (s *Service) coverRoots(ctx context.Context, goal domain.Goal, t domain.Task, project domain.Project) (domain.Goal, error) {
	for _, root := range project.RootsOf(t) {
		if root.IsFolder() || goal.RootBaseOf(root.ID()) != (domain.GitHash{}) {
			continue
		}
		commit, err := s.source.BaseCommit(ctx, root)
		if err != nil {
			return goal, fmt.Errorf("work: read the branch of the root %s: %w", root.ID(), err)
		}
		goal, err = s.store.UpdateGoal(ctx, goal.ID(), func(g domain.Goal) (domain.Goal, []domain.Event, error) {
			covered, events := g.AddRootBase(root.ID(), commit, s.env.Now())
			return covered, events, nil
		})
		if err != nil {
			return goal, err
		}
	}
	return goal, nil
}

func startable(t domain.Task, project domain.Project) error {
	if t.State() != domain.TaskStateReady && t.State() != domain.TaskStateChangesRequested {
		return fmt.Errorf("%w: a %s task cannot start", domain.ErrConflict, t.State())
	}
	if !t.RoleFitsKind() {
		return fmt.Errorf("%w: a %s task is not done by the %s role", domain.ErrConflict, t.Kind(), t.Role())
	}
	if t.Kind() == domain.KindResearch && project.Home().IsFolder() {
		return fmt.Errorf("%w: a research report is kept on a branch of the home root's repository, and the home root of %s is a folder. Run the research in a project whose home root is a repository.", domain.ErrConflict, project.Name())
	}
	return nil
}

func takesNewWork(persona domain.Persona) error {
	if persona.Dismissed() {
		return &domain.ConflictError{Reason: fmt.Sprintf("%s is not on the floor. Hire them back first.", persona.Name())}
	}
	if persona.GoingHome() {
		return &domain.ConflictError{Reason: fmt.Sprintf("%s goes home when they finish, so they take no new task. Keep them on the floor to give them one", persona.Name())}
	}
	if _, waits := persona.HostSwap(); waits {
		return &domain.ConflictError{Reason: fmt.Sprintf("%s becomes the host when they finish, so they take no new task. Cancel the swap to give them one", persona.Name())}
	}
	if role, waits := persona.RoleChange(); waits {
		return &domain.ConflictError{Reason: fmt.Sprintf("%s becomes %s when they finish, so they take no new task. Cancel the change to give them one", persona.Name(), role.Indefinite())}
	}
	return nil
}

type startBrief struct {
	inputs    []domain.TaskInput
	decisions []Decision
	siblings  []Sibling
	checkLogs domain.CheckLogs
}

func promptOf(t domain.Task, project domain.Project, failures []Failure, b startBrief, missing []domain.RootCommit) string {
	if t.Kind() == domain.KindResearch {
		return BuildResearchPrompt(t, project, failures, b.inputs, b.decisions...)
	}
	return BuildGoalPrompt(t, project, failures, b.inputs, b.siblings, b.decisions...) + newestNote(missing, len(t.Pin().Bases()) > 1) + string(b.checkLogs)
}

func (s *Service) siblingsOf(ctx context.Context, t domain.Task, goal domain.Goal) ([]Sibling, error) {
	if !t.InGoal() || t.Kind() == domain.KindResearch {
		return nil, nil
	}
	planned := goal.PlannedTasks()
	if len(planned) < 2 {
		return nil, nil
	}
	board, err := s.store.Board(ctx)
	if err != nil {
		return nil, fmt.Errorf("work: find the other tasks of the goal: %w", err)
	}
	states := make(map[domain.TaskID]domain.TaskState, len(board.Tasks))
	for _, other := range board.Tasks {
		states[other.ID()] = other.State()
	}
	var siblings []Sibling
	for _, p := range planned {
		if p.ID != t.ID() {
			siblings = append(siblings, Sibling{Key: p.Key.String(), Title: p.Title, State: states[p.ID]})
		}
	}
	return siblings, nil
}

func (s *Service) briefOf(ctx context.Context, t domain.Task, goal domain.Goal) (startBrief, error) {
	inputs, err := s.inputsOf(ctx, t)
	if err != nil {
		return startBrief{}, fmt.Errorf("work: find the inputs of the task: %w", err)
	}
	decisions, err := s.decisionsOf(ctx, t)
	if err != nil {
		return startBrief{}, fmt.Errorf("work: find the war room decisions of the task: %w", err)
	}
	siblings, err := s.siblingsOf(ctx, t, goal)
	if err != nil {
		return startBrief{}, err
	}
	return startBrief{inputs: inputs, decisions: decisions, siblings: siblings, checkLogs: goal.CheckLogs()}, nil
}

func (s *Service) decisionsOf(ctx context.Context, t domain.Task) ([]Decision, error) {
	if s.rooms == nil || !t.InGoal() {
		return nil, nil
	}
	return s.rooms.Decided(ctx, t.ID())
}

func (s *Service) stillHolds(ctx context.Context, id domain.TaskID, runID domain.RunID) bool {
	current, err := s.store.GetTask(context.WithoutCancel(ctx), id)
	return err == nil && current.State() == domain.TaskStateActive && current.Run() == runID
}

func (s *Service) stopLateRun(runID domain.RunID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), stopGrace)
	defer cancel()
	if err := s.runs.Stop(ctx, runID); err != nil && !errors.Is(err, domain.ErrNotFound) && !errors.Is(err, domain.ErrConflict) {
		s.settings.Logger.Warn("work: a run that started for a task that was stopped meanwhile could not be stopped", "run", runID.String(), "error", err)
	}
	s.runs.Close(runID)
}

func (s *Service) beginStart(id domain.TaskID) bool {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if _, busy := s.starting[id]; busy {
		return false
	}
	s.starting[id] = struct{}{}
	return true
}

func (s *Service) endStart(id domain.TaskID) {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	delete(s.starting, id)
}

func (s *Service) goalOf(ctx context.Context, t domain.Task) (domain.Goal, error) {
	if !t.InGoal() {
		return domain.Goal{}, nil
	}
	return s.store.GetGoal(ctx, t.GoalID())
}

func (s *Service) failuresOf(ctx context.Context, t domain.Task) []Failure {
	if t.Submitted() == (domain.Subject{}) {
		return nil
	}
	receipts, err := s.store.Receipts(ctx, t.ID())
	if err != nil {
		s.settings.Logger.Warn("work: the failed checks could not be read for the next prompt", "task", t.ID().String(), "error", err)
		return nil
	}
	var failures []Failure
	for _, r := range receipts {
		if !r.On(t.Delivery()) || r.Verdict() != domain.VerdictFail {
			continue
		}
		summary := ""
		for _, e := range r.Evidence() {
			summary += e.Summary + "\n"
		}
		gate := r.Gate().String()
		if r.Root() != "" {
			gate += " in the root " + r.Root().String()
		}
		consult, _ := domain.ConsultedRole(r.Gate())
		failures = append(failures, Failure{Gate: gate, Summary: summary, Review: r.Review(), Consult: consult})
	}
	return failures
}

func (s *Service) Resume(ctx context.Context, taskID string) (task.TaskView, error) {
	current, err := s.activeTask(ctx, taskID)
	if err != nil {
		return task.TaskView{}, err
	}
	if err := s.runs.Resume(ctx, current.Run()); err != nil {
		return task.TaskView{}, err
	}
	return task.ViewOfTask(current), nil
}

func (s *Service) Stop(ctx context.Context, taskID string) (task.TaskView, error) {
	current, err := s.activeTask(ctx, taskID)
	if err != nil {
		return task.TaskView{}, err
	}
	if current.InGoal() {
		defer s.hold(current.ID())()
	}
	stopErr := s.runs.Stop(ctx, current.Run())
	if stopErr != nil && !stillStarting(stopErr) {
		return task.TaskView{}, stopErr
	}
	s.release(context.WithoutCancel(ctx), current.Run(), domain.ReleaseRunStopped)
	if stopErr != nil {
		s.stopLateRun(current.Run())
	}
	return task.ViewOfTask(current), nil
}

func stillStarting(err error) bool {
	return errors.Is(err, domain.ErrNotFound) || errors.Is(err, run.ErrRunBusy)
}

func (s *Service) hold(id domain.TaskID) (unhold func()) {
	s.holdMu.Lock()
	defer s.holdMu.Unlock()
	s.held[id] = struct{}{}
	return func() {
		s.holdMu.Lock()
		defer s.holdMu.Unlock()
		delete(s.held, id)
	}
}

func (s *Service) isHeld(id domain.TaskID) bool {
	s.holdMu.Lock()
	defer s.holdMu.Unlock()
	_, held := s.held[id]
	return held
}

func (s *Service) activeTask(ctx context.Context, taskID string) (domain.Task, error) {
	id, err := domain.ParseTaskID(taskID)
	if err != nil {
		return domain.Task{}, err
	}
	current, err := s.store.GetTask(ctx, id)
	if err != nil {
		return domain.Task{}, err
	}
	if current.State() != domain.TaskStateActive {
		return domain.Task{}, fmt.Errorf("%w: a %s task has no run to act on", domain.ErrConflict, current.State())
	}
	return current, nil
}

func (s *Service) runsOf(ctx context.Context, id domain.TaskID) ([]domain.RunID, error) {
	history, err := task.WholeHistory(ctx, s.store, id)
	if err != nil {
		return nil, err
	}
	var runs []domain.RunID
	for _, e := range history {
		if started, ok := e.(domain.TaskStarted); ok {
			runs = append(runs, started.RunID)
		}
	}
	return runs, nil
}

func (s *Service) taskOfRun(ctx context.Context, id domain.RunID) (domain.Task, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	current, ok := board.ActiveTaskOfRun(id)
	if !ok {
		return domain.Task{}, fmt.Errorf("%w: %s", errors.Join(ErrNoActiveRun, domain.ErrConflict), id)
	}
	return current, nil
}

func (s *Service) Submit(ctx context.Context, id domain.RunID, checklist []domain.ChecklistEntry, review domain.ReviewChoiceInput, consult domain.ConsultInput) (Submission, error) {
	ctx = context.WithoutCancel(ctx)
	current, err := s.taskOfRun(ctx, id)
	if err != nil {
		return Submission{}, err
	}
	if current.Kind() == domain.KindResearch {
		return Submission{}, fmt.Errorf("%w: a research task is handed in with research_submit and a report, not with a commit", domain.ErrConflict)
	}
	project, err := s.store.GetProject(ctx, current.ProjectID())
	if err != nil {
		return Submission{}, err
	}
	delivered, err := s.deliveryOf(ctx, current, project)
	if err != nil {
		return Submission{}, err
	}
	if _, err := domain.NewDelivery(delivered); err != nil {
		return Submission{}, fmt.Errorf("%w: %s", domain.ErrInvalid, nothingYet(project, current))
	}
	pin, delivered, err := s.meetGoal(ctx, current, delivered)
	if err != nil {
		return Submission{}, err
	}
	delivery, err := domain.NewDelivery(delivered)
	if err != nil {
		return Submission{}, fmt.Errorf("%w: the goal already holds every commit of your branch, so there is nothing new to hand in. Commit what is still missing, or call work_block and name the task that already did the work", domain.ErrInvalid)
	}
	return s.handIn(ctx, id, current, pin, delivery, checklist, review, consult)
}

func (s *Service) meetGoal(ctx context.Context, t domain.Task, delivered []domain.RootSubject) (domain.Pin, []domain.RootSubject, error) {
	if s.goals == nil || !t.InGoal() {
		return t.Pin(), delivered, nil
	}
	met, err := s.goals.Meet(ctx, t, delivered)
	switch {
	case errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrInvalid):
		return domain.Pin{}, nil, err
	case err != nil:
		s.settings.Logger.Warn("work: the merge into the goal could not be tried at the hand-in, the merge step will report it", "task", t.ID().String(), "error", err)
		return t.Pin(), delivered, nil
	case met.Report != "":
		return domain.Pin{}, nil, fmt.Errorf("%w: %s", domain.ErrConflict, met.Report)
	}
	return met.Pin, met.Delivered, nil
}

func nothingYet(project domain.Project, t domain.Task) string {
	folders, repositories := 0, 0
	for _, base := range t.Pin().Bases() {
		if root, ok := project.Root(base.Root); ok && root.IsFolder() {
			folders++
		} else {
			repositories++
		}
	}
	switch {
	case repositories == 0:
		return "nothing changed in the folder yet, change the files the task needs first"
	case folders > 0:
		return "nothing changed yet: commit your work in a repository root or change files in a folder root first"
	}
	return "nothing is committed on the task branch yet, commit your work first"
}

func (s *Service) deliveryOf(ctx context.Context, t domain.Task, project domain.Project) ([]domain.RootSubject, error) {
	var delivered []domain.RootSubject
	for _, base := range t.Pin().Bases() {
		root, ok := project.Root(base.Root)
		if !ok {
			return nil, fmt.Errorf("%w: the root %s is no longer in the project", domain.ErrConflict, base.Root)
		}
		if root.IsFolder() {
			changed, err := s.source.Folder(ctx, t, root)
			if err != nil {
				return nil, fmt.Errorf("work: list the folder of the root %s: %w", base.Root, err)
			}
			delivered = append(delivered, changed)
			continue
		}
		head, err := s.source.Head(ctx, root.Repository(), t.Branch())
		if err != nil {
			return nil, fmt.Errorf("work: read the task branch in %s: %w", base.Root, err)
		}
		if head.Commit() == base.Commit {
			head = domain.Subject{}
		}
		delivered = append(delivered, domain.RootSubject{Root: base.Root, Subject: head})
	}
	return delivered, nil
}

func (s *Service) SubmitReport(ctx context.Context, id domain.RunID, input domain.ResearchInput, review domain.ReviewChoiceInput) (Submission, error) {
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	ctx = context.WithoutCancel(ctx)
	current, err := s.taskOfRun(ctx, id)
	if err != nil {
		return Submission{}, err
	}
	if current.Kind() != domain.KindResearch {
		return Submission{}, fmt.Errorf("%w: only a research task is handed in with a report", domain.ErrConflict)
	}
	evidence, err := s.Evidence(ctx, current)
	if err != nil {
		return Submission{}, fmt.Errorf("work: find what the task read: %w", err)
	}
	report, err := parseReport(current, input, evidence)
	if problems, listed := errors.AsType[domain.ResearchProblems](err); listed {
		s.settings.Logger.Info(ReportRefusedLog, "task", current.ID().String(), "run", id.String(), "problems", []string(problems))
	}
	if err != nil {
		return Submission{}, err
	}
	author, err := s.store.Get(ctx, current.Persona())
	if err != nil {
		return Submission{}, err
	}
	project, err := s.store.GetProject(ctx, current.ProjectID())
	if err != nil {
		return Submission{}, err
	}
	body := domain.RenderResearch(current.Contract().Objective(), author.Name().String(), report)
	subject, err := s.source.CommitReport(ctx, current, project, author, body)
	if err != nil {
		return Submission{}, fmt.Errorf("work: commit the report: %w", err)
	}
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: project.Home().ID(), Subject: subject}})
	if err != nil {
		return Submission{}, err
	}
	return s.handIn(ctx, id, current, current.Pin(), delivery, report.Checklist(), review, domain.ConsultInput{})
}

func parseReport(current domain.Task, input domain.ResearchInput, evidence domain.ResearchEvidence) (domain.ResearchReport, error) {
	report, err := domain.ParseResearchReportFrom(input, evidence)
	problems, listed := errors.AsType[domain.ResearchProblems](err)
	if err != nil && !listed {
		return domain.ResearchReport{}, err
	}
	if _, mismatch := domain.ParseChecklist(current.Contract().Criteria(), input.Checklist); mismatch != nil {
		problems = append(problems, mismatch.Error())
		return domain.ResearchReport{}, problems
	}
	if listed {
		return domain.ResearchReport{}, problems
	}
	return report, nil
}

func (s *Service) handIn(ctx context.Context, id domain.RunID, current domain.Task, pin domain.Pin, delivery domain.Delivery, checklist []domain.ChecklistEntry, review domain.ReviewChoiceInput, consult domain.ConsultInput) (Submission, error) {
	var asked domain.ReviewChoice
	if review != (domain.ReviewChoiceInput{}) {
		var err error
		if asked, err = domain.ParseReviewChoice(review, domain.ChosenByBuilder); err != nil {
			return Submission{}, err
		}
	}
	var raisedNow, consultedNow bool
	handedIn, err := s.store.UpdateTask(ctx, current.ID(), func(t domain.Task) (domain.Task, []domain.Event, error) {
		var raised, consulted []domain.Event
		var err error
		if !pin.Equal(t.Pin()) {
			if t, err = t.MeetGoal(pin); err != nil {
				return t, nil, err
			}
		}
		if !asked.IsZero() {
			if t, raised, err = t.AskForReview(asked, s.env.Now()); err != nil {
				return t, nil, err
			}
		}
		if consult != (domain.ConsultInput{}) {
			if t, consulted, err = t.AskForConsult(consult, s.env.Now()); err != nil {
				return t, nil, err
			}
		}
		raisedNow, consultedNow = len(raised) > 0, len(consulted) > 0
		t, submitted, err := t.SubmitDelivery(id, delivery, checklist, s.env.Now())
		return t, slices.Concat(raised, consulted, submitted), err
	})
	if err != nil {
		return Submission{}, err
	}
	queue := s.submit
	taskID := current.ID()
	s.stopThen(id, func() {
		if queue != nil {
			queue(taskID)
		}
	})
	submission := Submission{Commit: delivery.Subject().Commit()}
	if !asked.IsZero() {
		submission.Review, submission.Raised = handedIn.Review().Level(), raisedNow
	}
	if consult != (domain.ConsultInput{}) {
		submission.Consult, submission.Consulted = domain.Role(strings.TrimSpace(consult.Role)), consultedNow
	}
	if roots := delivery.Roots(); len(roots) > 1 || delivery.InFolders() {
		submission.Roots = roots
	}
	return submission, nil
}

func (s *Service) block(ctx context.Context, id domain.RunID, reason string) error {
	ctx = context.WithoutCancel(ctx)
	current, err := s.taskOfRun(ctx, id)
	if err != nil {
		return err
	}
	left := s.leftInPlace(ctx, current)
	if _, err := s.store.UpdateTask(ctx, current.ID(), func(t domain.Task) (domain.Task, []domain.Event, error) {
		noted, err := noteLeft(t, id, left, s.env.Now())
		if err != nil {
			return t, nil, err
		}
		blocked, events, err := t.Block(id, reason, s.env.Now())
		return blocked, append(noted, events...), err
	}); err != nil {
		return err
	}
	s.stopThen(id, nil)
	return nil
}

func (s *Service) leftInPlace(ctx context.Context, t domain.Task) string {
	project, err := s.store.GetProject(ctx, t.ProjectID())
	if err != nil {
		return ""
	}
	var left []domain.RootSubject
	for _, base := range t.Pin().Bases() {
		root, ok := project.Root(base.Root)
		if !ok || !root.IsFolder() {
			continue
		}
		changed, err := s.source.Folder(ctx, t, root)
		if err != nil {
			s.settings.Logger.Warn("work: the changes left in a folder root could not be listed", "task", t.ID().String(), "root", base.Root.String(), "error", err)
			continue
		}
		left = append(left, changed)
	}
	return domain.LeftInPlace(left)
}

func noteLeft(t domain.Task, id domain.RunID, left string, at time.Time) ([]domain.Event, error) {
	if left == "" {
		return nil, nil
	}
	_, events, err := t.Note(id, left, at)
	return events, err
}

func (s *Service) RunBreakerTripped(id domain.RunID, trip domain.BreakerTrip) {
	var err error
	if trip.Action == domain.BreakerStop {
		err = s.block(s.ctx, id, trip.StopReason())
	}
	if err != nil && !errors.Is(err, ErrNoActiveRun) {
		s.settings.Logger.Warn("work: the task of a run stopped by a circuit breaker could not be moved", "run", id.String(), "breaker", string(trip.Breaker), "error", err)
	}
}

func (s *Service) Note(ctx context.Context, id domain.RunID, text string) error {
	ctx = context.WithoutCancel(ctx)
	current, err := s.taskOfRun(ctx, id)
	if err != nil {
		return err
	}
	_, err = s.store.UpdateTask(ctx, current.ID(), func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Note(id, text, s.env.Now())
	})
	return err
}

func (s *Service) stopThen(id domain.RunID, then func()) {
	s.group.Go(func() {
		if err := s.runs.Stop(s.ctx, id); err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			s.settings.Logger.Warn("work: the run could not be stopped after it handed its work in", "run", id.String(), "error", err)
		}
		if then != nil {
			then()
		}
	})
}

func (s *Service) RunEnded(id domain.RunID, outcome domain.Outcome) {
	reason := domain.ReleaseRunStopped
	if outcome != domain.OutcomeStopped {
		reason = domain.ReleaseRunFailed
	}
	s.group.Go(func() {
		s.release(s.ctx, id, reason)
		s.restartWaiting(s.ctx)
		if s.ended != nil {
			s.ended()
		}
	})
}

func (s *Service) LaneOpened() {
	s.group.Go(func() { s.restartWaiting(s.ctx) })
}

func (s *Service) restartWaiting(ctx context.Context) {
	s.pumpMu.Lock()
	defer s.pumpMu.Unlock()
	board, err := s.store.Board(ctx)
	if err != nil {
		s.settings.Logger.Warn("work: the tasks waiting for another try could not be read", "error", err)
		return
	}
	for _, t := range board.Tasks {
		if t.State() != domain.TaskStateChangesRequested || !s.triesAgain(t) || t.InGoal() {
			continue
		}
		if _, err := s.Start(ctx, StartInput{TaskID: t.ID().String(), PersonaID: t.Persona().String()}); err != nil && !errors.Is(err, context.Canceled) {
			s.settings.Logger.Info("work: a task waiting for another try could not start yet", "task", t.ID().String(), "error", err)
		}
	}
}

func (s *Service) release(ctx context.Context, id domain.RunID, reason domain.ReleaseReason) {
	defer s.runs.Close(id)
	current, err := s.taskOfRun(ctx, id)
	if err != nil {
		return
	}
	left := s.leftInPlace(ctx, current)
	_, err = s.store.UpdateTask(ctx, current.ID(), func(t domain.Task) (domain.Task, []domain.Event, error) {
		noted, err := noteLeft(t, id, left, s.env.Now())
		if err != nil {
			return t, nil, err
		}
		released, events, err := t.Release(id, reason, s.env.Now())
		events = append(noted, events...)
		if err != nil || !s.isHeld(t.ID()) {
			return released, events, err
		}
		deferred, more, err := released.Defer(s.env.Now())
		return deferred, append(events, more...), err
	})
	if err != nil && !errors.Is(err, domain.ErrConflict) {
		s.settings.Logger.Error("work: the task could not be released", "task", current.ID().String(), "run", id.String(), "error", err)
	}
}

func (s *Service) Settled(ctx context.Context, t domain.Task) {
	if finished(t) {
		s.TidyProject(ctx, t.ProjectID())
		return
	}
	if t.State() != domain.TaskStateChangesRequested || !s.triesAgain(t) || t.InGoal() {
		return
	}
	s.group.Go(func() {
		if _, err := s.Start(s.ctx, StartInput{TaskID: t.ID().String(), PersonaID: t.Persona().String()}); err != nil && !errors.Is(err, context.Canceled) {
			s.settings.Logger.Warn("work: the task could not go back to its persona", "task", t.ID().String(), "error", err)
		}
	})
}

func (s *Service) triesAgain(t domain.Task) bool {
	return t.Attempts() < s.settings.MaxAttempts || t.OwnerAskWaits()
}

func (s *Service) SendBack(ctx context.Context, id domain.TaskID, commit string, comments []domain.LineComment) error {
	current, err := s.store.GetTask(ctx, id)
	if err != nil {
		return err
	}
	builder, err := s.store.Get(ctx, current.Persona())
	if err != nil {
		return err
	}
	if err := takesNewWork(builder); err != nil {
		return err
	}
	sent, err := s.store.UpdateTask(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.SendBack(commit, comments, s.env.Now())
	})
	if err != nil {
		return err
	}
	s.Settled(context.WithoutCancel(ctx), sent)
	return nil
}

func (s *Service) Context(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	current, err := s.taskOfRun(ctx, id)
	if errors.Is(err, ErrNoActiveRun) {
		return run.TaskRun{}, false, nil
	}
	if err != nil {
		return run.TaskRun{}, false, err
	}
	project, err := s.store.GetProject(ctx, current.ProjectID())
	if err != nil {
		return run.TaskRun{}, false, err
	}
	author, err := s.store.Get(ctx, current.Persona())
	if err != nil {
		return run.TaskRun{}, false, err
	}
	runs, err := s.runsOf(ctx, current.ID())
	if err != nil {
		return run.TaskRun{}, false, err
	}
	place := PlaceOf(current, project)
	if current.Kind() == domain.KindResearch {
		access, err := s.runs.OpenResearch(ctx, id, s)
		if err != nil {
			return run.TaskRun{}, false, err
		}
		return TaskRunOf(access, place, author, runs), true, nil
	}
	access, err := s.runs.Open(ctx, id, s)
	if err != nil {
		return run.TaskRun{}, false, err
	}
	return TaskRunOf(access, place, author, runs), true, nil
}

func (s *Service) Recover(ctx context.Context) error {
	board, err := s.store.Board(ctx)
	if err != nil {
		return err
	}
	for _, t := range board.Tasks {
		if t.State() != domain.TaskStateActive {
			continue
		}
		if err := s.releaseLeftover(ctx, t); err != nil {
			return err
		}
	}
	s.restartWaiting(ctx)
	return nil
}

func (s *Service) releaseLeftover(ctx context.Context, t domain.Task) error {
	if !s.beginStart(t.ID()) {
		return nil
	}
	defer s.endStart(t.ID())
	state, found, err := s.runs.State(ctx, t.Run())
	if err != nil {
		return err
	}
	if !found || state == string(domain.RunStateEnded) {
		s.release(ctx, t.Run(), domain.ReleaseRunFailed)
	}
	return nil
}

func (s *Service) Drain() {
	s.cancel()
	s.group.Close()
}

func (s *Service) Wait() { s.group.Wait() }
