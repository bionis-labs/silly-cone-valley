package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	planProposeName = "plan_propose"
	goalReplyName   = "goal_reply"
)

var goalReplySchema = `{"type":"object","properties":{"answer":{"type":"string","maxLength":` + strconv.Itoa(domain.MaxReplyRunes) + `}},"required":["answer"]}`

var planItemSchema = `{"type":"object","properties":{` +
	`"key":{"type":"string"},"title":{"type":"string"},"objective":{"type":"string"},` +
	`"criteria":{"type":"array","minItems":1,"items":{"type":"string"}},"constraints":{"type":"array","items":{"type":"string"}},"scope":{"type":"array","items":{"type":"string"}},` +
	`"kind":{"type":"string","enum":["code","document","research"]},"role":{"type":"string","enum":` + planRoleEnum() + `},"size":{"type":"string","enum":["S","M","L"]},"depends_on":{"type":"array","items":{"type":"string"}},` + reviewProperty + `,` +
	`"consults":{"type":"array","maxItems":` + strconv.Itoa(len(domain.ConsultRoles())) + `,"items":` + consultSchema + `}},` +
	`"required":["key","title","objective","criteria","role","size","review"]}`

var planProposeSchema = `{"type":"object","properties":{"rationale":{"type":"string"},"items":{"type":"array","maxItems":30,"items":` + planItemSchema + `},` +
	`"team_needs":{"type":"array","maxItems":4,"items":{"type":"object","properties":{"role":{"type":"string"},"count":{"type":"integer","minimum":1,"maximum":16},"reason":{"type":"string","maxLength":200}},"required":["role","count","reason"]}}},"required":["items"]}`

type planArgs struct {
	Rationale string        `json:"rationale"`
	Items     []planItemArg `json:"items"`
	TeamNeeds []teamNeedArg `json:"team_needs"`
}

type teamNeedArg struct {
	Role   string `json:"role"`
	Count  int    `json:"count"`
	Reason string `json:"reason"`
}

type planItemArg struct {
	Key         string       `json:"key"`
	Title       string       `json:"title"`
	Objective   string       `json:"objective"`
	Criteria    []string     `json:"criteria"`
	Constraints []string     `json:"constraints"`
	Scope       []string     `json:"scope"`
	Kind        string       `json:"kind"`
	Role        string       `json:"role"`
	Size        string       `json:"size"`
	DependsOn   []string     `json:"depends_on"`
	Review      reviewArg    `json:"review"`
	Consults    []consultArg `json:"consults"`
}

func (a planItemArg) input() domain.PlanItemInput {
	return domain.PlanItemInput{
		Key: a.Key, Kind: a.Kind, Role: a.Role, Size: a.Size, DependsOn: a.DependsOn, Review: a.Review.input(), Consults: consultInputs(a.Consults),
		Contract: domain.ContractInput{Title: a.Title, Objective: a.Objective, Criteria: a.Criteria, Constraints: a.Constraints, Scope: a.Scope},
	}
}

func (a planArgs) input() domain.PlanInput {
	in := domain.PlanInput{Rationale: a.Rationale}
	for _, item := range a.Items {
		in.Items = append(in.Items, item.input())
	}
	for _, need := range a.TeamNeeds {
		in.TeamNeeds = append(in.TeamNeeds, domain.TeamNeedInput{Role: need.Role, Count: need.Count, Reason: need.Reason})
	}
	return in
}

func (b *Toolbox) OpenHost(_ context.Context, id domain.RunID, agent goal.Agent) (run.GatewayAccess, error) {
	if agent == nil {
		return run.GatewayAccess{}, errors.New("mcpgateway: a host toolbox needs an agent to hand the plan to")
	}
	return b.open(id, slices.Concat(hostTools(id, agent), b.asks(id, false), b.shared(id), b.kept(id), b.planningHistory(id)))
}

func hostTools(run domain.RunID, agent goal.Agent) []Tool {
	return []Tool{{
		Name: planProposeName, InputSchema: jsontext.Value(planProposeSchema),
		Description: "Propose the plan: 1 to 30 tasks. Each task has a key, title, objective, at least one acceptance criterion, an optional kind (code, document for Markdown in the repository, or research for a question answered from sources), a role that can take that kind (see the plan guidance for who takes which), size S, M or L, and depends_on keys of tasks it must wait for. Each task also has review {level: none, light or full, reason: one line of at most 1000 characters that the owner reads}, which the builder and the engine may raise and the owner may change. A code or document task may have consults [{role, ask}]: a light pass after the review by another role (not its own, the host or the reviewer; one per role) with one question of at most 4000 characters. If the floor lacks people the plan needs, add team_needs: at most 4 items of role (not host), count 1 to " + strconv.Itoa(domain.MaxPersonas) + ", the whole number of people of that role you want with those already on the floor, and a reason of at most 200 characters, a request the owner decides. " +
			"If the engine answers rejected, fix every problem it lists and call again. Once it accepts, stop: the owner decides.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args planArgs
			if err := decodeArgs(raw, &args); err != nil {
				return rejected(err.Error())
			}
			ack, err := agent.Propose(ctx, run, args.input())
			if err != nil {
				if errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) {
					return rejected(err.Error())
				}
				return Result{}, err
			}
			return textOf(map[string]any{"accepted": map[string]any{"tasks": ack.Tasks, "note": "The owner will read the plan and decide, unless the project's auto-approval holds and approves it. Stop working."}})
		},
	}, {
		Name: goalReplyName, InputSchema: jsontext.Value(goalReplySchema),
		Description: "Answer the goal instead of planning it, when the owner asked a question and the goal needs no work: answer is Markdown of at most " + strconv.Itoa(domain.MaxReplyRunes) + " characters, which the owner reads on the goal page and then closes the goal or asks for a plan. " +
			"It is refused once the owner asked for a plan after an answer, and for a goal that already had a plan. Once it accepts, stop.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args struct {
				Answer string `json:"answer"`
			}
			if err := decodeArgs(raw, &args); err != nil {
				return rejected(err.Error())
			}
			if err := agent.Reply(ctx, run, args.Answer); err != nil {
				if errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) {
					return rejected(err.Error())
				}
				return Result{}, err
			}
			return textOf(map[string]any{"accepted": map[string]any{"note": "The owner will read your answer and close the goal or ask for a plan. Stop working."}})
		},
	}}
}

func planRoleEnum() string { return roleEnum(domain.WorkingRoles()) }

func roleEnum(roles []domain.Role) string {
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, strconv.Quote(role.String()))
	}
	return "[" + strings.Join(names, ",") + "]"
}
