package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	ownerAskName      = "owner_ask"
	ownerProposeName  = "owner_propose"
	ownerWithdrawName = "owner_ask_withdraw"

	ownerAskSchema = `{"type":"object","properties":{` + askProperties + `},"required":["questions"]}`
	askProperties  = `"questions":{"type":"array","minItems":1,"maxItems":4,"items":{"type":"object","properties":{` +
		`"header":{"type":"string","maxLength":24},"question":{"type":"string","maxLength":500},` +
		`"options":{"type":"array","minItems":2,"maxItems":5,"items":{"type":"object","properties":{"label":{"type":"string","maxLength":80},"description":{"type":"string","maxLength":300},"preview":{"type":"string","maxLength":4000}},"required":["label","description"]}},` +
		`"recommended":{"type":"array","minItems":1,"items":{"type":"string"}},"multi_select":{"type":"boolean"}},"required":["header","question","options","recommended"]}},` +
		`"why":{"type":"string","maxLength":1000},"blocking":{"type":"boolean"},"decide_by_minutes":{"type":"integer","minimum":5,"maximum":10080}`
	ownerProposeSchema = `{"type":"object","properties":{"title":{"type":"string","maxLength":120},"plan":{"type":"string","maxLength":20000},` +
		`"why":{"type":"string","maxLength":1000},"blocking":{"type":"boolean"},"decide_by_minutes":{"type":"integer","minimum":5,"maximum":10080}},"required":["title","plan"]}`
	ownerWithdrawSchema = `{"type":"object","properties":{"ask_id":{"type":"string"},"reason":{"type":"string"}},"required":["ask_id"]}`

	ownerAskDescription = "Ask the owner a question. Give one to four questions, each with two to five options that carry a one-line description, and mark the option you recommend in recommended (one label, or more for a multi_select question). " +
		"Do not add an Other option: the owner always has a field for an answer of their own. Say in why what the answer decides and what you do meanwhile. " +
		"The call returns at once; the answer comes later as a message that starts with \"Answer to question <id>\". " +
		"Set blocking only when nothing useful can be done without the answer, and then end your turn. decide_by_minutes says by when you need it; past it, go on with your recommendation and say so."
	ownerProposeDescription = "Propose a plan to the owner before a large or hard-to-undo piece of work: a title on one line and the plan in Markdown. " +
		"The call returns at once; the answer comes later as a message that starts with \"Answer to plan <id>\": approved, or sent back with a note. " +
		"Meanwhile go on with the parts the owner is unlikely to change. Set blocking only when nothing useful can be done before the owner decides, and then end your turn."
	ownerWithdrawDescription = "Take back a question or plan you put to the owner or a colleague that no longer matters, by its id, with a short reason. Nobody sees it any more."

	colleagueAnswerSchema = `{"type":"object","properties":{"ask_id":{"type":"string"},` +
		`"answers":{"type":"array","minItems":1,"maxItems":4,"items":{"type":"object","properties":{"picked":{"type":"array","items":{"type":"string"}},"other":{"type":"string","maxLength":10000}}}},` +
		`"note":{"type":"string","maxLength":10000}},"required":["ask_id","answers"]}`

	colleagueAskDescription = "Ask another role a question, the same way as owner_ask, with role naming who should answer: a PM, a UX designer, the host, any role but your own. " +
		"The engine hands it to a persona of that role who is free, or waits for one; the owner sees it too and may answer it instead, and with nobody of that role on the floor it waits for the owner to hire one. " +
		"Put the context in the question: name files by their path in your folder, the colleague reads them. One open question per role: put every question for a role in one call. " +
		"What each role is good for is in your instructions. " +
		"The answer comes later as a message that starts with \"Answer to question <id>\"."
	colleagueAnswerDescription = "Answer a question a colleague put to you, by its ask_id: one answer per question, in order, each picking option labels in picked or writing your own in other, and an optional note. " +
		"Answer from what you know and can read; a question is not a task. The colleague gets your answer as a message."
)

var colleagueAskSchema = `{"type":"object","properties":{` + askProperties + `,"role":{"type":"string","enum":` + roleEnum(domain.Roles()) + `}},"required":["questions","role"]}`

type Asker interface {
	Ask(ctx context.Context, run domain.RunID, in domain.AskInput) (string, error)
	Withdraw(ctx context.Context, run domain.RunID, id, reason string) (string, error)
	AnswerAs(ctx context.Context, run domain.RunID, id string, answer domain.AskAnswer) (string, error)
}

type askOptionArg struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Preview     string `json:"preview"`
}

type askItemArg struct {
	Header      string         `json:"header"`
	Question    string         `json:"question"`
	Options     []askOptionArg `json:"options"`
	Recommended []string       `json:"recommended"`
	MultiSelect bool           `json:"multi_select"`
}

type ownerAskArgs struct {
	Questions       []askItemArg `json:"questions"`
	Why             string       `json:"why"`
	Blocking        bool         `json:"blocking"`
	DecideByMinutes int          `json:"decide_by_minutes"`
}

func (a ownerAskArgs) input(to domain.Role) domain.AskInput {
	in := domain.AskInput{Kind: domain.AskQuestion, Why: a.Why, Blocking: a.Blocking, DecideByMinutes: a.DecideByMinutes, To: to}
	for _, q := range a.Questions {
		item := domain.AskItem{Header: q.Header, Question: q.Question, Recommended: q.Recommended, MultiSelect: q.MultiSelect}
		for _, o := range q.Options {
			item.Options = append(item.Options, domain.AskOption(o))
		}
		in.Body.Items = append(in.Body.Items, item)
	}
	return in
}

type colleagueAskArgs struct {
	ownerAskArgs
	Role string `json:"role"`
}

type colleaguePickArg struct {
	Picked []string `json:"picked"`
	Other  string   `json:"other"`
}

type colleagueAnswerArgs struct {
	AskID   string             `json:"ask_id"`
	Answers []colleaguePickArg `json:"answers"`
	Note    string             `json:"note"`
}

func (a colleagueAnswerArgs) answer() domain.AskAnswer {
	answer := domain.AskAnswer{Note: a.Note}
	for _, p := range a.Answers {
		answer.Picks = append(answer.Picks, domain.AskPick(p))
	}
	return answer
}

type ownerProposeArgs struct {
	Title           string `json:"title"`
	Plan            string `json:"plan"`
	Why             string `json:"why"`
	Blocking        bool   `json:"blocking"`
	DecideByMinutes int    `json:"decide_by_minutes"`
}

type ownerWithdrawArgs struct {
	AskID  string `json:"ask_id"`
	Reason string `json:"reason"`
}

func askTools(run domain.RunID, asker Asker, requester Requester, propose bool) []Tool {
	if asker == nil {
		return nil
	}
	ask := func(ctx context.Context, in domain.AskInput) (Result, error) {
		text, err := asker.Ask(ctx, run, in)
		if err != nil {
			return refusal(err)
		}
		return Result{Text: text}, nil
	}
	tools := []Tool{{
		Name: ownerAskName, InputSchema: jsontext.Value(ownerAskSchema), Description: ownerAskDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args ownerAskArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			return ask(ctx, args.input(""))
		},
	}, {
		Name: domain.ColleagueAskTool, InputSchema: jsontext.Value(colleagueAskSchema), Description: colleagueAskDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args colleagueAskArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			role, err := domain.ParseRole(args.Role)
			if err != nil {
				return refusal(err)
			}
			return ask(ctx, args.input(role))
		},
	}, {
		Name: domain.ColleagueAnswerTool, InputSchema: jsontext.Value(colleagueAnswerSchema), Description: colleagueAnswerDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args colleagueAnswerArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			text, err := asker.AnswerAs(ctx, run, args.AskID, args.answer())
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}}
	if propose && requester != nil {
		tools = append(tools, workRequestTool(run, requester))
	}
	if propose {
		tools = append(tools, Tool{
			Name: ownerProposeName, InputSchema: jsontext.Value(ownerProposeSchema), Description: ownerProposeDescription,
			Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
				var args ownerProposeArgs
				if err := decodeArgs(raw, &args); err != nil {
					return Result{Text: err.Error(), IsError: true}, nil
				}
				return ask(ctx, domain.AskInput{Kind: domain.AskPlan, Body: domain.AskBody{Title: args.Title, Plan: args.Plan}, Why: args.Why, Blocking: args.Blocking, DecideByMinutes: args.DecideByMinutes})
			},
		})
	}
	return append(tools, Tool{
		Name: ownerWithdrawName, InputSchema: jsontext.Value(ownerWithdrawSchema), Description: ownerWithdrawDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args ownerWithdrawArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			text, err := asker.Withdraw(ctx, run, args.AskID, args.Reason)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	})
}

func (b *Toolbox) WithAsks(asker Asker) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asker = asker
	return b
}

func (b *Toolbox) WithRequests(requester Requester) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.requester = requester
	return b
}

func (b *Toolbox) asks(run domain.RunID, propose bool) []Tool {
	b.mu.Lock()
	asker, requester := b.asker, b.requester
	b.mu.Unlock()
	return askTools(run, asker, requester, propose)
}

const workRequestDescription = "Ask the host to get work done by another role, such as a design pass by a UX designer or a PM's answer written up as a document. " +
	"Say what you want done in what, why it matters in why, and the role that should do it in role if you know it. The host and the owner decide; the owner sees your request as a card with your name on it and you get a message when they have decided. " +
	"For a question you only need answered, use colleague_ask instead. At most ten requests of yours wait at a time."

var workRequestSchema = `{"type":"object","properties":{"what":{"type":"string","maxLength":4000},"why":{"type":"string","maxLength":2000},"role":{"type":"string","enum":` +
	roleEnum(slices.DeleteFunc(slices.Clone(domain.Roles()), func(r domain.Role) bool { return r == domain.RoleHost })) + `}},"required":["what"]}`

type Requester interface {
	Request(ctx context.Context, run domain.RunID, what, why, role string) (string, error)
}

type workRequestArgs struct {
	What string `json:"what"`
	Why  string `json:"why"`
	Role string `json:"role"`
}

func workRequestTool(run domain.RunID, requester Requester) Tool {
	return Tool{
		Name: domain.WorkRequestTool, InputSchema: jsontext.Value(workRequestSchema), Description: workRequestDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args workRequestArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			text, err := requester.Request(ctx, run, args.What, args.Why, args.Role)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}
}
