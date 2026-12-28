package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

const (
	memoryRecallName   = "memory_recall"
	memorySaveName     = "memory_save"
	memoryRecallSchema = `{"type":"object","properties":{"query":{"type":"string"},"persona":{"type":"string"}}}`
	commitReadName     = "commit_read"
	commitReadSchema   = `{"type":"object","properties":{"commit":{"type":"string"},"path":{"type":"string"}},"required":["commit"]}`
	goalSuggestName    = "goal_suggest"
	goalSuggestSchema  = `{"type":"object","properties":{"brief":{"type":"string"},"project":{"type":"string"}},"required":["brief"]}`
	memorySaveSchema   = `{"type":"object","properties":{"title":{"type":"string"},"text":{"type":"string"}},"required":["title","text"]}`
)

type recallArgs struct {
	Query   string `json:"query"`
	Persona string `json:"persona"`
}

type commitArgs struct {
	Commit string `json:"commit"`
	Path   string `json:"path"`
}

type suggestArgs struct {
	Brief   string `json:"brief"`
	Project string `json:"project"`
}

type saveArgs struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

func (b *Toolbox) OpenPersona(ctx context.Context, id domain.RunID, agent thread.Agent) (run.GatewayAccess, error) {
	if agent == nil {
		return run.GatewayAccess{}, errors.New("mcpgateway: a persona toolbox needs an agent to read memory with")
	}
	tools := slices.Concat(personaTools(agent), b.asks(id, true), b.checklist(id), b.shared(id), b.kept(id), b.pullWork(ctx, agent), b.goalAmend(ctx, agent), b.keptSchedules(ctx, id, agent), b.keptProjects(ctx, agent), b.keptApp(ctx, agent), b.chatHistory(ctx, agent))
	if switched, ok := agent.(notesSwitch); ok && !switched.NotesEnabled(ctx) {
		tools = slices.DeleteFunc(tools, func(t Tool) bool { return t.Name == memorySaveName })
	}
	if switched, ok := agent.(requestsSwitch); ok && !switched.MayRequestWork(ctx) {
		tools = slices.DeleteFunc(tools, func(t Tool) bool { return t.Name == domain.WorkRequestTool })
	}
	return b.open(id, tools)
}

type requestsSwitch interface {
	MayRequestWork(ctx context.Context) bool
}

type notesSwitch interface {
	NotesEnabled(ctx context.Context) bool
}

func personaTools(agent thread.Agent) []Tool {
	return []Tool{{
		Name: memoryRecallName, InputSchema: jsontext.Value(memoryRecallSchema),
		Description: "Look up what you remember: your notes and your work log (tasks, commits, branches, pull requests, reviews and their reasoning, goals and plans). " +
			"The work log is written by the engine from what really happened, so trust it over your own recollection. Give a query to search, or none for the newest entries. " +
			"Pass the id of another persona (for example gilfoyle or dinesh) to read theirs instead; read only. To see what a logged commit changed, use commit_read.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args recallArgs
			if err := decodeArgs(raw, &args); err != nil {
				return rejected(err.Error())
			}
			text, err := agent.Recall(ctx, args.Persona, args.Query)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}, {
		Name: memorySaveName, InputSchema: jsontext.Value(memorySaveSchema),
		Description: "Save a short note to your own memory for later: a lesson, a preference of the owner, a decision and why. A title and a few sentences. " +
			"Facts the engine already logs (commits, verdicts) do not need a note. For something the next person working on a project should know, use knowledge_save instead.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args saveArgs
			if err := decodeArgs(raw, &args); err != nil {
				return rejected(err.Error())
			}
			text, err := agent.Remember(ctx, args.Title, args.Text)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}, {
		Name: commitReadName, InputSchema: jsontext.Value(commitReadSchema),
		Description: "Read a commit from the work log, even after your session was compacted: its message and full patch, or with a path the content of that one file at the commit. " +
			"Give the commit hash as the work log prints it (at least 7 characters). Read only. You can read any persona's commits, a teammate's included.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args commitArgs
			if err := decodeArgs(raw, &args); err != nil {
				return rejected(err.Error())
			}
			text, err := agent.Commit(ctx, args.Commit, args.Path)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}, {
		Name: goalSuggestName, InputSchema: jsontext.Value(goalSuggestSchema),
		Description: "Only the host can use this. Propose a goal to the owner when the talk shows a piece of work worth doing. It appears as a card in this thread and nothing starts " +
			"until the owner accepts it. Write the brief as the owner would: what to achieve and why, in a few sentences. " +
			"Name the project it belongs to in project (its name as the board shows it) when you know it: the owner then finds it already chosen. Leave project out when you are not sure, and the owner picks one.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args suggestArgs
			if err := decodeArgs(raw, &args); err != nil {
				return rejected(err.Error())
			}
			text, err := agent.SuggestGoal(ctx, args.Brief, args.Project)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}}
}
