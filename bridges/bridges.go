package bridges

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/diaglog"
	"github.com/bionis-labs/silly-cone-valley/drivers/diskstat"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderfs"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderlist"
	"github.com/bionis-labs/silly-cone-valley/drivers/githost"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/drivers/offerfs"
	"github.com/bionis-labs/silly-cone-valley/drivers/opener"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
	"github.com/bionis-labs/silly-cone-valley/drivers/sharefs"
	"github.com/bionis-labs/silly-cone-valley/drivers/signalfile"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/drivers/system"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/drivers/webfetch"
	"github.com/bionis-labs/silly-cone-valley/drivers/workspacefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
	"github.com/bionis-labs/silly-cone-valley/usecases/appearance"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
	"github.com/bionis-labs/silly-cone-valley/usecases/cliupdate"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/finished"
	"github.com/bionis-labs/silly-cone-valley/usecases/firstrun"
	folderlisting "github.com/bionis-labs/silly-cone-valley/usecases/folders"
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
	"github.com/bionis-labs/silly-cone-valley/usecases/linecomments"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/notifyprefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/owner"
	"github.com/bionis-labs/silly-cone-valley/usecases/pairing"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
	"github.com/bionis-labs/silly-cone-valley/usecases/progress"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
	"github.com/bionis-labs/silly-cone-valley/usecases/push"
	"github.com/bionis-labs/silly-cone-valley/usecases/recheck"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/runtimecheck"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
	"github.com/bionis-labs/silly-cone-valley/usecases/snooze"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/suggestion"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
	"github.com/bionis-labs/silly-cone-valley/usecases/update"
	"github.com/bionis-labs/silly-cone-valley/usecases/verify"
	"github.com/bionis-labs/silly-cone-valley/usecases/weather"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
	"github.com/bionis-labs/silly-cone-valley/usecases/wrap"
)

type Store interface {
	roster.Repository
	feed.Log
	audit.Chain
	idempotency.Ledger
	run.Repository
	work.Store
	firstrun.Store
	owner.Store
	room.Repository
	schedules.Repository
	thread.ScheduleNotes
	proposals.Repository
	asks.Repository
	shares.Repository
	progress.Repository
	confirmations.Repository
	snooze.Store
	chatsearch.Store
	settings.Log
}

type gatewayToolbox interface {
	WithSchedules(desk mcpgateway.ScheduleDesk) *mcpgateway.Toolbox
	WithHistory(desk mcpgateway.HistoryDesk) *mcpgateway.Toolbox
	work.Toolbox
	review.Toolbox
	goal.Toolbox
	thread.Toolbox
	room.Toolbox
}

func buildsTasks(role domain.Role) bool {
	return slices.ContainsFunc(domain.TaskKinds(), func(kind domain.TaskKind) bool {
		return kind.InRepository() && slices.Contains(kind.Roles(), role)
	})
}

func freshTasks(cfg config.Config) func(domain.Role) bool {
	return func(role domain.Role) bool {
		return buildsTasks(role) && !cfg.BuilderMemory || role == domain.RoleReviewer && !cfg.ReviewerMemory
	}
}

func compactTasks(cfg config.Config) func(domain.Role) bool {
	return func(role domain.Role) bool {
		return buildsTasks(role) && cfg.BuilderMemory && cfg.BuilderCompact
	}
}

type Bridges struct {
	Uploads       sharefs.Uploads
	Signals       *signalfile.Reader
	Roster        *roster.Service
	Run           *run.Service
	Footprint     *footprint.Service
	Folders       *folderlisting.Service
	Wrap          *wrap.Service
	City          *city.Service
	Audit         *audit.Service
	Settings      *settings.Service
	Feed          *feed.Service
	Guard         *idempotency.Guard
	Runtime       run.Runtime
	Claude        *runtimecheck.Service
	runtimes      []runtimeEntry
	FirstRun      *firstrun.Service
	Owner         *owner.Service
	Toolbox       gatewayToolbox
	Git           *gitrepo.Git
	Task          *task.Service
	Work          *work.Service
	Verify        *verify.Service
	Integrate     *integrate.Service
	Review        *review.Service
	Goal          *goal.Service
	Schedule      *schedule.Service
	Schedules     *schedules.Service
	Thread        *thread.Service
	Handoff       *handoff.Service
	Suggestion    *suggestion.Service
	requests      *workRequests
	Memory        *memory.Service
	Proposals     *proposals.Service
	Asks          *asks.Service
	Progress      *progress.Service
	Shares        *shares.Service
	Records       *records.Service
	Knowledge     *knowledge.Service
	Standup       *standup.Service
	Daily         *standup.Daily
	Land          *land.Service
	Room          *room.Service
	AlwaysBlue    *alwaysblue.Service
	NotifyPrefs   *notifyprefs.Service
	Appearance    *appearance.Service
	Phones        *phones.Service
	Pairing       *pairing.Service
	Weather       *weather.Service
	Update        *update.Service
	CLIUpdates    *cliupdate.Service
	PullWatch     *pullwatch.Service
	Finished      *finished.Tracker
	Push          *push.Service
	Snoozes       *snooze.Service
	Search        *chatsearch.Service
	Comments      *linecomments.Service
	Skills        *skills.Service
	Confirmations *confirmations.Service
	Recheck       *recheck.Service

	Workspaces  run.Workspaces
	Environment run.Environment
	closers     []func() error
	phoneHost   *phoneHost
	pairWire    *pairListener
	decisions   goalDecisions
	roomRecords *roomRecords
	lede        *hostLede
	pullHost    *githost.Host
	allNeeds    func(context.Context) ([]domain.Need, error)
}

type options struct {
	store  Store
	jitter func() time.Duration
	tick   time.Duration
	gap    time.Duration
	clock  standup.Clock
	timers standup.Clock
	holds  goal.Clock
	web    webfetch.Network
	pair   pairWiring
	push   pushWiring
}

type Option func(*options)

func WithResumeJitter(jitter func() time.Duration) Option {
	return func(o *options) { o.jitter = jitter }
}

func WithScheduleTick(every time.Duration) Option {
	return func(o *options) { o.tick = every }
}

func WithStartGap(gap time.Duration) Option {
	return func(o *options) { o.gap = gap }
}

func WithStandupClock(clock standup.Clock) Option {
	return func(o *options) { o.clock = clock }
}

func WithHoldClock(clock goal.Clock) Option {
	return func(o *options) { o.holds = clock }
}

func WithStore(store Store) Option {
	return func(o *options) { o.store = store }
}

func WithPairingListenAddress(addr string) Option {
	return func(o *options) { o.pair.addr = addr }
}

func WithPairingProbe(probe pairing.Probe) Option {
	return func(o *options) { o.pair.probe = probe }
}

func WithWebNetwork(network webfetch.Network) Option {
	return func(o *options) { o.web = network }
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger, opts ...Option) (*Bridges, error) {
	o := options{jitter: randomJitter}
	for _, apply := range opts {
		apply(&o)
	}

	b := &Bridges{Uploads: sharefs.Uploads{Dir: cfg.UploadsDir()}}
	store := o.store
	if store == nil {
		opened, err := openDatabase(ctx, cfg)
		if err != nil {
			return nil, err
		}
		b.closers = append(b.closers, opened.Close)
		store = opened
	}

	b.Environment = system.New()
	b.Roster = roster.New(store, b.Environment.Now).WithLogger(logger)
	b.FirstRun = firstrun.New(store, b.Environment.Now)
	b.Owner, b.Search = owner.New(store, b.Environment.Now), chatsearch.New(store)
	b.Feed = feed.New(store)
	b.Guard = idempotency.New(store)
	b.installRuntimes(openRuntimes(ctx, cfg, b.Environment, logger))
	b.Workspaces, b.Signals = workspacefs.New(cfg.WorkspacesDir()), newSignals(ctx, cfg, logger)
	b.Settings = settings.New(settingsFacts(cfg), prefsfile.NewSettings(cfg.SettingsPath(), b.Environment.Now, logger)).WithLog(store, b.Environment.Now).WithLogger(logger)
	if err := b.Settings.Load(ctx); err != nil {
		logger.WarnContext(ctx, "bridges: the engine settings file could not be read, the environment and the defaults apply", "error", err)
	}
	b.Roster.WithDefaultRuntime(func() domain.RuntimeKind { return b.Settings.Live().DefaultRuntime })
	b.Run = b.withProviders(run.New(store, b.Runtime, b.Workspaces, b.Environment).WithSettings(run.Settings{
		EngineRoot: resolved(cfg.Root), Home: resolved(cfg.Home), SkillsRoot: cfg.SkillRunsDir(), Live: b.Settings.Live, Logger: logger, ResumeJitter: o.jitter, StartGap: o.gap,
		FreshTasks:   freshTasks(cfg),
		CompactTasks: compactTasks(cfg),
	}))
	b.Skills = newSkills(cfg, b.Roster, b.Environment.Now, logger, webfetch.New(o.web))
	if err := b.Skills.Start(ctx); err != nil {
		logger.WarnContext(ctx, "bridges: the shipped skills could not be written, runs start with the skills that are there", "error", err)
	}
	b.NotifyPrefs, b.Appearance = newNotifyPrefs(cfg, b.Environment.Now, logger), newAppearance(cfg, b.Environment.Now, logger)
	b.Phones, b.phoneHost, b.Pairing, b.pairWire = newPhoneSide(cfg, o.pair)
	b.Weather, b.Update = newWeather(cfg, b.Environment.Now, logger, webfetch.New(o.web)), newUpdate(b.Environment.Now, webfetch.New(o.web))
	b.Run.WithSkills(b.Skills).WithColours(b.Appearance)
	toolbox, stopGateway, err := mcpgateway.Launch(logger)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("bridges: start the tool gateway: %w", err), b.Close())
	}
	b.closers = append(b.closers, stopGateway)
	b.Toolbox = toolbox
	if err := b.wireTasks(cfg, store, logger, o); err != nil {
		return nil, errors.Join(err, b.Close())
	}
	toolbox.WithAsks(b.Asks)
	toolbox.WithProgress(b.Progress)
	toolbox.WithShares(b.Shares)
	keeper := knowledgeKeeper{origins: askPlaces{store: store, reviews: b.Review, rooms: b.Room, goals: b.Goal}, store: store, places: knowledgePlaces{tasks: store, roster: b.Roster}, knowledge: b.Knowledge}
	toolbox.WithKnowledge(keeper)
	if err := b.Knowledge.Start(ctx); err != nil {
		logger.WarnContext(ctx, "bridges: the knowledge copies a stopped engine left could not be removed", "error", err)
	}
	b.Run.WithKnowledge(keeper)
	b.wireTeam(toolbox, store)
	b.Settings.OnChange(b.Run.SettingsChanged)
	b.Audit = audit.New(store, b.Environment)
	b.AlwaysBlue = newAlwaysBlue(cfg, b.Roster, b.Environment.Now, logger)
	b.Footprint = footprint.New(store, diskstat.New(), footprint.Settings{Home: resolved(cfg.Home), AppRoot: resolved(cfg.Root), OS: runtime.GOOS, PhoneKeys: phoneKeysPath(resolved(cfg.Home))})
	b.Folders = folderlisting.New(folderfs.New(), b.Git, cfg.Home)
	toolbox.WithProjects(projectDesk{Service: b.Task, hostDesk: b.hostDesk(store), folders: b.Folders}).WithApp(appDesk{hostDesk: b.hostDesk(store), bridges: b, logger: logger})
	b.City = city.New(store, b.Git, folderfs.New(), b.Environment.Now).WithWork(store, workSource{git: b.Git, lists: folderlist.New(cfg.FolderListsDir())}).WithLogger(logger)
	b.Wrap = wrap.New(wrap.Sources{Events: store, Goals: b.Goal, Receipts: b.Task, Records: b.Records, Board: b.AlwaysBlue}, b.Environment.Now)
	if err := b.bootstrapRoster(ctx, cfg.Team); err != nil {
		return nil, errors.Join(err, b.Close())
	}
	b.startWatches(cfg, store, toolbox, o.push, logger)
	logger.InfoContext(ctx, "bridges ready")
	return b, nil
}

func (b *Bridges) bootstrapRoster(ctx context.Context, seeded config.Team) error {
	team := roster.TeamHost
	if seeded == config.TeamFull {
		team = roster.TeamFull
	}
	if err := b.Roster.Bootstrap(ctx, team); err != nil {
		return fmt.Errorf("bridges: bootstrap the roster: %w", err)
	}
	return nil
}

const (
	closeGrace      = 20 * time.Second
	maxResumeJitter = 30 * time.Second
	maxLimitRecords = 200
)

func randomJitter() time.Duration { return rand.N(maxResumeJitter) }

func resolved(path string) string {
	if path == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

func openDatabase(ctx context.Context, cfg config.Config) (*sqlite.Store, error) {
	path := cfg.DatabasePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("bridges: create the engine folder: %w", err)
	}
	store, err := sqlite.Open(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("bridges: open the database: %w", err)
	}
	return store, nil
}

type wiring struct {
	b      *Bridges
	cfg    config.Config
	store  Store
	logger *slog.Logger
	o      options
	host   *githost.Host
	gates  *gate.Service
}

func (b *Bridges) wireTasks(cfg config.Config, store Store, logger *slog.Logger, o options) error {
	w := &wiring{b: b, cfg: cfg, store: store, logger: logger, o: o}
	for _, step := range []func() error{w.checks, w.builders, w.reviewAndGoal, w.rooms, w.thread, w.asks, w.schedules, w.history} {
		if err := step(); err != nil {
			return err
		}
	}
	b.closers = append(b.closers, func() error {
		b.Work.Drain()
		b.Verify.Drain()
		b.Integrate.Drain()
		return nil
	}, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), closeGrace)
		defer cancel()
		return b.Drain(ctx)
	})
	return nil
}

func (w *wiring) checks() error {
	b, cfg := w.b, w.cfg
	git, err := gitrepo.New(cfg.GitScratchDir(), cfg.Claude.Env)
	if err != nil {
		return fmt.Errorf("bridges: set up git: %w", err)
	}
	b.Git = git
	if w.host, err = githost.New(cfg.GitScratchDir(), cfg.Claude.Env); err != nil {
		return fmt.Errorf("bridges: set up the git host: %w", err)
	}
	b.pullHost = w.host
	b.Task = task.New(w.store, b.Git, b.Environment).WithPersonas(w.store).WithOpener(opener.New()).WithLogger(w.logger).WithIdentity(b.Git).WithEngineRoot(resolved(cfg.Root))
	b.Land = land.New(w.store, w.host, b.Environment).WithPersonas(w.store).WithPullRequests(w.host)
	w.gates = gate.New(b.Git, b.Environment)
	b.Verify = verify.New(w.store, verify.NewChecker(w.gates), b.Environment).WithBreakers(func() bool { return !b.Settings.Live().NoBreakers }).WithLogger(w.logger)
	b.Integrate = integrate.New(w.store, b.Git, b.Environment).WithPersonas(w.store).WithLander(w.host).WithPullRequests(w.host).WithLogger(w.logger)
	return nil
}

func (w *wiring) builders() error {
	b, cfg := w.b, w.cfg
	lists := folderlist.New(cfg.FolderListsDir())
	source := workSource{git: b.Git, lists: lists}
	builderRuns := workRuns{runs: b.Run, Toolbox: b.Toolbox, model: cfg.Models.Builder, window: cfg.Windows.Builder, researchMemory: cfg.ResearchMemory}
	b.Work = work.New(w.store, source, builderRuns, b.Environment).WithSettings(work.Settings{Logger: w.logger}).AfterSubmit(b.Verify.Queue).WithWeb(webfetch.New(w.o.web)).WithGoals(b.Integrate)
	w.gates.WithFacts(b.Work)
	limits, err := diaglog.New(filepath.Join(cfg.LogsDir(), "limits.jsonl"), maxLimitRecords)
	if err != nil {
		return fmt.Errorf("bridges: set up the limit diagnostics: %w", err)
	}
	b.Run.WithDiagnostics(limits)
	b.Schedule = schedule.New(w.store, b.Run, b.Work, b.Environment).WithMaxAttempts(b.Work.MaxAttempts()).WithLogger(w.logger)
	if w.o.tick > 0 {
		b.Schedule.WithTick(w.o.tick)
	}
	b.Work.AfterRunEnded(b.Schedule.Kick)
	b.Verify.WithObserver(settledObservers{b.Work, b.Integrate, b.Schedule})
	b.Finished = finished.New(b.Environment.Now)
	b.Integrate.WithObserver(integratedObservers{b.Schedule, tidyAfterMerge{b.Work}}).AfterShip(func(ctx context.Context, g domain.Goal) {
		b.Work.TidyProject(ctx, g.ProjectID())
		b.Finished.Pushed(g)
	}).AfterReady(func(ctx context.Context, g domain.Goal) {
		if b.Handoff != nil {
			b.Handoff.Finished(ctx, g.ID())
		}
		if g.Published() {
			b.Finished.Published(g)
		}
	}).AfterShipFailure(func(_ context.Context, g domain.Goal) { b.Finished.PushFailed(g) })
	b.Land.AfterLand(func(ctx context.Context, t domain.Task) { b.Work.TidyProject(ctx, t.ProjectID()) })
	b.Work.WithTidier(worktreeTidier{git: b.Git, lists: lists, host: w.host})
	return nil
}

func (w *wiring) reviewAndGoal() error {
	b, cfg := w.b, w.cfg
	reviewerRuns := reviewRuns{runs: b.Run, toolbox: b.Toolbox, model: cfg.Models.Reviewer, window: cfg.Windows.Reviewer}
	b.Review = review.New(w.store, reviewerRuns, b.Git, b.Environment).WithTasks(w.store).WithResearch(b.Work).WithSettings(review.Settings{Logger: w.logger})
	b.Verify.WithReviewer(b.Review)
	b.Schedule.WithReviews(b.Review)
	hostRun := hostRuns{runs: b.Run, toolbox: b.Toolbox, git: b.Git, model: cfg.Models.Host, window: cfg.Windows.Host, logger: w.logger, places: &hostPlaces{places: map[domain.RunID]hostPlace{}}}
	summaries := repoSummarizer{git: b.Git}
	b.Goal = goal.New(w.store, hostRun, summaries, b.Environment).
		WithTasks(goalTasks{tasks: b.Task, work: b.Work}).
		WithScheduler(b.Schedule).
		AfterPlanning(b.Schedule.Kick).
		WithWaiting(b.Schedule).
		WithLoads(b.Schedule).
		WithChanges(b.Integrate).
		WithShips(b.Integrate).
		WithOpener(opener.New()).
		WithPullRequests(w.host).
		WithIssues(w.host).
		WithSettings(goal.Settings{Logger: w.logger})
	if w.o.holds != nil {
		b.Goal.WithHoldClock(w.o.holds)
	}
	b.Handoff = b.newHandoff(w.store, w.logger)
	b.Roster.WithActivity(rosterActivity{runs: b.Run, goals: b.Goal, work: w.store}).OnArrival(b.Schedule.Kick).OnArrival(b.Review.Arrived)
	b.Schedule.BeforePass(b.Roster.Settle)
	return nil
}

func (w *wiring) rooms() error {
	b := w.b
	roomRuns := roomRuns{runs: b.Run, toolbox: b.Toolbox, workspaces: b.Workspaces, models: w.cfg.Models, live: b.Settings.Live}
	b.Room = room.New(w.store, w.store, roomRuns, b.Environment).
		WithSettings(room.Settings{Logger: w.logger}).
		WithTasks(w.store).
		WithFiles(b.Git).
		WithEvents(b.Feed).
		WithMaxAttempts(b.Work.MaxAttempts()).
		WithUsage(b.Run).
		AfterChange(b.Schedule.Kick)
	b.Schedule.WithRooms(b.Room)
	b.Verify.WithRooms(b.Room)
	b.Integrate.WithRooms(b.Room)
	b.Work.WithDecisions(roomDecisions{b.Room}).WithDisputes(b.Room)
	return nil
}

func (w *wiring) standupClock() standup.Clock {
	if w.o.clock != nil {
		return w.o.clock
	}
	return w.b.Environment
}

func (w *wiring) thread() error {
	b, cfg, store := w.b, w.cfg, w.store
	slot, quiet, err := standupPlan(cfg.Standup)
	if err != nil {
		return err
	}
	b.Comments, b.Recheck = linecomments.New(store, b.Task, b.Work, b.Goal).WithPushes(b.Land), recheck.New(store, b.Verify, b.Integrate, b.Environment).WithLogger(w.logger)
	log := memory.WorkLog{Tasks: b.Task, Goals: b.Goal, Histories: store, Rooms: b.Room}
	vault, err := vaultfs.Open(cfg.VaultDir(), vaultfs.Git{PathEnv: pathOf(cfg.Claude.Env), Scratch: cfg.GitScratchDir(), Now: b.Environment.Now, Logger: w.logger})
	if err != nil {
		return err
	}
	b.Records = records.New(vault, vault, b.Environment).WithOpener(webOpener{opener.New()})
	b.Knowledge = knowledge.New(vault, vault, knowledgePlaces{tasks: store, roster: b.Roster}, b.Environment).WithCopies(offerfs.New(domain.KnowledgeCopiesFolder), cfg.SkillRunsDir())
	b.Integrate.WithPublisher(researchPublisher{git: b.Git, projects: store, records: b.Records, histories: store, now: b.Environment.Now})
	b.Work.WithInputs(researchInputs{records: b.Records, histories: store, runs: b.Run})
	clock := w.standupClock()
	b.Snoozes = snooze.New(store, func(ctx context.Context) ([]domain.Need, error) { return b.allNeeds(ctx) }, slot, clock.Now).WithLogger(w.logger)
	b.lede = newHostLede(b.Run, store, b.Workspaces, b.Environment, b.Settings.Live, w.logger)
	b.Standup = standup.New(standup.Sources{Goals: b.Goal, Tasks: b.Task, Runs: b.Run, Roster: b.Roster, Personas: store, Reasons: b.Schedule, Histories: store}, b.Records, clock).WithLogger(w.logger).WithKnowledge(knowledgeTally{b.Knowledge})
	if !cfg.Standup.NoLede {
		b.Standup.WithLede(b.lede)
	}
	b.Daily = standup.NewDaily(b.Standup, clock, slot, quiet).WithLogger(w.logger).WithOnWritten(b.Finished.Briefed)
	b.closers = append(b.closers, func() error {
		b.Daily.Close()
		b.Standup.Close()
		b.Records.Close()
		return vault.Close()
	})
	b.decisions = newGoalDecisions(b.Goal, b.Records, w.logger)
	b.Goal.AfterApprove(b.decisions.write)
	b.roomRecords = newRoomRecords(b.Room, b.Records, w.logger)
	b.Room.AfterDecided(b.roomRecords.write)
	b.closers = append(b.closers, func() error {
		b.roomRecords.close()
		return nil
	})
	notes := recordNotes{records: b.Records, log: w.logger}
	b.Proposals = proposals.New(store, notes, b.Environment)
	b.Confirmations = confirmations.New(store, b.Guard, approvalCards{b.Run}, b.Environment).WithEvents(b.Feed).WithLogger(w.logger)
	b.Memory = memory.New(notes, log, store, b.Environment.Now).WithProposer(b.Proposals)
	b.Suggestion = b.newSuggestions(store, w.logger)
	commits := commitReader{tasks: b.Task, projects: store, git: b.Git, newID: b.Environment.NewID}
	chat := chatRuns{runs: b.Run, toolbox: b.Toolbox, memory: b.Memory, commits: commits, suggest: b.Suggestion, workspaces: b.Workspaces, personaDirs: workspacefs.New(cfg.PersonaDir()), projects: store, team: teamBoard{store: store, runs: b.Run}, env: b.Environment, log: w.logger}
	b.Thread = thread.New(chat, store, b.Environment).
		WithModels(modelOfRole(cfg.Models)).
		WithWindows(windowOfRole(cfg.Windows)).
		WithLogger(w.logger).
		WithReader(b.Run, goalCards{goals: b.Goal, histories: store}).
		WithTasks(taskCards{tasks: b.Task, histories: store}).
		WithRooms(roomCards{rooms: b.Room, histories: store}).
		WithAsks(askCards{store: store}).
		WithShares(shareCards{store})
	b.Roster.OnArrival(b.Thread.TeamChanged)
	observers := runObservers{b.Work, b.Review, b.Goal, b.Schedule, b.Recheck, b.Thread, b.lede, b.Room, b.Toolbox}
	launched := taskRuns{b.Work, b.Review, b.Goal, b.Room, chat}
	b.Run.WithObserver(observers).WithTaskRuns(launched)
	b.Shares = shares.New(store, shareDisk{Store: sharefs.New(cfg.SharedDir()), Folders: sharefs.Folders{}}, sharePlaces{askPlaces: askPlaces{store: store, reviews: b.Review, rooms: b.Room, goals: b.Goal}, runs: launched}, b.Environment).WithLogger(w.logger).WithDownloads(sharefs.Downloads{})
	b.Claude.WhenUsable(func(was, now domain.RuntimeCheck) {
		if was.State() == domain.RuntimeNotSignedIn && now.SignedIn() && b.Run.Lane().Reason == run.LaneLogin {
			b.Run.ConfirmLogin()
		}
		observers.LaneOpened()
	})
	b.CLIUpdates = b.newCLIUpdates(cfg, quietRuntimes{runs: b.Run, freed: observers.CapChanged}, w.logger)
	reconsider := b.reconsiderGoal(w.logger)
	b.Task.AfterCancel(func(ctx context.Context, t domain.Task) {
		reconsider(ctx, t)
		b.Work.TidyProject(ctx, t.ProjectID())
	}).AfterMove(reconsider).AfterReviewSet(func(_ context.Context, t domain.Task) {
		if t.State() == domain.TaskStateVerifying {
			b.Verify.Queue(t.ID())
			b.Review.Arrived()
		}
	}).AfterChange(b.Schedule.Kick).AfterRootRemoved(func(ctx context.Context, project domain.ProjectID, root domain.Root) {
		b.Work.TidyRemovedRoot(ctx, project, root)
	})
	return nil
}

func pathOf(env []string) string {
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			return value
		}
	}
	return ""
}

func (b *Bridges) reconsiderGoal(logger *slog.Logger) func(ctx context.Context, t domain.Task) {
	return func(ctx context.Context, t domain.Task) {
		if !t.InGoal() {
			return
		}
		if _, err := b.Integrate.Ready(ctx, t.GoalID()); err != nil {
			logger.WarnContext(ctx, "bridges: the goal of a task that moved could not be checked for readiness", "task", t.ID().String(), "error", err)
		}
	}
}

func (b *Bridges) HTTPOptions(ui fs.FS, token string, logger *slog.Logger) httpapi.Options {
	return httpapi.Options{
		Roster: b.Roster, Run: b.Run, Task: b.Task, Work: b.Work, Land: b.Land, Goal: b.Goal, Integrate: b.Integrate, Schedule: b.Schedule, Schedules: b.Schedules, Room: b.Room, AlwaysBlue: b.AlwaysBlue, NotifyPrefs: b.NotifyPrefs, Appearance: b.Appearance, Phones: b.Phones, Pairing: b.Pairing, Weather: b.Weather, Update: b.Update, PullWatch: b.PullWatch, Finished: b.Finished, Push: b.Push, Snoozes: b.Snoozes, Search: b.Search, Comments: b.Comments, Skills: b.Skills, Confirmations: b.Confirmations,
		Thread: b.Thread, Suggestions: b.Suggestion, Memory: b.Memory, Proposals: b.Proposals, Asks: b.Asks, Shares: b.Shares, Progress: b.Progress, Records: b.Records, Knowledge: b.Knowledge, Standup: b.Standup, Runtimes: b.runtimeSources(), Audit: b.Audit, FirstRun: b.FirstRun, Owner: b.Owner, Recheck: b.Recheck, Reviews: b.Review, Footprint: b.Footprint, Folders: b.Folders, City: b.City, Wrap: b.Wrap, Settings: b.Settings, Feed: b.Feed, Guard: b.Guard,
		Uploads: b.Uploads, UI: ui, Token: token, Logger: logger,
	}
}

func (b *Bridges) Recover(ctx context.Context) error {
	err := errors.Join(b.Run.Recover(ctx), b.lede.endLeftovers(ctx), endLeftoverRuns(ctx, b.Run, room.FolderPrefix), endLeftoverRuns(ctx, b.Run, hostScratchPrefix), b.Work.Tidy(ctx, true), b.Work.Recover(ctx), b.Verify.Recover(ctx), b.Integrate.Recover(ctx), b.Goal.Recover(ctx), b.Room.Recover(ctx))
	b.Recheck.Start()
	b.Records.Start()
	b.decisions.catchUp()
	b.roomRecords.catchUp()
	b.Schedule.Start()
	b.Schedules.Start()
	b.startPush()
	b.Goal.StartHolds()
	b.watchRuntimes()
	b.CLIUpdates.Start()
	b.keepSkillsUpdated()
	b.Thread.Start()
	b.Daily.StartAfter(b.decisions.caught)
	return errors.Join(err, b.Asks.Recover(ctx), b.Confirmations.Recover(ctx))
}

type approvalCards struct{ run *run.Service }

func (c approvalCards) CardOpen(ctx context.Context, id domain.ApprovalID) (bool, error) {
	_, open, err := c.run.OpenApproval(ctx, id)
	return open, err
}

func (b *Bridges) Lede() standup.Lede { return b.lede }

func (b *Bridges) DecisionsCaughtUp() <-chan struct{} { return b.decisions.caught }

func (b *Bridges) Drain(ctx context.Context) error {
	b.CLIUpdates.Close()
	b.closeRuntimes()
	b.Pairing.Close()
	b.pairWire.wait()
	b.Asks.Drain()
	b.Confirmations.Drain()
	b.Recheck.Close()
	b.lede.shutDown()
	b.Room.Drain()
	b.Handoff.Drain()
	b.Thread.Close()
	b.Schedules.Close()
	b.Goal.Drain()
	b.Schedule.Drain()
	err := b.Run.Drain(ctx)
	b.Run.Wait()
	return err
}

func (b *Bridges) Close() error {
	var errs []error
	for _, closeFn := range slices.Backward(b.closers) {
		errs = append(errs, closeFn())
	}
	return errors.Join(errs...)
}

type settledObservers []verify.Observer

func (o settledObservers) Settled(ctx context.Context, t domain.Task) {
	for _, observer := range o {
		observer.Settled(ctx, t)
	}
}

type integratedObservers []integrate.Observer

func (o integratedObservers) Integrated(ctx context.Context, t domain.Task, g domain.Goal) {
	for _, observer := range o {
		observer.Integrated(ctx, t, g)
	}
}

type tidyAfterMerge struct{ work *work.Service }

func (t tidyAfterMerge) Integrated(ctx context.Context, task domain.Task, _ domain.Goal) {
	t.work.TidyProject(ctx, task.ProjectID())
}
