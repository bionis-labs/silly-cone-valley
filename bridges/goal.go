package bridges

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/history"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const hostScratchPrefix = "host-"

type hostRuns struct {
	runs    *run.Service
	toolbox goal.Toolbox
	git     *gitrepo.Git
	model   string
	window  int
	logger  *slog.Logger
	places  *hostPlaces
}

type hostPlace struct {
	repository domain.Repository
	dir        string
}

type hostPlaces struct {
	mu     sync.Mutex
	places map[domain.RunID]hostPlace
}

func (p *hostPlaces) put(id domain.RunID, place hostPlace) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.places[id] = place
}

func (p *hostPlaces) take(id domain.RunID) (hostPlace, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	place, ok := p.places[id]
	delete(p.places, id)
	return place, ok
}

func (h hostRuns) CanStart(ctx context.Context, persona domain.PersonaID) error {
	err := h.runs.CanStart(persona)
	if errors.Is(err, run.ErrPersonaBusy) && h.idleChat(ctx, persona) != "" {
		return nil
	}
	return err
}

func (h hostRuns) idleChat(ctx context.Context, persona domain.PersonaID) string {
	return idleChatOf(ctx, h.runs, persona)
}

func idleChatOf(ctx context.Context, runs *run.Service, persona domain.PersonaID) string {
	live, held, err := runs.LiveOf(ctx, persona)
	if err != nil || !held || !isIdleChat(live) {
		return ""
	}
	return live.ID
}

func isIdleChat(live run.LiveRun) bool {
	return live.Chat && !live.TurnRunning && live.State == string(domain.RunStateLive)
}

func (h hostRuns) Start(ctx context.Context, req goal.StartRun) error {
	if idle := h.idleChat(ctx, req.Persona); idle != "" {
		if err := h.runs.Stop(ctx, idle); err != nil {
			return err
		}
	}
	dir := req.Repository.String()
	if !req.InPlace {
		var err error
		if dir, err = h.git.Look(ctx, req.Repository, hostScratchPrefix+req.RunID.String(), req.Base); err != nil {
			return err
		}
		h.places.put(req.RunID, hostPlace{repository: req.Repository, dir: dir})
	}
	access, err := h.toolbox.OpenHost(ctx, req.RunID, req.Agent)
	if err != nil {
		return err
	}
	_, err = h.runs.StartIn(ctx, run.StartInRequest{
		RunID: req.RunID.String(), PersonaID: req.Persona.String(), Workspace: dir, Prompt: req.Prompt,
		Task: run.TaskRun{Regular: true, InPlace: req.InPlace, Model: h.model, MCPConfig: access.MCPConfig, Env: access.Env, Gateway: access.Tools, Autocompact: h.window},
	})
	return err
}

func (h hostRuns) Reopen(ctx context.Context, id domain.RunID, agent goal.Agent, inPlace bool) (run.TaskRun, error) {
	access, err := h.toolbox.OpenHost(ctx, id, agent)
	if err != nil {
		return run.TaskRun{}, err
	}
	return run.TaskRun{Regular: true, InPlace: inPlace, MCPConfig: access.MCPConfig, Env: access.Env, Gateway: access.Tools}, nil
}

func (h hostRuns) Stop(ctx context.Context, id domain.RunID) error {
	return h.runs.Stop(ctx, id.String())
}

func (h hostRuns) Close(id domain.RunID) {
	h.toolbox.Close(id)
	place, ok := h.places.take(id)
	if !ok {
		return
	}
	if err := h.git.Unlook(context.Background(), place.repository, place.dir); err != nil {
		h.logger.Warn("goal: the host's worktree could not be removed, the next start tidies it", "dir", place.dir, "error", err)
	}
}

func (h hostRuns) IsHost(ctx context.Context, id domain.RunID) (bool, error) {
	detail, err := h.runs.Detail(ctx, id.String(), 0, 1)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return filepath.Base(detail.Run.Workspace) == hostScratchPrefix+id.String(), nil
}

type repoSummarizer struct{ git *gitrepo.Git }

func (s repoSummarizer) BaseCommit(ctx context.Context, repository domain.Repository, branch domain.Branch) (domain.GitHash, error) {
	return s.git.BaseCommit(ctx, repository, branch)
}

func (s repoSummarizer) Remote(ctx context.Context, repository domain.Repository) (string, error) {
	return s.git.Remote(ctx, repository)
}

func (s repoSummarizer) Summary(ctx context.Context, project domain.Project, commit domain.GitHash) (goal.RepoSummary, error) {
	if project.Home().IsFolder() {
		return goal.RepoSummary{}, nil
	}
	return s.git.Summary(ctx, project.Home().Repository(), commit)
}

type pastDecisions struct{ history *history.Service }

func (p pastDecisions) PastDecisions(ctx context.Context, project domain.ProjectID, limit int) ([]goal.PastDecision, error) {
	decided, err := p.history.Decisions(ctx, project, limit)
	past := make([]goal.PastDecision, len(decided))
	for i, d := range decided {
		past[i] = goal.PastDecision(d)
	}
	return past, err
}

type goalTasks struct {
	tasks *task.Service
	work  *work.Service
}

func (g goalTasks) Stop(ctx context.Context, id string) (task.TaskView, error) {
	return g.work.Stop(ctx, id)
}

func (g goalTasks) Cancel(ctx context.Context, id string) (task.TaskView, error) {
	return g.tasks.Cancel(ctx, id)
}
