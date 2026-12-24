package bridges

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/suggestion"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type personaAgent struct {
	persona     domain.PersonaID
	run         domain.RunID
	memory      *memory.Service
	commits     commitReader
	suggestions *suggestion.Service
	projects    projectBoard
}

func (a personaAgent) Recall(ctx context.Context, subject, query string) (string, error) {
	recollection, err := a.memory.Recall(ctx, a.persona, domain.PersonaID(subject), query)
	if err != nil {
		return "", err
	}
	return recollection.Text(), nil
}

func (a personaAgent) MayRequestWork(ctx context.Context) bool {
	return a.suggestions.MayRequest(ctx, a.persona)
}

func (a personaAgent) MayWorkOnPullRequests(ctx context.Context) bool {
	return a.suggestions.IsHost(ctx, a.persona)
}

func (a personaAgent) MayAmendGoals(ctx context.Context) bool {
	return a.suggestions.IsHost(ctx, a.persona)
}

func (a personaAgent) Identity() (domain.PersonaID, domain.RunID) { return a.persona, a.run }

func (a personaAgent) NotesEnabled(ctx context.Context) bool {
	return a.memory.NotesEnabled(ctx, a.persona)
}

func (a personaAgent) Remember(ctx context.Context, title, text string) (string, error) {
	remembered, err := a.memory.Remember(ctx, a.persona, a.run, title, text)
	if err != nil {
		return "", err
	}
	if remembered.Proposed {
		return fmt.Sprintf("Saved the note %q as a proposal for the owner to accept. It is not in your memory unless they accept it. You have %s waiting for them.", remembered.Note.Title, notesCount(remembered.Waiting)), nil
	}
	return fmt.Sprintf("Saved the note %q to your memory.", remembered.Note.Title), nil
}

func (a personaAgent) Commit(ctx context.Context, commit, path string) (string, error) {
	return a.commits.Read(ctx, commit, path)
}

func (a personaAgent) SuggestGoal(ctx context.Context, brief, project string) (string, error) {
	chosen, err := a.projectNamed(ctx, project)
	if err != nil {
		return "", err
	}
	view, err := a.suggestions.Suggest(ctx, a.persona, brief, chosen)
	if err != nil {
		return "", err
	}
	if chosen != "" {
		return fmt.Sprintf("Suggested to the owner: %q. They see it as a card in this thread with the project already chosen, and nothing starts until they accept it.", view.Brief), nil
	}
	return fmt.Sprintf("Suggested to the owner: %q. They see it as a card in this thread and nothing starts until they accept it and pick a project.", view.Brief), nil
}

func (a personaAgent) projectNamed(ctx context.Context, name string) (domain.ProjectID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	board, err := a.projects.Board(ctx)
	if err != nil {
		return "", err
	}
	names := make([]string, len(board.Projects))
	for i, p := range board.Projects {
		if p.ID().String() == name || strings.EqualFold(p.Name().String(), name) {
			return p.ID(), nil
		}
		names[i] = p.Name().String()
	}
	return "", &domain.ValidationError{Field: "project", Reason: "no project is named " + name + ": the projects are " + strings.Join(names, ", ") + ". Leave project out and the owner picks one."}
}

type chatRuns struct {
	runs        *run.Service
	toolbox     thread.Toolbox
	memory      *memory.Service
	commits     commitReader
	suggest     *suggestion.Service
	workspaces  run.Workspaces
	personaDirs run.Workspaces
	projects    projectBoard
	team        teamBoard
	env         run.Environment
	log         *slog.Logger
}

type projectBoard interface {
	Board(ctx context.Context) (task.Snapshot, error)
}

func (c chatRuns) agent(persona domain.PersonaID, runID domain.RunID) personaAgent {
	return personaAgent{persona: persona, run: runID, memory: c.memory, commits: c.commits, suggestions: c.suggest, projects: c.projects}
}

func (c chatRuns) Send(ctx context.Context, runID, text string) error {
	return c.runs.Send(ctx, runID, text)
}

func (c chatRuns) Stop(ctx context.Context, runID string) error { return c.runs.Stop(ctx, runID) }

func (c chatRuns) NewConversation(ctx context.Context, personaID string) error {
	return c.runs.NewConversation(ctx, personaID)
}

func (c chatRuns) LiveOf(ctx context.Context, persona domain.PersonaID) (run.LiveRun, bool, error) {
	return c.runs.LiveOf(ctx, persona)
}

func (c chatRuns) Context(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	detail, err := c.runs.Detail(ctx, id.String(), 0, 1)
	if errors.Is(err, domain.ErrNotFound) {
		return run.TaskRun{}, false, nil
	}
	if err != nil {
		return run.TaskRun{}, false, err
	}
	persona, err := domain.ParsePersonaID(detail.Run.PersonaID)
	if err != nil {
		return run.TaskRun{}, false, err
	}
	inFolder, err := c.inPersonaFolder(ctx, persona, detail.Run.Workspace)
	if err != nil || !inFolder {
		return run.TaskRun{}, false, err
	}
	chat := run.TaskRun{Chat: true, Regular: true}
	access, err := c.toolbox.OpenPersona(ctx, id, c.agent(persona, id))
	if err != nil {
		return run.TaskRun{}, false, err
	}
	chat.MCPConfig, chat.Env, chat.Gateway = access.MCPConfig, access.Env, access.Tools
	return chat, true, nil
}

func (c chatRuns) inPersonaFolder(ctx context.Context, persona domain.PersonaID, workspace string) (bool, error) {
	folder, err := c.personaDirs.Locate(ctx, persona.String())
	if err != nil {
		return false, err
	}
	return folder == workspace, nil
}

func (c chatRuns) Start(ctx context.Context, in run.StartInput) (run.RunView, error) {
	persona, err := domain.ParsePersonaID(in.PersonaID)
	if err != nil {
		return run.RunView{}, err
	}
	id := c.env.NewID()
	dir, err := c.personaDirs.Create(ctx, persona.String())
	if err != nil {
		return run.RunView{}, err
	}
	access, err := c.toolbox.OpenPersona(ctx, domain.RunID(id), c.agent(persona, domain.RunID(id)))
	if err != nil {
		return run.RunView{}, err
	}
	view, err := c.runs.StartIn(ctx, run.StartInRequest{
		Owner: true, RunID: id, PersonaID: in.PersonaID, Workspace: dir, Prompt: in.Prompt, Expect: in.Expect,
		Task: run.TaskRun{Model: in.Model, Autocompact: in.Autocompact, MCPConfig: access.MCPConfig, Env: access.Env, Regular: true, Gateway: access.Tools, Opening: c.opening(ctx, persona, domain.RunID(id))},
	})
	if err != nil {
		c.toolbox.Close(domain.RunID(id))
		return view, err
	}
	c.replaceParked(ctx, persona, domain.RunID(view.ID))
	return view, nil
}

func (c chatRuns) opening(ctx context.Context, persona domain.PersonaID, id domain.RunID) string {
	projects := c.projectsSection(ctx, id)
	board, err := c.team.ForHost(ctx, persona, id.String())
	if err != nil {
		c.log.WarnContext(ctx, "bridges: who is on what could not be read, the host's conversation starts without it", "run", id.String(), "error", err)
	}
	return strings.Join(slices.DeleteFunc([]string{projects, board}, func(s string) bool { return s == "" }), "\n\n")
}

func (c chatRuns) projectsSection(ctx context.Context, id domain.RunID) string {
	if c.projects == nil {
		return ""
	}
	board, err := c.projects.Board(ctx)
	if err != nil {
		c.log.WarnContext(ctx, "bridges: the projects could not be read, the conversation starts without them", "run", id.String(), "error", err)
		return ""
	}
	return domain.ProjectsSection(id, board.Projects)
}

func (c chatRuns) replaceParked(ctx context.Context, persona domain.PersonaID, keep domain.RunID) {
	folder, err := c.personaDirs.Locate(ctx, persona.String())
	if err != nil {
		c.log.WarnContext(ctx, "bridges: parked conversation runs were not replaced", "persona", persona.String(), "error", err)
		return
	}
	chat := func(v run.RunView) bool { return isConversationRun(folder, v) }
	if _, err := c.runs.ReplaceParked(ctx, persona, keep, chat); err != nil {
		c.log.WarnContext(ctx, "bridges: parked conversation runs were not replaced", "persona", persona.String(), "error", err)
	}
}

func isConversationRun(personaFolder string, v run.RunView) bool {
	return v.Workspace != "" && v.Workspace == personaFolder
}

func notesCount(n int) string {
	if n == 1 {
		return "1 note"
	}
	return fmt.Sprintf("%d notes", n)
}
