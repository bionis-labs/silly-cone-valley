package task

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

type Environment interface {
	Now() time.Time
	NewID() string
}

type Service struct {
	pulls       PullStates
	repo        Repository
	git         Repositories
	identity    RepositoryIdentity
	env         Environment
	opener      Opener
	personas    Personas
	engineRoot  string
	compare     func(tasks []domain.Task, stop func() bool) domain.ClaimsReport
	claims      claimsCache
	log         *slog.Logger
	afterCancel func(ctx context.Context, t domain.Task)
	afterMove   func(ctx context.Context, t domain.Task)
	afterReview func(ctx context.Context, t domain.Task)
	afterRemove func(ctx context.Context, project domain.ProjectID, root domain.Root)
	afterChange func()
}

func (s *Service) AfterChange(observe func()) *Service {
	s.afterChange = observe
	return s
}

func (s *Service) changed() {
	if s.afterChange != nil {
		s.afterChange()
	}
}

func (s *Service) AfterRootRemoved(observe func(ctx context.Context, project domain.ProjectID, root domain.Root)) *Service {
	s.afterRemove = observe
	return s
}

func (s *Service) AfterCancel(observe func(ctx context.Context, t domain.Task)) *Service {
	s.afterCancel = observe
	return s
}

func (s *Service) AfterMove(observe func(ctx context.Context, t domain.Task)) *Service {
	s.afterMove = observe
	return s
}

func (s *Service) AfterReviewSet(observe func(ctx context.Context, t domain.Task)) *Service {
	s.afterReview = observe
	return s
}

func (s *Service) WithPersonas(personas Personas) *Service {
	s.personas = personas
	return s
}

func (s *Service) WithIdentity(identity RepositoryIdentity) *Service {
	s.identity = identity
	return s
}

func (s *Service) WithOpener(opener Opener) *Service {
	s.opener = opener
	return s
}

func (s *Service) WithEngineRoot(root string) *Service {
	s.engineRoot = root
	return s
}

func (s *Service) OpenLink(ctx context.Context, id, root, link string) error {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return err
	}
	t, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	rootID, err := domain.ParseRootID(root)
	if err != nil {
		return err
	}
	landing := domain.LandingIn(t.Landings(), rootID)
	var address string
	switch link {
	case "pull_request":
		address = landing.PullRequest()
	case "compare":
		address = landing.Compare()
	default:
		return fmt.Errorf("%w: link is not pull_request or compare", domain.ErrInvalid)
	}
	if address == "" {
		return fmt.Errorf("%w: this task has no %s address in the root %s", domain.ErrConflict, link, rootID)
	}
	if s.opener == nil {
		return fmt.Errorf("%w: this engine cannot open a browser", domain.ErrConflict)
	}
	return s.opener.Open(ctx, address)
}

func New(repo Repository, git Repositories, env Environment) *Service {
	return &Service{repo: repo, git: git, env: env, log: slog.New(slog.DiscardHandler), compare: domain.ClaimsUntil}
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

type AddProjectInput struct {
	Name       string
	Root       string
	Kind       string
	Repository string
	BaseBranch string
}

type ContractInput = domain.ContractInput

type CreateTaskInput struct {
	ProjectID string
	Contract  ContractInput
	Labels    domain.TaskLabelsInput
}

type SetReviewInput struct {
	TaskID   string
	Level    string
	Reason   string
	Consults *[]domain.ConsultInput
}

type EditTaskInput struct {
	TaskID   string
	Contract ContractInput
	Role     string
}

func (s *Service) AddProject(ctx context.Context, in AddProjectInput) (ProjectView, error) {
	name, err := domain.ParseName(in.Name)
	if err != nil {
		return ProjectView{}, err
	}
	root, err := s.newRoot(ctx, in.Root, in.Kind, in.Repository, in.BaseBranch)
	if err != nil {
		return ProjectView{}, err
	}
	if err := s.refuseTaken(ctx, root, ""); err != nil {
		return ProjectView{}, err
	}
	id, err := domain.ParseProjectID(s.env.NewID())
	if err != nil {
		return ProjectView{}, err
	}
	project, events := domain.AddProject(id, name, root, s.env.Now())
	if err := s.repo.SaveProject(ctx, project, events...); err != nil {
		return ProjectView{}, err
	}
	return ViewOfProject(project, nil), nil
}

func (s *Service) newRoot(ctx context.Context, id, kind, path, branchName string) (domain.Root, error) {
	if kind == "" {
		return s.repositoryRoot(ctx, id, path, branchName)
	}
	parsed, err := domain.ParseRootKind(kind)
	switch {
	case err != nil:
		return domain.Root{}, err
	case parsed == domain.RootFolder:
		return s.folderRoot(ctx, id, path, branchName)
	}
	return s.repositoryRoot(ctx, id, path, branchName)
}

func (s *Service) folderRoot(ctx context.Context, id, path, branchName string) (domain.Root, error) {
	folder, err := domain.ParseRepository(path)
	if err != nil {
		return domain.Root{}, &domain.ValidationError{Field: "repository", Reason: "must be a clean absolute path to a folder"}
	}
	if branchName != "" {
		return domain.Root{}, &domain.ValidationError{Field: "branch", Reason: "a folder has no branch: leave it empty"}
	}
	rootID := domain.RootIDOf(folder)
	if id != "" {
		if rootID, err = domain.ParseRootID(id); err != nil {
			return domain.Root{}, err
		}
	}
	resolved, err := s.git.ResolveFolder(ctx, folder)
	for _, path := range []domain.Repository{folder, resolved} {
		if domain.OutsideTheEngine(path, s.engineRoot) != nil {
			return domain.Root{}, fmt.Errorf("%w: %s is the app's own folder, holds it or is inside it. Choose a folder outside %s.", domain.ErrInvalid, echoed(folder.String()), echoed(s.engineRoot))
		}
	}
	if err != nil {
		return domain.Root{}, s.unusable(ctx, folder, domain.Branch{}, err)
	}
	return domain.NewFolderRoot(rootID, resolved), nil
}

func (s *Service) repositoryRoot(ctx context.Context, id, path, branchName string) (domain.Root, error) {
	repository, err := domain.ParseRepository(path)
	if err != nil {
		return domain.Root{}, err
	}
	if domain.OutsideTheEngine(repository, s.engineRoot) != nil {
		return domain.Root{}, fmt.Errorf("%w: %s is the app's own folder, holds it or is inside it. Choose a repository outside %s.", domain.ErrInvalid, echoed(repository.String()), echoed(s.engineRoot))
	}
	branch, err := domain.ParseBranch(branchName)
	if err != nil {
		return domain.Root{}, err
	}
	rootID := domain.RootIDOf(repository)
	if id != "" {
		if rootID, err = domain.ParseRootID(id); err != nil {
			return domain.Root{}, err
		}
	}
	if _, err := s.git.BaseCommit(ctx, repository, branch); err != nil {
		return domain.Root{}, s.unusable(ctx, repository, branch, err)
	}
	return domain.NewRepositoryRoot(rootID, repository, branch), nil
}

func (s *Service) refuseTaken(ctx context.Context, candidate domain.Root, self domain.ProjectID) error {
	board, err := s.repo.Board(ctx)
	if err != nil {
		return err
	}
	if err := refuseOverlap(board.Projects, candidate, self); err != nil || candidate.IsFolder() {
		return err
	}
	var identity string
	if s.identity != nil {
		identity, _ = s.identity.Identity(ctx, candidate.Repository())
	}
	for _, p := range board.Projects {
		for _, r := range p.Roots() {
			if p.ID() == self && r.ID() == candidate.ID() || r.Branch() != candidate.Branch() {
				continue
			}
			if r.Repository() == candidate.Repository() || identity != "" && s.sameRepository(ctx, r.Repository(), identity) {
				return &domain.ConflictError{Reason: "this repository and branch are already a root of a project"}
			}
		}
	}
	return nil
}

func refuseOverlap(projects []domain.Project, candidate domain.Root, self domain.ProjectID) error {
	for _, p := range projects {
		if p.ID() == self {
			continue
		}
		for _, r := range p.Roots() {
			if err := overlap(p, r, candidate); err != nil {
				return err
			}
		}
	}
	return nil
}

func overlap(p domain.Project, r, candidate domain.Root) error {
	name, path := echoed(p.Name().String()), candidate.Repository()
	switch {
	case r.IsFolder() && candidate.IsFolder() && domain.Nested(r.Repository(), path):
		return &domain.ConflictError{Reason: fmt.Sprintf("this folder is the folder root %s of the project %s, or inside or above it. A folder belongs to one project.", r.ID(), name)}
	case candidate.IsFolder() && domain.Holds(path, r.Repository()):
		return &domain.ConflictError{Reason: fmt.Sprintf("this folder holds the repository %s, the root %s of the project %s. A folder root may not hold another project's root, because its tasks change everything in it in place.", echoed(r.Repository().String()), r.ID(), name)}
	case r.IsFolder() && domain.Holds(r.Repository(), path):
		return &domain.ConflictError{Reason: fmt.Sprintf("this repository is inside the folder %s, the folder root %s of the project %s, whose tasks change everything in it in place. Choose a repository outside it.", echoed(r.Repository().String()), r.ID(), name)}
	}
	return nil
}

func (s *Service) refuseSameRepository(ctx context.Context, project domain.Project, candidate domain.Root) error {
	if s.identity == nil || candidate.IsFolder() {
		return nil
	}
	identity, _ := s.identity.Identity(ctx, candidate.Repository())
	remote, _ := s.identity.Remote(ctx, candidate.Repository())
	key := domain.RemoteKey(remote)
	for _, r := range project.Roots() {
		if r.IsFolder() {
			continue
		}
		if identity != "" && s.sameRepository(ctx, r.Repository(), identity) {
			return &domain.ConflictError{Reason: fmt.Sprintf("%s is the same git repository as the root %s of this project. A project holds each repository once; to work on another branch, move that root.", echoed(candidate.Repository().String()), r.ID())}
		}
		if other, err := s.identity.Remote(ctx, r.Repository()); key != "" && err == nil && domain.RemoteKey(other) == key {
			return &domain.ConflictError{Reason: fmt.Sprintf("%s pushes to the same remote as the root %s of this project, so their goal branches would meet there. Add only one of them.", echoed(candidate.Repository().String()), r.ID())}
		}
	}
	return nil
}

func (s *Service) sameRepository(ctx context.Context, repository domain.Repository, identity string) bool {
	other, err := s.identity.Identity(ctx, repository)
	return err == nil && other == identity
}

func (s *Service) projectRoot(ctx context.Context, projectID, rootID string) (domain.Project, domain.Root, error) {
	id, err := domain.ParseProjectID(projectID)
	if err != nil {
		return domain.Project{}, domain.Root{}, err
	}
	current, err := s.repo.GetProject(ctx, id)
	if err != nil {
		return domain.Project{}, domain.Root{}, err
	}
	if rootID == "" {
		return current, current.Home(), nil
	}
	parsed, err := domain.ParseRootID(rootID)
	if err != nil {
		return domain.Project{}, domain.Root{}, err
	}
	root, ok := current.Root(parsed)
	if !ok {
		return domain.Project{}, domain.Root{}, &domain.ValidationError{Field: "root", Reason: parsed.String() + " is not a root of this project"}
	}
	return current, root, nil
}

func (s *Service) changeProject(ctx context.Context, id domain.ProjectID, atRest func(ProjectWork) error, change func(domain.Project) (domain.Project, []domain.Event, error)) (ProjectView, error) {
	updated, err := s.repo.UpdateProjectWithWork(ctx, id, func(p domain.Project, work ProjectWork) (domain.Project, []domain.Event, error) {
		if err := atRest(work); err != nil {
			return p, nil, err
		}
		return change(p)
	})
	if err != nil {
		return ProjectView{}, err
	}
	s.changed()
	return ViewOfProject(updated, nil), nil
}

type AddRootInput struct {
	ProjectID  string
	Root       string
	Kind       string
	Repository string
	Branch     string
}

type preparedRoot struct {
	project domain.Project
	root    domain.Root
}

func (s *Service) prepareAddRoot(ctx context.Context, in AddRootInput) (preparedRoot, error) {
	id, err := domain.ParseProjectID(in.ProjectID)
	if err != nil {
		return preparedRoot{}, err
	}
	current, err := s.repo.GetProject(ctx, id)
	if err != nil {
		return preparedRoot{}, err
	}
	if err := s.refuse(ctx, current, rootsAtRest); err != nil {
		return preparedRoot{}, err
	}
	root, err := s.newRoot(ctx, in.Root, in.Kind, in.Repository, in.Branch)
	if err != nil {
		return preparedRoot{}, err
	}
	if err := s.refuseTaken(ctx, root, ""); err != nil {
		return preparedRoot{}, err
	}
	if _, _, err := current.AddRoot(root, s.env.Now()); err != nil {
		return preparedRoot{}, err
	}
	if err := s.refuseSameRepository(ctx, current, root); err != nil {
		return preparedRoot{}, err
	}
	return preparedRoot{project: current, root: root}, nil
}

func (s *Service) AddRoot(ctx context.Context, in AddRootInput) (ProjectView, error) {
	prepared, err := s.prepareAddRoot(ctx, in)
	if err != nil {
		return ProjectView{}, err
	}
	return s.changeProject(ctx, prepared.project.ID(), rootsAtRest, func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.AddRoot(prepared.root, s.env.Now())
	})
}

type RootInput struct {
	ProjectID string
	Root      string
}

func (s *Service) RemoveRoot(ctx context.Context, in RootInput) (ProjectView, error) {
	current, root, err := s.projectRoot(ctx, in.ProjectID, in.Root)
	if err != nil {
		return ProjectView{}, err
	}
	if err := s.refuse(ctx, current, rootsAtRest); err != nil {
		return ProjectView{}, err
	}
	view, err := s.changeProject(ctx, current.ID(), rootsAtRest, func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.RemoveRoot(root.ID(), s.env.Now())
	})
	if err == nil && s.afterRemove != nil {
		s.afterRemove(context.WithoutCancel(ctx), current.ID(), root)
	}
	return view, err
}

type SetRootInput struct {
	ProjectID string
	Root      string
	Branch    string
}

func (s *Service) prepareSetRoot(ctx context.Context, in SetRootInput) (preparedRoot, error) {
	current, root, err := s.projectRoot(ctx, in.ProjectID, in.Root)
	if err != nil {
		return preparedRoot{}, err
	}
	if err := s.refuse(ctx, current, rootsAtRest); err != nil {
		return preparedRoot{}, err
	}
	if root.IsFolder() {
		return preparedRoot{}, &domain.ConflictError{Reason: fmt.Sprintf("the root %s is a folder, so it has no branch to change", root.ID())}
	}
	moved, err := s.repositoryRoot(ctx, root.ID().String(), root.Repository().String(), in.Branch)
	if err != nil {
		return preparedRoot{}, err
	}
	if _, _, err := current.ChangeRoot(root.ID(), moved.Branch(), s.env.Now()); err != nil {
		return preparedRoot{}, err
	}
	if err := s.refuseTaken(ctx, moved, current.ID()); err != nil {
		return preparedRoot{}, err
	}
	return preparedRoot{project: current, root: moved}, nil
}

func (s *Service) SetRoot(ctx context.Context, in SetRootInput) (ProjectView, error) {
	prepared, err := s.prepareSetRoot(ctx, in)
	if err != nil {
		return ProjectView{}, err
	}
	return s.changeProject(ctx, prepared.project.ID(), rootsAtRest, func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.ChangeRoot(prepared.root.ID(), prepared.root.Branch(), s.env.Now())
	})
}

func rootsAtRest(work ProjectWork) error { return domain.RootsAtRest(work.Tasks, work.Goals) }

func (s *Service) refuse(ctx context.Context, project domain.Project, atRest func(ProjectWork) error) error {
	board, err := s.repo.Board(ctx)
	if err != nil {
		return err
	}
	var work ProjectWork
	for _, t := range board.Tasks {
		if t.ProjectID() == project.ID() {
			work.Tasks = append(work.Tasks, t)
		}
	}
	for _, g := range board.Goals {
		if g.ProjectID() == project.ID() {
			work.Goals = append(work.Goals, g)
		}
	}
	return atRest(work)
}

const maxEchoedInput = 120

func echoed(input string) string {
	var b strings.Builder
	for i, r := range input {
		if i >= maxEchoedInput {
			b.WriteString("...")
			break
		}
		if r < ' ' || r > '~' {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func ended(text string) string {
	if strings.HasSuffix(text, "...") {
		return text
	}
	return text + "."
}

func (s *Service) unusable(ctx context.Context, repository domain.Repository, branch domain.Branch, cause error) error {
	s.log.WarnContext(ctx, "task: the repository of a new project could not be read", "repository", repository.String(), "branch", branch.String(), "error", cause)
	path, name := echoed(repository.String()), echoed(branch.String())
	switch {
	case errors.Is(cause, ErrNoFolder):
		return fmt.Errorf("%w: There is no folder at %s. Check the path and try again.", domain.ErrInvalid, path)
	case errors.Is(cause, ErrNotRepository):
		return fmt.Errorf("%w: %s is not a git repository. Choose the folder that contains .git, or add it as a folder.", domain.ErrInvalid, path)
	case errors.Is(cause, ErrRepositoryTop):
		return fmt.Errorf("%w: %s is a git repository. Add it as a repository with its branch: tasks then work in worktrees on their own branches and the work ships as a pull request.", domain.ErrInvalid, path)
	case errors.Is(cause, ErrBareRepository):
		return fmt.Errorf("%w: %s is a bare repository. Pick a repository with a working folder, not a bare one.", domain.ErrInvalid, path)
	case errors.Is(cause, ErrNoBranch):
		return fmt.Errorf("%w: %s has no branch named %s Enter a branch that exists.", domain.ErrInvalid, path, ended(name))
	}
	return fmt.Errorf("%w: %s could not be read. The engine log has the reason.", domain.ErrInvalid, path)
}

func (s *Service) CreateTask(ctx context.Context, in CreateTaskInput) (TaskView, error) {
	projectID, err := domain.ParseProjectID(in.ProjectID)
	if err != nil {
		return TaskView{}, err
	}
	if _, err := s.repo.GetProject(ctx, projectID); err != nil {
		return TaskView{}, err
	}
	contract, err := domain.ParseContract(in.Contract)
	if err != nil {
		return TaskView{}, err
	}
	labels, err := domain.ParseTaskLabels(in.Labels)
	if err != nil {
		return TaskView{}, err
	}
	if err := s.checkOwner(ctx, labels.Owner()); err != nil {
		return TaskView{}, err
	}
	id, err := domain.ParseTaskID(s.env.NewID())
	if err != nil {
		return TaskView{}, err
	}
	created, events := domain.CreateLabelledTask(id, projectID, contract, labels, s.env.Now())
	if err := s.repo.SaveTask(ctx, created, events...); err != nil {
		return TaskView{}, err
	}
	return ViewOfTask(created), nil
}

func (s *Service) checkOwner(ctx context.Context, owner domain.PersonaID) error {
	if owner == "" {
		return nil
	}
	if s.personas == nil {
		return &domain.ValidationError{Field: "owner", Reason: "cannot be checked because this engine has no roster"}
	}
	persona, err := s.personas.Get(ctx, owner)
	switch {
	case errors.Is(err, domain.ErrNotFound) || (err == nil && persona.Dismissed()):
		return &domain.ValidationError{Field: "owner", Reason: "is not a persona on the floor"}
	case err == nil && !slices.Contains(domain.KindCode.Roles(), persona.Role()):
		return &domain.ValidationError{Field: "owner", Reason: "must be a persona who can take a single task, which is " + domain.KindCode.RolesPhrase()}
	}
	return err
}

func (s *Service) EditTask(ctx context.Context, in EditTaskInput) (TaskView, error) {
	contract, err := domain.ParseContract(in.Contract)
	if err != nil {
		return TaskView{}, err
	}
	var role domain.Role
	if in.Role != "" {
		if role, err = domain.ParseRole(in.Role); err != nil {
			return TaskView{}, err
		}
	}
	return s.change(ctx, in.TaskID, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.Edit(contract, role, s.env.Now()) })
}

func (s *Service) SetReview(ctx context.Context, in SetReviewInput) (TaskView, error) {
	choice, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: in.Level, Reason: in.Reason}, domain.ChosenByOwner)
	if err != nil {
		return TaskView{}, err
	}
	taskID, err := domain.ParseTaskID(in.TaskID)
	if err != nil {
		return TaskView{}, err
	}
	set, err := s.repo.UpdateTask(ctx, taskID, func(t domain.Task) (domain.Task, []domain.Event, error) {
		consults := t.Review().Consults()
		if in.Consults != nil {
			var err error
			if consults, err = domain.ParseConsults(*in.Consults, t.Kind(), t.Role()); err != nil {
				return t, nil, err
			}
		}
		return t.SetReview(choice.WithConsults(consults), s.env.Now())
	})
	if err != nil {
		return TaskView{}, err
	}
	if s.afterReview != nil {
		s.afterReview(context.WithoutCancel(ctx), set)
	}
	s.changed()
	return ViewOfTask(set), nil
}

func (s *Service) MakeReady(ctx context.Context, id string) (TaskView, error) {
	return s.change(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.MakeReady(s.env.Now()) })
}

func (s *Service) Defer(ctx context.Context, id string) (TaskView, error) {
	return s.change(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.Defer(s.env.Now()) })
}

func (s *Service) Undefer(ctx context.Context, id string) (TaskView, error) {
	return s.change(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.Undefer(s.env.Now()) })
}

func (s *Service) Cancel(ctx context.Context, id string) (TaskView, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return TaskView{}, err
	}
	cancelled, err := s.repo.UpdateTask(ctx, taskID, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.Cancel(s.env.Now()) })
	if err != nil {
		return TaskView{}, err
	}
	if s.afterCancel != nil {
		s.afterCancel(context.WithoutCancel(ctx), cancelled)
	}
	s.changed()
	return ViewOfTask(cancelled), nil
}

func (s *Service) Unfreeze(ctx context.Context, id string) (TaskView, error) {
	return s.change(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.Unfreeze(s.env.Now()) })
}

func (s *Service) change(ctx context.Context, id string, change func(domain.Task) (domain.Task, []domain.Event, error)) (TaskView, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return TaskView{}, err
	}
	next, err := s.repo.UpdateTask(ctx, taskID, change)
	if err != nil {
		return TaskView{}, err
	}
	if s.afterMove != nil {
		s.afterMove(context.WithoutCancel(ctx), next)
	}
	s.changed()
	return ViewOfTask(next), nil
}

func (s *Service) Board(ctx context.Context) (BoardView, error) {
	view, _, err := s.read(ctx)
	return view, err
}

func (s *Service) BoardWithClaims(ctx context.Context) (BoardView, ClaimsView, error) {
	view, snap, err := s.read(ctx)
	if err != nil {
		return BoardView{}, ClaimsView{}, err
	}
	report := s.claims.reportFor(snap.AsOf, snap.Tasks, func() bool { return ctx.Err() != nil }, s.compare)
	if report.Stopped {
		return BoardView{}, ClaimsView{}, context.Cause(ctx)
	}
	return view, ViewOfClaims(report), nil
}

func (s *Service) read(ctx context.Context) (BoardView, Snapshot, error) {
	snap, err := s.repo.Board(ctx)
	if err != nil {
		return BoardView{}, Snapshot{}, err
	}
	view := BoardView{AsOf: snap.AsOf, Projects: []ProjectView{}, Tasks: []TaskView{}}
	for _, p := range snap.Projects {
		view.Projects = append(view.Projects, ViewOfProject(p, snap.Goals))
	}
	goals := make(map[domain.GoalID]domain.Goal, len(snap.Goals))
	for _, g := range snap.Goals {
		goals[g.ID()] = g
	}
	for _, t := range snap.Tasks {
		taskView := ViewOfTask(t)
		taskView.CommentsTo = s.commentsTo(t, goals[t.GoalID()])
		taskView.StateSince = snap.StateSince[t.ID()]
		view.Tasks = append(view.Tasks, taskView)
	}
	return view, snap, nil
}

func (s *Service) Get(ctx context.Context, id string) (TaskView, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return TaskView{}, err
	}
	t, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return TaskView{}, err
	}
	return s.viewWithSince(ctx, t)
}

func (s *Service) History(ctx context.Context, id string, after uint64, limit int) ([]feed.Entry, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetTask(ctx, taskID); err != nil {
		return nil, err
	}
	return s.repo.TaskHistory(ctx, taskID, after, limit)
}

func (s *Service) Receipts(ctx context.Context, id string) ([]ReceiptView, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return nil, err
	}
	t, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	return ViewsOfReceipts(ctx, s.repo, t)
}

const historyPage = 1000

func ViewsOfReceipts(ctx context.Context, repo Repository, t domain.Task) ([]ReceiptView, error) {
	receipts, err := repo.Receipts(ctx, t.ID())
	if err != nil {
		return nil, err
	}
	views := make([]ReceiptView, 0, len(receipts))
	for _, r := range receipts {
		views = append(views, ViewOfReceipt(r))
	}
	return views, nil
}

var ErrNothingSubmitted = errors.New("task: nothing has been submitted")

func (s *Service) WithPullStates(pulls PullStates) *Service {
	s.pulls = pulls
	return s
}

func (s *Service) Review(ctx context.Context, id string) (ReviewView, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return ReviewView{}, err
	}
	t, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return ReviewView{}, err
	}
	if t.Submitted() == (domain.Subject{}) {
		return ReviewView{}, fmt.Errorf("%w: %w", domain.ErrConflict, ErrNothingSubmitted)
	}
	project, err := s.repo.GetProject(ctx, t.ProjectID())
	if err != nil {
		return ReviewView{}, err
	}
	view := ReviewView{Commit: t.Submitted().Commit().String()}
	delivered := t.Delivery().Roots()
	for _, d := range delivered {
		root, ok := project.Root(d.Root)
		if !ok || !d.Changed() {
			continue
		}
		diff, err := s.diffOf(ctx, t, project, root, d)
		if err != nil {
			return ReviewView{}, err
		}
		shown := d.Root
		if len(delivered) == 1 {
			shown = ""
		}
		for _, f := range diff.Files {
			if shown != "" {
				f.Path = shown.String() + "/" + f.Path
			}
			view.Files = append(view.Files, f)
		}
		view.Text += DiffInRoot(diff.Text, shown)
		view.Truncated = view.Truncated || diff.Truncated
	}
	return view, nil
}

const maxImageBytes = 8 << 20

var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".bmp": "image/bmp", ".ico": "image/x-icon"}

var imageSignatures = []struct{ prefix, mediaType string }{
	{"\x89PNG\r\n\x1a\n", "image/png"},
	{"\xff\xd8\xff", "image/jpeg"},
	{"GIF87a", "image/gif"},
	{"GIF89a", "image/gif"},
	{"BM", "image/bmp"},
	{"\x00\x00\x01\x00", "image/x-icon"},
}

func imageTypeOf(body []byte) string {
	if len(body) >= 12 && string(body[:4]) == "RIFF" && string(body[8:12]) == "WEBP" {
		return "image/webp"
	}
	for _, signature := range imageSignatures {
		if strings.HasPrefix(string(body), signature.prefix) {
			return signature.mediaType
		}
	}
	return ""
}

func (s *Service) Image(ctx context.Context, id, path string) (ImageView, error) {
	want, ok := imageTypes[strings.ToLower(filepath.Ext(path))]
	if !ok || !filepath.IsLocal(path) || strings.ContainsAny(path, "\\\x00") {
		return ImageView{}, fmt.Errorf("%w: %s is not an image the app shows", domain.ErrInvalid, echoed(path))
	}
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return ImageView{}, err
	}
	t, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return ImageView{}, err
	}
	if t.Submitted() == (domain.Subject{}) {
		return ImageView{}, fmt.Errorf("%w: %w", domain.ErrConflict, ErrNothingSubmitted)
	}
	project, err := s.repo.GetProject(ctx, t.ProjectID())
	if err != nil {
		return ImageView{}, err
	}
	delivered := t.Delivery().Roots()
	for _, d := range delivered {
		root, ok := project.Root(d.Root)
		inside := path
		if len(delivered) > 1 {
			rest, prefixed := strings.CutPrefix(path, d.Root.String()+"/")
			inside = rest
			ok = ok && prefixed
		}
		if !ok || !d.Changed() || d.InFolder() {
			continue
		}
		body, truncated, err := s.git.Blob(ctx, root.Repository().String(), d.Subject.Commit(), inside, maxImageBytes)
		if err != nil {
			return ImageView{}, fmt.Errorf("%w: %s is not in the submitted work", domain.ErrNotFound, echoed(path))
		}
		if truncated || imageTypeOf(body) != want {
			return ImageView{}, fmt.Errorf("%w: %s is too large or is not the image its name says", domain.ErrInvalid, echoed(path))
		}
		return ImageView{Type: want, Bytes: body}, nil
	}
	return ImageView{}, fmt.Errorf("%w: %s is not in the submitted work", domain.ErrNotFound, echoed(path))
}

func (s *Service) diffOf(ctx context.Context, t domain.Task, project domain.Project, root domain.Root, d domain.RootSubject) (Diff, error) {
	if d.InFolder() {
		return s.git.FolderDiff(ctx, root.Repository().String(), project.Home().Repository().RootBackup(t.ID(), d.Root), d.Changes)
	}
	return s.git.Diff(ctx, root.Repository().String(), t.Pin().Base(d.Root), d.Subject)
}

func DiffInRoot(text string, root domain.RootID) string {
	if root == "" {
		return text
	}
	prefix := root.String() + "/"
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, `diff --git "a/`):
			line = strings.Replace(line, `"a/`, `"a/`+prefix, 1)
			lines[i] = strings.Replace(line, `" "b/`, `" "b/`+prefix, 1)
		case strings.HasPrefix(line, `--- "a/`):
			lines[i] = `--- "a/` + prefix + strings.TrimPrefix(line, `--- "a/`)
		case strings.HasPrefix(line, `+++ "b/`):
			lines[i] = `+++ "b/` + prefix + strings.TrimPrefix(line, `+++ "b/`)
		case strings.HasPrefix(line, "diff --git a/"):
			rest := strings.TrimPrefix(line, "diff --git a/")
			if at := strings.LastIndex(rest, " b/"); at >= 0 {
				lines[i] = "diff --git a/" + prefix + rest[:at] + " b/" + prefix + rest[at+len(" b/"):]
			}
		case strings.HasPrefix(line, "--- a/"):
			lines[i] = "--- a/" + prefix + strings.TrimPrefix(line, "--- a/")
		case strings.HasPrefix(line, "+++ b/"):
			lines[i] = "+++ b/" + prefix + strings.TrimPrefix(line, "+++ b/")
		}
	}
	return strings.Join(lines, "\n")
}
