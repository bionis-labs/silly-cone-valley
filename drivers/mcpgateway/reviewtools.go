package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	contextName = "review_context"
	diffName    = "review_diff"
	verdictName = "review_verdict"
)

const (
	contextSchema = `{"type":"object","properties":{}}`
	diffSchema    = `{"type":"object","properties":{"path":{"type":"string"},"offset":{"type":"integer","minimum":0},"limit":{"type":"integer","minimum":1},"task":{"type":"string"}}}`
	verdictSchema = `{"type":"object","properties":{"verdict":{"type":"string","enum":["approved","changes_requested"]},"reasoning":{"type":"string"},` +
		`"categories":{"type":"array","items":{"type":"object","properties":{"category":{"type":"string"},"result":{"type":"string","enum":["pass","fail"]},` +
		`"evidence":{"type":"array","items":{"type":"object","properties":{"path":{"type":"string"},"line":{"type":"integer","minimum":1},"quote":{"type":"string"}},"required":["path","line","quote"]}}},"required":["category","result","evidence"]}},` +
		`"findings":{"type":"array","items":{"type":"object","properties":{"severity":{"type":"string","enum":["blocker","major","minor"]},"category":{"type":"string"},"path":{"type":"string"},"line":{"type":"integer","minimum":1},"text":{"type":"string"},"fix":{"type":"string"}},"required":["severity","category","path","line","text"]}}},"required":["verdict","reasoning","categories"]}`
)

func (b *Toolbox) OpenReview(_ context.Context, id domain.RunID, agent review.Agent) (run.GatewayAccess, error) {
	if agent == nil {
		return run.GatewayAccess{}, errors.New("mcpgateway: a review toolbox needs an agent to read the submission with")
	}
	return b.open(id, slices.Concat(reviewTools(id, agent), b.asks(id, false), b.kept(id)))
}

func (b *Toolbox) OpenResearchReview(ctx context.Context, id domain.RunID, agent review.ResearchAgent) (run.GatewayAccess, error) {
	if agent == nil {
		return run.GatewayAccess{}, errors.New("mcpgateway: a review toolbox needs an agent to read the submission with")
	}
	tools, err := withInputs(ctx, id, agent, slices.Concat(reviewTools(id, agent), []Tool{webFetchTool(id, agent, reviewFetchNote)}, b.asks(id, false), b.kept(id)))
	if err != nil {
		return run.GatewayAccess{}, err
	}
	return b.open(id, tools)
}

type diffArgs struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
	Task   string `json:"task"`
}

type verdictArgs struct {
	Verdict    string        `json:"verdict"`
	Reasoning  string        `json:"reasoning"`
	Categories []categoryArg `json:"categories"`
	Findings   []findingArg  `json:"findings"`
}

type categoryArg struct {
	Category string        `json:"category"`
	Result   string        `json:"result"`
	Evidence []citationArg `json:"evidence"`
}

type citationArg struct {
	Path  string `json:"path"`
	Line  int    `json:"line"`
	Quote string `json:"quote"`
}

type findingArg struct {
	Severity string `json:"severity"`
	Category string `json:"category"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Text     string `json:"text"`
	Fix      string `json:"fix"`
}

func (a verdictArgs) input() domain.VerdictInput {
	in := domain.VerdictInput{Verdict: a.Verdict, Reasoning: a.Reasoning}
	for _, c := range a.Categories {
		category := domain.CategoryInput{Category: c.Category, Result: c.Result}
		for _, e := range c.Evidence {
			category.Evidence = append(category.Evidence, domain.CitationInput{Path: e.Path, Line: e.Line, Quote: e.Quote})
		}
		in.Categories = append(in.Categories, category)
	}
	for _, f := range a.Findings {
		in.Findings = append(in.Findings, domain.FindingInput{Severity: f.Severity, Category: f.Category, Path: f.Path, Line: f.Line, Text: f.Text, Fix: f.Fix})
	}
	return in
}

type changedFile struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

type briefCriterion struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Met      bool   `json:"builder_says_met"`
	Evidence string `json:"builder_evidence"`
}

type briefSibling struct {
	Task    string   `json:"task"`
	Title   string   `json:"title"`
	State   string   `json:"state"`
	Changed []string `json:"changed_paths"`
}

type briefOverlap struct {
	Path  string   `json:"path"`
	Tasks []string `json:"also_changed_by"`
}

type spotSource struct {
	Source string `json:"source"`
	Ref    string `json:"ref"`
	Tool   string `json:"open_with"`
}

type spotClaim struct {
	Claim   string       `json:"claim"`
	Line    int          `json:"line"`
	Sources []spotSource `json:"sources"`
}

type briefResult struct {
	Task        string           `json:"task"`
	Title       string           `json:"title"`
	Objective   string           `json:"objective"`
	Criteria    []briefCriterion `json:"acceptance_criteria"`
	Constraints []string         `json:"constraints"`
	Scope       []string         `json:"scope"`
	Attempt     int              `json:"attempt"`
	Commit      string           `json:"commit"`
	Categories  []string         `json:"categories"`
	Changed     []changedFile    `json:"changed_files"`
	Goal        string           `json:"goal,omitzero"`
	Siblings    []briefSibling   `json:"other_tasks_of_the_goal"`
	Overlaps    []briefOverlap   `json:"shared_files"`
	SpotCheck   []spotClaim      `json:"spot_check,omitzero"`
	Roots       []briefRoot      `json:"roots,omitzero"`
}

type briefRoot struct {
	Root      string `json:"root"`
	Folder    string `json:"folder,omitzero"`
	Commit    string `json:"commit,omitzero"`
	Unchanged bool   `json:"unchanged,omitzero"`
}

type diffResult struct {
	Task      string `json:"task"`
	Path      string `json:"path,omitzero"`
	Text      string `json:"diff"`
	Offset    int    `json:"offset"`
	Lines     int    `json:"lines"`
	Total     int    `json:"total_lines"`
	Next      int    `json:"next_offset,omitzero"`
	More      bool   `json:"more"`
	Truncated bool   `json:"truncated"`
}

func briefOf(b review.Brief) briefResult {
	out := briefResult{
		Task: b.Task, Title: b.Title, Objective: b.Objective, Constraints: orEmpty(b.Constraints), Scope: orEmpty(b.Scope), Attempt: b.Attempt,
		Commit: b.Commit, Categories: b.Categories, Goal: b.Goal, Criteria: []briefCriterion{}, Changed: []changedFile{}, Siblings: []briefSibling{}, Overlaps: []briefOverlap{},
	}
	met := map[string]task.ChecklistView{}
	for _, c := range b.Checklist {
		met[c.Criterion] = c
	}
	for _, c := range b.Criteria {
		entry := met[c.ID]
		out.Criteria = append(out.Criteria, briefCriterion{ID: c.ID, Text: c.Text, Met: entry.Met, Evidence: entry.Evidence})
	}
	for _, f := range b.Changed {
		out.Changed = append(out.Changed, changedFile{Path: f.Path, Kind: string(f.Kind), Added: f.Added, Removed: f.Removed})
	}
	for _, s := range b.Siblings {
		out.Siblings = append(out.Siblings, briefSibling{Task: s.Task, Title: s.Title, State: s.State, Changed: orEmpty(s.Changed)})
	}
	for _, o := range b.Overlaps {
		out.Overlaps = append(out.Overlaps, briefOverlap{Path: o.Path, Tasks: o.Tasks})
	}
	for _, r := range b.Roots {
		out.Roots = append(out.Roots, briefRoot{Root: r.Root, Folder: r.Folder, Commit: r.Commit, Unchanged: r.Commit == ""})
	}
	for _, c := range b.SpotCheck {
		claim := spotClaim{Claim: c.Claim, Line: c.Line}
		for _, s := range c.Sources {
			claim.Sources = append(claim.Sources, spotSource{Source: s.Source, Ref: s.Ref, Tool: s.Tool})
		}
		out.SpotCheck = append(out.SpotCheck, claim)
	}
	return out
}

func orEmpty(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func reviewTools(run domain.RunID, agent review.Agent) []Tool {
	return []Tool{
		{
			Name: contextName, InputSchema: jsontext.Value(contextSchema),
			Description: "Read the task under review: its contract, the builder's checklist with evidence, the files it changed, the other tasks of the goal and the files shared with them, and for a research report the spot check: the claims the engine chose, each with its line and its sources. Call this first.",
			Call: func(ctx context.Context, _ jsontext.Value) (Result, error) {
				brief, err := agent.Brief(ctx, run)
				if err != nil {
					return refusal(err)
				}
				return textOf(briefOf(brief))
			},
		},
		{
			Name: diffName, InputSchema: jsontext.Value(diffSchema),
			Description: "Read the diff of the submission a page at a time. Give path for one file, offset and limit in lines, and task to read a sibling task of the same goal.",
			Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
				var args diffArgs
				if err := decodeArgs(raw, &args); err != nil {
					return Result{Text: err.Error(), IsError: true}, nil
				}
				page, err := agent.Diff(ctx, run, review.DiffQuery{Task: args.Task, Path: args.Path, Offset: args.Offset, Limit: args.Limit})
				if err != nil {
					return refusal(err)
				}
				next := 0
				if page.More {
					next = page.Offset + page.Lines
				}
				return textOf(diffResult{Task: page.Task, Path: page.Path, Text: page.Text, Offset: page.Offset, Lines: page.Lines, Total: page.Total, Next: next, More: page.More, Truncated: page.Truncated})
			},
		},
		{
			Name: verdictName, InputSchema: jsontext.Value(verdictSchema),
			Description: "Give your verdict, once. verdict is approved or changes_requested. Every category needs a result and evidence: path, line and a short quote. Findings need a path and a line. " +
				"Approve only when every acceptance criterion is truly met. If the engine rejects it, read the reason and call again with the fix.",
			Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
				var args verdictArgs
				if err := decodeArgs(raw, &args); err != nil {
					return rejected(err.Error())
				}
				ack, err := agent.Verdict(ctx, run, args.input())
				if err != nil {
					if errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) {
						return rejected(err.Error())
					}
					return Result{}, err
				}
				return textOf(map[string]any{"receipt": map[string]any{"verdict": ack.Verdict, "findings_kept": ack.Findings, "findings_dropped": ack.Dropped, "note": "The engine records it. Stop working."}})
			},
		},
	}
}

func rejected(reason string) (Result, error) {
	text, err := json.Marshal(map[string]any{"rejected": map[string]any{"reason": reason}}, json.Deterministic(true))
	if err != nil {
		return Result{}, err
	}
	return Result{Text: string(text), IsError: true}, nil
}

func textOf(v any) (Result, error) {
	text, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return Result{}, err
	}
	return Result{Text: string(text)}, nil
}
