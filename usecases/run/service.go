package run

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Service struct {
	repo        Repository
	runtime     Runtime
	workspaces  Workspaces
	taskRuns    TaskRuns
	skills      Skills
	colours     Colours
	checklists  Checklists
	knowledge   Knowledge
	team        Team
	observer    Observer
	diagnostics Diagnostics
	providers   map[domain.RuntimeKind]Provider
	env         Environment
	settings    Settings
	ctx         context.Context
	compacting  context.Context
	stopCompact context.CancelFunc
	wg          sync.WaitGroup
	mu          sync.Mutex
	runs        map[domain.RunID]*actor
	personas    map[domain.PersonaID]*actor
	kinds       map[domain.PersonaID]domain.RuntimeKind
	replacing   map[domain.RuntimeKind]bool
	approvals   map[domain.ApprovalID]*actor
	claimed     map[domain.RunID]struct{}
	lane        lane
	windows     map[string]WindowView
	laneStop    chan struct{}
	laneOnce    sync.Once
	limits      int
	draining    bool
	nextStart   time.Time
	inbox       inboxProjection
}

func New(repo Repository, runtime Runtime, workspaces Workspaces, env Environment) *Service {
	compacting, stopCompact := context.WithCancel(context.Background())
	return &Service{
		compacting: compacting, stopCompact: stopCompact,
		repo: repo, runtime: runtime, workspaces: workspaces, env: env, settings: Settings{}.normalized(), ctx: context.Background(),
		runs: map[domain.RunID]*actor{}, personas: map[domain.PersonaID]*actor{}, kinds: map[domain.PersonaID]domain.RuntimeKind{}, replacing: map[domain.RuntimeKind]bool{}, approvals: map[domain.ApprovalID]*actor{}, claimed: map[domain.RunID]struct{}{}, windows: map[string]WindowView{}, laneStop: make(chan struct{}),
	}
}

func (s *Service) WithSettings(settings Settings) *Service {
	s.settings = settings.normalized()
	return s
}

func (s *Service) WithTaskRuns(taskRuns TaskRuns) *Service {
	s.taskRuns = taskRuns
	return s
}

func (s *Service) WithSkills(skills Skills) *Service {
	s.skills = skills
	return s
}

func (s *Service) WithColours(colours Colours) *Service {
	s.colours = colours
	return s
}

func (s *Service) WithDiagnostics(diagnostics Diagnostics) *Service {
	s.diagnostics = diagnostics
	return s
}

func (s *Service) WithObserver(observer Observer) *Service {
	s.observer = observer
	return s
}

func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) StartIn(ctx context.Context, in StartInRequest) (RunView, error) {
	id, err := domain.ParseRunID(in.RunID)
	if err != nil {
		return RunView{}, err
	}
	persona, err := domain.ParsePersonaID(in.PersonaID)
	if err != nil {
		return RunView{}, err
	}
	prompt, err := domain.ParsePrompt(in.Prompt)
	if err != nil {
		return RunView{}, err
	}
	workspace, err := domain.ParseWorkspace(in.Workspace)
	if err != nil {
		return RunView{}, err
	}
	if _, err := s.repo.Get(ctx, persona); err != nil {
		return RunView{}, err
	}
	startAt, err := s.slot(persona)
	if err != nil {
		return RunView{}, err
	}
	a, view, err := s.begin(ctx, persona, startAt, startPlan{id: id, workspace: workspace, task: in.Task, owner: in.Owner, detached: in.Detached, expect: in.Expect})
	if err != nil {
		s.unreserve(persona)
		return RunView{}, err
	}
	if err := s.firstPrompt(ctx, a, prompt); err != nil {
		return RunView{}, err
	}
	return view, nil
}

type startPlan struct {
	id        domain.RunID
	workspace domain.Workspace
	task      TaskRun
	owner     bool
	detached  bool
	expect    *Basis
}

func (s *Service) begin(ctx context.Context, persona domain.PersonaID, startAt time.Time, plan startPlan) (*actor, RunView, error) {
	defer s.wg.Done()
	if err := s.waitUntil(ctx, startAt); err != nil {
		return nil, RunView{}, err
	}
	runID := plan.id
	if !s.claim(runID) {
		return nil, RunView{}, conflictOf(ErrRunBusy, "run %s is already live or starting", runID)
	}
	defer s.unclaim(runID)
	chosen, err := s.onTheFloor(ctx, persona)
	if err != nil {
		return nil, RunView{}, err
	}
	if plan.expect != nil && !plan.expect.holds(chosen) {
		return nil, RunView{}, conflictOf(ErrPersonaChanged, "%s changed while the run was starting", persona)
	}
	regular := plan.task.Regular
	if err := s.startsOn(chosen, regular); err != nil {
		return nil, RunView{}, err
	}
	model, err := domain.ParseModel(cmp.Or(domain.ChooseRunModel(chosen.ModelName(), chosen.ModelTier(), plan.task.Model, plan.task.ModelPinned, s.settings.Live().Models), s.settings.Model))
	if err != nil {
		return nil, RunView{}, err
	}
	model = s.pickModel(ctx, chosen, model)
	conversation, resumes, err := s.conversationOf(chosen, plan)
	if err != nil {
		return nil, RunView{}, err
	}
	offer := s.offerSkills(ctx, chosen, runID, plan)
	r, events := startedRun(plan.detached, runID, persona, plan.workspace, model, plan.task.Autocompact, !regular, conversation, resumes, s.env.Now())
	if err := s.repo.SaveRun(ctx, r, domain.WithOfferedSkills(events, offer.Refs)...); err != nil {
		if len(offer.Refs) > 0 {
			s.discardSkills(ctx, s.skillsDir(runID))
		}
		return nil, RunView{}, err
	}
	a := newActor(s, r)
	a.owner = plan.owner
	a.skillSection, a.hiddenSkills, a.opening = offer.Section, offer.Hidden, plan.task.Opening
	if len(offer.Refs) > 0 {
		a.skillsDir = s.skillsDir(runID)
	}
	s.offerKnowledge(ctx, a, regular, true)
	spec := s.specFor(ctx, a, r, resumes, plan.task, chosen)
	if a.forTask {
		a.checklist = s.checklistOf(ctx, a)
	}
	session, err := s.runtime.Start(ctx, spec)
	if err != nil {
		s.lookAgainAtRuntime(err)
		if len(offer.Refs) > 0 {
			s.discardSkills(ctx, s.skillsDir(runID))
		}
		s.releaseKnowledge(ctx, a)
		return nil, RunView{}, s.startFailed(a, err)
	}
	draining := s.register(a)
	view := viewOf(r)
	a.attach(session)
	if draining {
		a.requestDrain()
	}
	return a, view, nil
}

func (s *Service) skillsDir(run domain.RunID) string {
	return filepath.Join(s.settings.SkillsRoot, run.String())
}

func (s *Service) offerSkills(ctx context.Context, p domain.Persona, run domain.RunID, plan startPlan) domain.SkillOffer {
	if s.skills == nil || s.settings.SkillsRoot == "" || !plan.task.Regular {
		return domain.SkillOffer{}
	}
	var modes []domain.SkillOfferMode
	if s.capabilitiesFor(p).SkillsByPath {
		modes = append(modes, domain.SkillsByPath)
	}
	offer, err := s.skills.OfferSkills(ctx, p.ID(), p.Role(), run, s.skillsDir(run), modes...)
	if err != nil {
		s.settings.Logger.Warn("run: the skills could not be prepared, the run starts without them", "run", run.String(), "error", err)
		return domain.SkillOffer{}
	}
	return offer
}

func (s *Service) restoreSkills(ctx context.Context, a *actor, r domain.Run, p domain.Persona) {
	if s.skills == nil || s.settings.SkillsRoot == "" || r.Confined() {
		return
	}
	hidden, err := s.skills.HiddenSkills(ctx, p.ID(), p.Role())
	if err != nil {
		s.settings.Logger.Warn("run: the owner's skills could not be sorted, none is hidden", "run", r.ID().String(), "error", err)
	}
	a.hiddenSkills = hidden
	first, err := s.repo.RunHistory(ctx, r.ID(), 0, 1)
	if err != nil || len(first) == 0 {
		return
	}
	started, ok := first[0].Event.(domain.RunStarted)
	if !ok || len(started.Skills) == 0 {
		return
	}
	if err := s.skills.RestoreSkills(ctx, started.Skills, s.skillsDir(r.ID())); err != nil {
		s.settings.Logger.Warn("run: the skills this run was offered could not be put back, the run goes on without them", "run", r.ID().String(), "error", err)
		return
	}
	a.skillsDir = s.skillsDir(r.ID())
}

func (s *Service) discardSkills(ctx context.Context, dir string) {
	if err := s.skills.DiscardSkills(context.WithoutCancel(ctx), dir); err != nil {
		s.settings.Logger.Warn("run: the skill copies of a run could not be removed", "dir", dir, "error", err)
	}
}

func startedRun(detached bool, id domain.RunID, persona domain.PersonaID, workspace domain.Workspace, model domain.Model, window int, confined bool, session domain.SessionID, resumes bool, at time.Time) (domain.Run, []domain.Event) {
	if detached {
		return domain.StartDetachedRunInSession(id, persona, workspace, model, window, confined, session, at)
	}
	return domain.StartRunInSession(id, persona, workspace, model, window, confined, session, resumes, at)
}

func (s *Service) specFor(ctx context.Context, a *actor, r domain.Run, resume bool, task TaskRun, p domain.Persona) SessionSpec {
	spec := SessionSpec{
		ID: r.ID().String(), Session: r.Session().String(), Resume: resume, Dir: r.Workspace().String(), Model: r.Model().String(),
		Controller: &controller{actor: a}, Env: task.Env, MCPConfig: task.MCPConfig, Autocompact: r.Window(), Agents: task.Agents,
	}
	if task.Regular {
		a.regular = true
		a.gateway = task.Gateway
		a.inPlace = task.InPlace
		spec.Regular, spec.InPlace = true, task.InPlace
		spec.YieldsToMessages = a.owner || task.ForTask
		spec.OwnSetup = p.OwnSetup()
		spec.Kind, spec.Model = p.Runtime(), s.sessionModel(ctx, p, r.Model())
		spec.Chrome = p.Runtime() == domain.RuntimeClaude && p.Chrome().Allowed(s.settings.Live().Chrome)
		spec.Env = slices.Concat(task.Env, s.colourEnv(ctx))
		var committed []domain.RootPlace
		if task.ForTask {
			committed = task.Roots
		}
		spec.Prompt = domain.SessionPrompt(p, r.ID(), s.guidanceOf(ctx, r, p, task.Roots), committed) + "\n\n" + domain.SessionToolsGuidance(task.Gateway) + s.teamGuidance(ctx, task.Gateway, p.Role())
		if spec.YieldsToMessages && spec.Kind == domain.RuntimeClaude {
			spec.Prompt += "\n\n" + domain.BackgroundGuidance
		}
		if a.owner {
			spec.Prompt += "\n\n" + domain.ConversationGuidance
		}
		if spec.Chrome {
			spec.Prompt += "\n\n" + domain.ChromeGuidance(task.Gateway)
		}
		spec.AddDirs = slices.Compact(slices.DeleteFunc(append(slices.Clone(task.AddDirs), a.skillsDir, a.knowledgeDir), func(dir string) bool { return dir == "" }))
		spec.Excludes = task.Excludes
		spec.HiddenSkills = a.hiddenSkills
		if task.ForTask {
			a.forTask = true
			spec.Allowed = s.keptForTask(ctx, r.Workspace(), task.TaskRuns)
		}
		return spec
	}
	spec.Tools = task.Tools
	return spec
}

func (s *Service) colourEnv(ctx context.Context) []string {
	if s.colours == nil {
		return nil
	}
	colours, found, err := s.colours.Colours(ctx)
	if err != nil {
		s.settings.Logger.Warn("run: the owner's colours could not be read, the run starts without them", "error", err)
		return nil
	}
	if !found {
		return nil
	}
	return []string{"SCV_OWNER_PRIMARY=" + colours.Primary(), "SCV_OWNER_ACCENT=" + colours.Accent()}
}

func (s *Service) keptForTask(ctx context.Context, workspace domain.Workspace, taskRuns []domain.RunID) []string {
	runs, err := s.repo.RunsIn(ctx, workspace)
	if err != nil {
		s.settings.Logger.Warn("run: the allows kept for this task could not be read, the run starts without them", "workspace", workspace.String(), "error", err)
		return nil
	}
	var approvals []domain.Approval
	for _, r := range runs {
		if slices.Contains(taskRuns, r.ID()) {
			approvals = append(approvals, r.Approvals()...)
		}
	}
	return domain.KeptRules(approvals, domain.KeepTask)
}

func (s *Service) guidanceOf(ctx context.Context, r domain.Run, p domain.Persona, roots []domain.RootPlace) []domain.GuidanceFile {
	if p.OwnSetup() {
		return nil
	}
	guidance, err := s.workspaces.Guidance(ctx, r.Workspace().String())
	if err != nil {
		s.settings.Logger.Warn("run: the project's CLAUDE.md could not be read, the run starts without it", "run", r.ID().String(), "error", err)
	}
	for _, root := range roots[min(1, len(roots)):] {
		files, err := s.workspaces.Guidance(ctx, root.Folder)
		if err != nil {
			s.settings.Logger.Warn("run: a root's CLAUDE.md could not be read, the run starts without it", "run", r.ID().String(), "root", root.Root.String(), "error", err)
		}
		for _, f := range files {
			f.Root = root.Root
			guidance = append(guidance, f)
		}
	}
	return guidance
}

func (s *Service) freshTasks(role domain.Role) bool {
	return s.settings.FreshTasks != nil && s.settings.FreshTasks(role)
}

func (s *Service) conversationOf(p domain.Persona, plan startPlan) (domain.SessionID, bool, error) {
	if !plan.detached && p.Conversation() != "" && (plan.owner || !s.freshTasks(p.Role())) {
		return p.Conversation(), true, nil
	}
	fresh, err := domain.ParseSessionID(s.env.NewID())
	return fresh, false, err
}

func (s *Service) LiveOf(ctx context.Context, persona domain.PersonaID) (LiveRun, bool, error) {
	s.mu.Lock()
	a, held := s.personas[persona]
	s.mu.Unlock()
	if !held {
		return LiveRun{}, false, nil
	}
	if a == nil {
		return LiveRun{RunView: RunView{PersonaID: persona.String(), State: string(domain.RunStateStarting)}}, true, nil
	}
	r, err := s.getRun(ctx, a.runID)
	if err != nil {
		return LiveRun{}, false, err
	}
	return LiveRun{RunView: viewOf(r), Chat: a.owner, TakesMessages: (a.owner || a.forTask) && r.State() == domain.RunStateLive, Background: a.backgroundWork()}, true, nil
}

func (s *Service) WhileIdle(persona domain.PersonaID, do func() error) (bool, error) {
	s.mu.Lock()
	if _, busy := s.personas[persona]; busy {
		s.mu.Unlock()
		return false, nil
	}
	s.personas[persona] = nil
	s.mu.Unlock()
	defer s.unreserve(persona)
	return true, do()
}

func (s *Service) NewConversation(ctx context.Context, personaID string) error {
	persona, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return err
	}
	idle, err := s.WhileIdle(persona, func() error {
		_, err := s.repo.UpdatePersona(ctx, persona, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			ended, events := p.EndConversation(s.env.Now())
			return ended, events, nil
		})
		return err
	})
	if !idle {
		return classedError{message: fmt.Sprintf("conflict: %s has a live run, stop it before starting a new conversation", persona), kinds: []error{ErrPersonaBusy, ErrRunBusy, domain.ErrConflict}}
	}
	return err
}

func (s *Service) conversationHeld(ctx context.Context, persona domain.PersonaID, session domain.SessionID) error {
	_, err := s.repo.UpdatePersona(ctx, persona, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		if p.Conversation() == session {
			return p, nil, nil
		}
		var events []domain.Event
		if s.freshTasks(p.Role()) {
			p, events = p.EndConversation(s.env.Now())
		}
		held, started, err := p.StartConversation(session, s.env.Now())
		if err != nil {
			return p, nil, nil
		}
		return held, append(events, started...), nil
	})
	return err
}

func (s *Service) startFailed(a *actor, cause error) error {
	next, events, err := a.run.StartFailed(domain.ProcessExit{Code: -1}, s.env.Now())
	if err == nil {
		err = s.repo.SaveRun(context.WithoutCancel(s.ctx), next, events...)
	}
	return errors.Join(cause, err)
}

func (s *Service) firstPrompt(ctx context.Context, a *actor, prompt domain.Prompt) error {
	kept := context.WithoutCancel(ctx)
	return s.openingTurn(kept, a, endingByOwner, func(a *actor, reply chan<- error) bool {
		return a.sendWith(kept, prompt, a.openingSections(), reply)
	})
}

func (s *Service) openingTurn(ctx context.Context, a *actor, onFailure endMode, speak func(*actor, chan<- error) bool) error {
	err := s.deliver(ctx, a, speak)
	if err != nil {
		a.mail.post(func(a *actor) bool { a.beginEnd(onFailure); return false })
	}
	return err
}

func (s *Service) Send(ctx context.Context, runID string, text string) error {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return err
	}
	prompt, err := domain.ParsePrompt(text)
	if err != nil {
		return err
	}
	a, err := s.actorOf(ctx, id)
	if err != nil {
		return err
	}
	return s.send(ctx, a, prompt)
}

func (s *Service) send(ctx context.Context, a *actor, prompt domain.Prompt) error {
	return s.deliver(ctx, a, func(a *actor, reply chan<- error) bool { return a.send(ctx, prompt, reply) })
}

func (s *Service) deliver(ctx context.Context, a *actor, speak func(*actor, chan<- error) bool) error {
	reply := make(chan error, 1)
	a.mail.post(func(a *actor) bool { return speak(a, reply) })
	select {
	case err := <-reply:
		return err
	case <-a.stopped:
		select {
		case err := <-reply:
			return err
		default:
			return ErrSessionClosed
		}
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (s *Service) Stop(ctx context.Context, runID string) error {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return err
	}
	a, err := s.actorOf(ctx, id)
	if err != nil {
		return s.stopStored(ctx, id, err)
	}
	a.mail.post(func(a *actor) bool { a.beginEnd(endingByOwner); return false })
	select {
	case <-a.done:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (s *Service) stopStored(ctx context.Context, id domain.RunID, notLive error) error {
	if !s.claim(id) {
		return conflictOf(ErrRunBusy, "run %s is still starting, try again in a moment", id)
	}
	defer s.unclaim(id)
	r, err := s.getRun(ctx, id)
	if err != nil {
		return err
	}
	next, events, err := r.Stop(domain.ProcessExit{Code: -1}, s.env.Now())
	if err != nil {
		return errors.Join(notLive, err)
	}
	return s.repo.SaveRun(ctx, next, events...)
}

func (s *Service) ReplaceParked(ctx context.Context, persona domain.PersonaID, keep domain.RunID, replaceable func(RunView) bool) ([]domain.RunID, error) {
	snap, err := s.repo.LiveRuns(ctx)
	if err != nil {
		return nil, err
	}
	var replaced []domain.RunID
	var errs []error
	for _, r := range snap.Runs {
		parked := r.State() == domain.RunStateHibernated || r.State() == domain.RunStateInterrupted
		if r.PersonaID() != persona || r.ID() == keep || !parked || !replaceable(viewOf(r)) {
			continue
		}
		done, err := s.replaceStored(ctx, r.ID())
		errs = append(errs, err)
		if done {
			replaced = append(replaced, r.ID())
		}
	}
	return replaced, errors.Join(errs...)
}

func (s *Service) replaceStored(ctx context.Context, id domain.RunID) (bool, error) {
	if !s.claim(id) {
		return false, nil
	}
	defer s.unclaim(id)
	r, err := s.getRun(ctx, id)
	if err != nil {
		return false, err
	}
	next, events, err := r.Replace(s.env.Now())
	if err != nil {
		return false, nil
	}
	return true, s.repo.SaveRun(ctx, next, events...)
}

func (s *Service) SubscribeLive(ctx context.Context, runID string) (<-chan Delta, error) {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return nil, err
	}
	a, err := s.actorOf(ctx, id)
	if err != nil {
		return nil, err
	}
	return a.hub.subscribe(ctx), nil
}

func (s *Service) Snapshot(ctx context.Context) (DeskView, error) {
	snap, err := s.repo.LiveRuns(ctx)
	if err != nil {
		return DeskView{}, err
	}
	laneNow := s.Lane()
	desk := DeskView{AsOf: snap.AsOf, LanePaused: laneNow.Paused, Lane: laneNow, Chip: s.Chip(), MaxLive: s.settings.Live().MaxLive}
	for _, r := range snap.Runs {
		desk.Runs = append(desk.Runs, viewOf(r))
	}
	return desk, nil
}

func (s *Service) PersonaOf(ctx context.Context, id domain.RunID) (domain.PersonaID, error) {
	a, err := s.actorOf(ctx, id)
	if err != nil {
		return "", err
	}
	return a.persona, nil
}

func (s *Service) actorOf(ctx context.Context, id domain.RunID) (*actor, error) {
	s.mu.Lock()
	a, live := s.runs[id]
	s.mu.Unlock()
	if live {
		return a, nil
	}
	if _, err := s.getRun(ctx, id); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%w: run %s has no live session", domain.ErrConflict, id)
}

func (s *Service) claim(id domain.RunID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, live := s.runs[id]; live {
		return false
	}
	if _, taken := s.claimed[id]; taken {
		return false
	}
	s.claimed[id] = struct{}{}
	return true
}

func (s *Service) unclaim(id domain.RunID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.claimed, id)
}

func (s *Service) unreserve(persona domain.PersonaID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.personas, persona)
	delete(s.kinds, persona)
}

func (s *Service) register(a *actor) (draining bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[a.run.ID()] = a
	s.personas[a.run.PersonaID()] = a
	return s.draining
}

func (s *Service) release(a *actor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runs, a.run.ID())
	delete(s.personas, a.run.PersonaID())
	delete(s.kinds, a.run.PersonaID())
	for id, owner := range s.approvals {
		if owner == a {
			delete(s.approvals, id)
		}
	}
}
