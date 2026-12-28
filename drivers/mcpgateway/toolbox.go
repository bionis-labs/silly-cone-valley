package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	submitName = "work_submit"
	blockName  = "work_block"
	noteName   = "work_note"
)

type Toolbox struct {
	gateway      *Gateway
	port         int
	mu           sync.Mutex
	tokens       map[domain.RunID]string
	asker        Asker
	requester    Requester
	progress     ProgressKeeper
	sharer       Sharer
	knowledge    KnowledgeKeeper
	puller       PullWorker
	pullReviewer PullReviewer
	amender      GoalAmender
	schedules    ScheduleDesk
	projects     ProjectDesk
	app          AppDesk
	history      HistoryDesk
}

func NewToolbox(gateway *Gateway, port int) *Toolbox {
	return &Toolbox{gateway: gateway, port: port, tokens: map[domain.RunID]string{}}
}

func Launch(log *slog.Logger) (*Toolbox, func() error, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, fmt.Errorf("mcpgateway: listen on loopback: %w", err)
	}
	gateway := New().WithLogger(log)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var serving sync.WaitGroup
	serving.Go(func() { done <- Serve(ctx, ln, gateway) })
	stop := func() error {
		cancel()
		serving.Wait()
		return <-done
	}
	return NewToolbox(gateway, ln.Addr().(*net.TCPAddr).Port), stop, nil
}

func (b *Toolbox) Open(ctx context.Context, id domain.RunID, agent work.Agent) (run.GatewayAccess, error) {
	if agent == nil {
		return run.GatewayAccess{}, errors.New("mcpgateway: a toolbox needs an agent to hand the work to")
	}
	tools, err := withInputs(ctx, id, agent, slices.Concat(workTools(id, agent), b.asks(id, true), b.checklist(id), b.shared(id), b.kept(id)))
	if err != nil {
		return run.GatewayAccess{}, err
	}
	return b.open(id, tools)
}

func (b *Toolbox) open(id domain.RunID, tools []Tool) (run.GatewayAccess, error) {
	b.mu.Lock()
	token, held := b.tokens[id]
	if held {
		b.gateway.Replace(token, tools)
	} else {
		var err error
		if token, err = b.gateway.Issue(tools); err != nil {
			b.mu.Unlock()
			return run.GatewayAccess{}, err
		}
		b.tokens[id] = token
	}
	b.mu.Unlock()
	names := make([]string, len(tools))
	for i, tool := range tools {
		names[i] = domain.GatewayToolPrefix + tool.Name
	}
	return run.GatewayAccess{MCPConfig: Config(b.port), Env: []string{TokenEnv + "=" + token}, Tools: names}, nil
}

func (b *Toolbox) Close(run domain.RunID) {
	b.mu.Lock()
	token, ok := b.tokens[run]
	delete(b.tokens, run)
	b.mu.Unlock()
	if ok {
		b.gateway.Revoke(token)
	}
}

type submitArgs struct {
	Checklist []checklistArg `json:"checklist"`
	Review    reviewArg      `json:"review"`
	Consult   consultArg     `json:"consult"`
}

type consultArg struct {
	Role string `json:"role"`
	Ask  string `json:"ask"`
}

func (a consultArg) input() domain.ConsultInput { return domain.ConsultInput(a) }

func consultInputs(args []consultArg) []domain.ConsultInput {
	var out []domain.ConsultInput
	for _, a := range args {
		out = append(out, a.input())
	}
	return out
}

var consultSchema = `{"type":"object","additionalProperties":false,"properties":{"role":{"type":"string","enum":` + roleEnum(domain.ConsultRoles()) + `},"ask":{"type":"string","maxLength":4000}},"required":["role","ask"]}`

type reviewArg struct {
	Level  string `json:"level"`
	Reason string `json:"reason"`
}

func (a reviewArg) input() domain.ReviewChoiceInput {
	return domain.ReviewChoiceInput{Level: a.Level, Reason: a.Reason}
}

const (
	reviewProperty     = `"review":{"type":"object","additionalProperties":false,"properties":{"level":{"type":"string","enum":["none","light","full"]},"reason":{"type":"string","maxLength":1000}},"required":["level","reason"]}`
	reviewDescription  = "If the change turns out riskier than the task's review level, add review {level, reason} to ask for a light or a full review; a hand-in can only raise it. "
	consultDescription = "If another craft should look at one question, add consult {role, ask}: a light pass by that role after the review, never your own role, the host or the reviewer. "
)

func consultReply(s work.Submission) string {
	switch {
	case s.Consult == "":
		return ""
	case s.Consulted:
		return " The " + s.Consult.String() + " consult reads it after the review."
	}
	return " The " + s.Consult.String() + " consult was already asked for."
}

func reviewReply(s work.Submission) string {
	switch {
	case s.Review == "":
		return ""
	case s.Raised:
		return " The review is now " + s.Review.String() + "."
	}
	return " The review stays " + s.Review.String() + "; a hand-in can only ask for more."
}

type checklistArg struct {
	Criterion string `json:"criterion"`
	Met       bool   `json:"met"`
	Evidence  string `json:"evidence"`
}

type blockArgs struct {
	Reason        string `json:"reason"`
	ConflictsWith string `json:"conflicts_with"`
}

type noteArgs struct {
	Text string `json:"text"`
}

func workTools(run domain.RunID, agent work.Agent) []Tool {
	return []Tool{
		{
			Name: submitName, InputSchema: jsontext.Value(submitSchema),
			Description: "Hand your finished work to the engine for checking. Commit everything on your task branch first. " +
				"Give one checklist entry for each acceptance criterion of your task: the criterion id (a1, a2, ...), whether it is met, and the evidence (a test name, a file, a command and its result). " +
				reviewDescription + consultDescription + "Call this once, when the work is done, then stop working. If it answers that your work conflicts with the goal, nothing was handed in: do what the answer says and call it again.",
			Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
				var args submitArgs
				if err := decodeArgs(raw, &args); err != nil {
					return Result{Text: err.Error(), IsError: true}, nil
				}
				entries := make([]domain.ChecklistEntry, len(args.Checklist))
				for i, e := range args.Checklist {
					entries[i] = domain.ChecklistEntry{Criterion: e.Criterion, Met: e.Met, Evidence: e.Evidence}
				}
				submission, err := agent.Submit(ctx, run, entries, args.Review.input(), args.Consult.input())
				if err != nil {
					return refusal(err)
				}
				return Result{Text: "Submitted " + submittedText(submission) + "." + reviewReply(submission) + consultReply(submission) + " The engine is checking it now. Stop working; if something needs to change you will be asked in a new run."}, nil
			},
		},
		blockTool(run, agent, true),
		noteTool(run, agent),
	}
}

type blockNoter interface {
	Block(ctx context.Context, run domain.RunID, reason, conflictsWith string) (string, error)
	Note(ctx context.Context, run domain.RunID, text string) error
}

const (
	plainBlockDescription  = "Say that you cannot go on and why: a missing permission or piece of information. Use this instead of guessing. The owner is told and your run ends. For a decision, ask with owner_ask and keep working."
	namingBlockDescription = plainBlockDescription + " " +
		"Set conflicts_with to the key of another task of this goal (the list in your task) only when your task's contract contradicts that task's contract or the work it delivered: the engine then opens a war room between you and the persona who built it. Leave it out for any other block."
)

func blockTool(run domain.RunID, agent blockNoter, naming bool) Tool {
	schema, description := plainBlockSchema, plainBlockDescription
	if naming {
		schema, description = blockSchema, namingBlockDescription
	}
	return Tool{
		Name: blockName, InputSchema: jsontext.Value(schema), Description: description,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args blockArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			if !naming {
				args.ConflictsWith = ""
			}
			note, err := agent.Block(ctx, run, args.Reason, args.ConflictsWith)
			if err != nil {
				return refusal(err)
			}
			if note != "" {
				return Result{Text: "Recorded. " + note + " Stop working."}, nil
			}
			return Result{Text: "Recorded. The owner has been told. Stop working."}, nil
		},
	}
}

func noteTool(run domain.RunID, agent blockNoter) Tool {
	return Tool{
		Name: noteName, InputSchema: jsontext.Value(noteSchema),
		Description: "Leave a short progress note for the owner. It does not change the task.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args noteArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			if err := agent.Note(ctx, run, args.Text); err != nil {
				return refusal(err)
			}
			return Result{Text: "Noted."}, nil
		},
	}
}

var submitSchema = `{"type":"object","properties":{"checklist":{"type":"array","items":{"type":"object","properties":{"criterion":{"type":"string"},"met":{"type":"boolean"},"evidence":{"type":"string"}},"required":["criterion","met","evidence"]}},` + reviewProperty + `,"consult":` + consultSchema + `},"required":["checklist"]}`

const (
	blockSchema      = `{"type":"object","properties":{"reason":{"type":"string"},"conflicts_with":{"type":"string"}},"required":["reason"]}`
	plainBlockSchema = `{"type":"object","properties":{"reason":{"type":"string"}},"required":["reason"]}`
	noteSchema       = `{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`
)

func decodeArgs(raw jsontext.Value, into any) error {
	if err := json.Unmarshal(raw, into, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("the arguments are not valid: %w", err)
	}
	return nil
}

func refusal(err error) (Result, error) {
	if errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) {
		return Result{Text: err.Error(), IsError: true}, nil
	}
	return Result{}, err
}

func submittedText(s work.Submission) string {
	if len(s.Roots) == 0 {
		return "commit " + shortHash(s.Commit)
	}
	parts := make([]string, len(s.Roots))
	for i, r := range s.Roots {
		switch {
		case r.InFolder():
			parts[i] = r.Root.String() + " with its changes in place"
		case r.Changed():
			parts[i] = r.Root.String() + " at commit " + shortHash(r.Subject.Commit())
		default:
			parts[i] = r.Root.String() + " unchanged"
		}
	}
	return strings.Join(parts, ", ")
}

func shortHash(h domain.GitHash) string {
	if s := h.String(); len(s) > 12 {
		return s[:12]
	}
	return h.String()
}
