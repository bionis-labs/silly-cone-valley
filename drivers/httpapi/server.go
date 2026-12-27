package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
	"github.com/bionis-labs/silly-cone-valley/usecases/appearance"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/finished"
	"github.com/bionis-labs/silly-cone-valley/usecases/firstrun"
	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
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
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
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
	"github.com/bionis-labs/silly-cone-valley/usecases/weather"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
	"github.com/bionis-labs/silly-cone-valley/usecases/wrap"
)

var Version = "dev"

const (
	Protocol = "1.0.0"

	shutdownGrace = 5 * time.Second
)

type Rechecker interface {
	Recheck(ctx context.Context, taskID string) (task.TaskView, error)
}

type Reviews interface {
	TaskOfRun(id domain.RunID) (domain.TaskID, bool)
}

type Options struct {
	Roster        *roster.Service
	Run           *run.Service
	Runtimes      map[domain.RuntimeKind]RuntimeSource
	Audit         *audit.Service
	FirstRun      *firstrun.Service
	Owner         *owner.Service
	Task          *task.Service
	Work          *work.Service
	Land          *land.Service
	Goal          *goal.Service
	Integrate     *integrate.Service
	Schedule      *schedule.Service
	Schedules     *schedules.Service
	Thread        *thread.Service
	Suggestions   *suggestion.Service
	Memory        *memory.Service
	Proposals     *proposals.Service
	Asks          *asks.Service
	Shares        *shares.Service
	Progress      *progress.Service
	Records       *records.Service
	Knowledge     *knowledge.Service
	Standup       *standup.Service
	Room          *room.Service
	AlwaysBlue    *alwaysblue.Service
	NotifyPrefs   *notifyprefs.Service
	Appearance    *appearance.Service
	Phones        *phones.Service
	Pairing       *pairing.Service
	Weather       *weather.Service
	Update        *update.Service
	PullWatch     *pullwatch.Service
	Finished      *finished.Tracker
	Push          *push.Service
	Snoozes       *snooze.Service
	Search        *chatsearch.Service
	Comments      *linecomments.Service
	Skills        *skills.Service
	Confirmations *confirmations.Service
	Recheck       Rechecker
	Reviews       Reviews
	Footprint     *footprint.Service
	Folders       *folders.Service
	City          *city.Service
	Wrap          *wrap.Service
	Settings      *settings.Service
	Feed          *feed.Service
	Guard         *idempotency.Guard
	Uploads       Uploader
	UI            fs.FS
	Token         string
	Logger        *slog.Logger
}

type Server struct {
	opts      Options
	runStored confirmations.Runner
	sessions  *sessions
	hosts     map[string]bool
	origins   map[string]bool
}

func New(opts Options, port int) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	p := strconv.Itoa(port)
	hosts := map[string]bool{"127.0.0.1:" + p: true}
	origins := map[string]bool{"http://127.0.0.1:" + p: true}
	s := &Server{opts: opts, sessions: newSessions(), hosts: hosts, origins: origins}
	s.runStored = s.runConfirmed
	if opts.Pairing != nil && opts.Confirmations != nil {
		opts.Pairing.OnClosed(s.closePairingCards)
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/hello", s.hello)
	mux.HandleFunc("POST /auth/session", s.createSession)
	mux.Handle("GET /api/v1/snapshot/roster", s.authenticated(http.HandlerFunc(s.rosterSnapshot)))
	mux.Handle("GET /api/v1/snapshot/desk", s.authenticated(http.HandlerFunc(s.deskSnapshot)))
	mux.Handle("GET /api/v1/snapshot/footprint", s.authenticated(http.HandlerFunc(s.footprintSnapshot)))
	mux.Handle("GET /api/v1/snapshot/settings", s.authenticated(http.HandlerFunc(s.settingsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/metrics", s.authenticated(http.HandlerFunc(s.metricsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/board", s.authenticated(http.HandlerFunc(s.boardSnapshot)))
	mux.Handle("GET /api/v1/snapshot/weather", s.authenticated(http.HandlerFunc(s.weatherSnapshot)))
	mux.Handle("GET /api/v1/snapshot/github", s.authenticated(http.HandlerFunc(s.githubSnapshot)))
	mux.Handle("GET /api/v1/snapshot/update", s.authenticated(http.HandlerFunc(s.updateSnapshot)))
	mux.Handle("GET /api/v1/snapshot/city", s.authenticated(http.HandlerFunc(s.citySnapshot)))
	mux.Handle("GET /api/v1/snapshot/city-work", s.authenticated(http.HandlerFunc(s.cityWorkSnapshot)))
	mux.Handle("GET /api/v1/snapshot/city-file", s.authenticated(http.HandlerFunc(s.cityFileSnapshot)))
	mux.Handle("GET /city/file", s.authenticated(http.HandlerFunc(s.cityFileContent)))
	mux.Handle("GET /api/v1/snapshot/folders", s.authenticated(http.HandlerFunc(s.foldersSnapshot)))
	mux.Handle("GET /api/v1/snapshot/wrap", s.authenticated(http.HandlerFunc(s.wrapSnapshot)))
	mux.Handle("GET /api/v1/snapshot/models", s.authenticated(http.HandlerFunc(s.modelsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/persona/{id}", s.authenticated(http.HandlerFunc(s.personaSnapshot)))
	mux.Handle("GET /api/v1/snapshot/memory/{id}", s.authenticated(http.HandlerFunc(s.memorySnapshot)))
	mux.Handle("GET /api/v1/snapshot/records", s.authenticated(http.HandlerFunc(s.recordsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/record/{id...}", s.authenticated(http.HandlerFunc(s.recordSnapshot)))
	mux.Handle("GET /api/v1/snapshot/record-diff/{id...}", s.authenticated(http.HandlerFunc(s.recordDiffSnapshot)))
	mux.Handle("GET /api/v1/snapshot/knowledge", s.authenticated(http.HandlerFunc(s.knowledgeSnapshot)))
	mux.Handle("GET /api/v1/snapshot/knowledge/{id...}", s.authenticated(http.HandlerFunc(s.knowledgeEntrySnapshot)))
	mux.Handle("GET /api/v1/snapshot/knowledge-diff/{id...}", s.authenticated(http.HandlerFunc(s.knowledgeDiffSnapshot)))
	mux.Handle("GET /api/v1/snapshot/chat-search", s.authenticated(http.HandlerFunc(s.chatSearchSnapshot)))
	mux.Handle("GET /api/v1/snapshot/thread/{id}", s.authenticated(http.HandlerFunc(s.threadSnapshot)))
	mux.Handle("GET /api/v1/snapshot/project/{id}/issues", s.authenticated(http.HandlerFunc(s.issuesSnapshot)))
	mux.Handle("GET /api/v1/snapshot/goals", s.authenticated(http.HandlerFunc(s.goalsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/goal/{id}", s.authenticated(http.HandlerFunc(s.goalSnapshot)))
	mux.Handle("GET /api/v1/snapshot/goal-pull-requests/{id}", s.authenticated(http.HandlerFunc(s.goalPullRequests)))
	mux.Handle("GET /api/v1/snapshot/task-pull-requests/{id}", s.authenticated(http.HandlerFunc(s.taskPullRequests)))
	mux.Handle("GET /api/v1/snapshot/always-blue", s.authenticated(http.HandlerFunc(s.alwaysBlueSnapshot)))
	mux.Handle("GET /api/v1/snapshot/notify", s.authenticated(http.HandlerFunc(s.notifySnapshot)))
	mux.Handle("GET /api/v1/snapshot/appearance", s.authenticated(http.HandlerFunc(s.appearanceSnapshot)))
	mux.Handle("GET /api/v1/snapshot/note-proposals", s.authenticated(http.HandlerFunc(s.proposalsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/asks", s.authenticated(http.HandlerFunc(s.asksSnapshot)))
	mux.Handle("GET /api/v1/snapshot/ask/{id}", s.authenticated(http.HandlerFunc(s.askSnapshot)))
	mux.Handle("GET /api/v1/snapshot/shares", s.authenticated(http.HandlerFunc(s.sharesSnapshot)))
	mux.Handle("GET /shared/ref", s.authenticated(http.HandlerFunc(s.shareReference)))
	mux.Handle("GET /shared/{id}/{n}/{name}", s.authenticated(http.HandlerFunc(s.shareContent)))
	mux.Handle("GET /api/v1/snapshot/skills", s.authenticated(http.HandlerFunc(s.skillsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/skills/bulk", s.authenticated(http.HandlerFunc(s.bulkSkillsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/skills/global", s.authenticated(http.HandlerFunc(s.globalSkillsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/skill/{id}", s.authenticated(http.HandlerFunc(s.skillSnapshot)))
	mux.Handle("GET /api/v1/snapshot/phone-host", s.authenticated(http.HandlerFunc(s.phoneHostSnapshot)))
	mux.Handle("GET /api/v1/snapshot/push", s.authenticated(http.HandlerFunc(s.pushSnapshot)))
	mux.Handle("GET /api/v1/snapshot/snoozes", s.authenticated(http.HandlerFunc(s.snoozesSnapshot)))
	mux.Handle("GET /api/v1/snapshot/schedules", s.authenticated(http.HandlerFunc(s.schedulesSnapshot)))
	mux.Handle("POST /api/v1/schedules/preview", s.authenticated(s.sameOrigin(http.HandlerFunc(s.previewSchedule))))
	mux.Handle("GET /api/v1/snapshot/phones", s.authenticated(http.HandlerFunc(s.pairedPhonesSnapshot)))
	mux.Handle("GET /api/v1/snapshot/phone-pairing", s.authenticated(http.HandlerFunc(s.pairingSnapshot)))
	mux.Handle("GET /api/v1/snapshot/confirmations", s.authenticated(http.HandlerFunc(s.confirmationsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/rooms", s.authenticated(http.HandlerFunc(s.roomsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/room/{id}", s.authenticated(http.HandlerFunc(s.roomSnapshot)))
	mux.Handle("GET /api/v1/snapshot/task/{id}", s.authenticated(http.HandlerFunc(s.taskSnapshot)))
	mux.Handle("GET /api/v1/snapshot/task/{id}/review", s.authenticated(http.HandlerFunc(s.reviewSnapshot)))
	mux.Handle("GET /api/v1/snapshot/task/{id}/image", s.authenticated(http.HandlerFunc(s.taskImage)))
	mux.Handle("GET /api/v1/snapshot/usage", s.authenticated(http.HandlerFunc(s.usageSnapshot)))
	mux.Handle("GET /api/v1/snapshot/needs", s.authenticated(http.HandlerFunc(s.needsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/runs", s.authenticated(http.HandlerFunc(s.runsSnapshot)))
	mux.Handle("GET /api/v1/snapshot/run/{id}", s.authenticated(http.HandlerFunc(s.runSnapshot)))
	mux.Handle("GET /api/v1/events", s.authenticated(http.HandlerFunc(s.events)))
	mux.Handle("GET /api/v1/live/{run}", s.authenticated(http.HandlerFunc(s.live)))
	mux.Handle("POST /api/v1/uploads", s.authenticated(s.sameOrigin(http.HandlerFunc(s.upload))))
	mux.Handle("POST /api/v1/commands", s.authenticated(s.sameOrigin(http.HandlerFunc(s.commands))))
	mux.Handle("GET /", http.FileServerFS(s.opts.UI))
	return s.hostGuard(securityHeaders(mux))
}

func Serve(ctx context.Context, ln net.Listener, opts Options) error {
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return fmt.Errorf("httpapi: listener is not TCP: %s", ln.Addr())
	}
	unspoken := newUnspokenConns()
	srv := &http.Server{
		Handler:           New(opts, addr.Port).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ConnState:         unspoken.track,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return fmt.Errorf("httpapi: serve: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGrace)
	defer cancel()
	unspoken.closeAll()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("httpapi: shutdown: %w", err)
	}
	return nil
}
