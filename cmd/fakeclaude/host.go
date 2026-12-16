package main

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"slices"
	"strings"
)

const hostMarker = "[scv-host]"

const (
	planTool       = "plan_propose"
	planToolPrefix = "mcp__scv__"
)

type fakeItem struct {
	Key        string        `json:"key"`
	Title      string        `json:"title"`
	Objective  string        `json:"objective"`
	Criteria   []string      `json:"criteria"`
	Constraint []string      `json:"constraints,omitzero"`
	Scope      []string      `json:"scope,omitzero"`
	Kind       string        `json:"kind,omitzero"`
	Role       string        `json:"role"`
	Size       string        `json:"size"`
	DependsOn  []string      `json:"depends_on"`
	Review     fakeReview    `json:"review,omitzero"`
	Consults   []fakeConsult `json:"consults,omitzero"`
}

type fakeReview struct {
	Level  string `json:"level"`
	Reason string `json:"reason"`
}

var wholeReview = fakeReview{Level: "full", Reason: "The fake host reviews every task in full."}

type fakePlan struct {
	Rationale string     `json:"rationale"`
	Items     []fakeItem `json:"items"`
}

func builderItem(key, title, file, size string, deps ...string) fakeItem {
	return fakeItem{
		Key: key, Title: title, Objective: "Commit " + file + " to the repository.", Criteria: []string{file + " exists in the repository"},
		Role: "builder", Size: size, DependsOn: append([]string{}, deps...),
	}
}

var validPlan = fakePlan{
	Rationale: "Three modules are independent, the wiring needs two of them, and the docs describe the wiring.",
	Items: []fakeItem{
		builderItem("alpha", "Build the alpha module", "alpha.txt", "S"),
		builderItem("beta", "Build the beta module", "beta.txt", "M"),
		builderItem("gamma", "Build the gamma module", "gamma.txt", "S"),
		builderItem("delta", "Wire alpha and beta together", "delta.txt", "M", "alpha", "beta"),
		builderItem("docs", "Document the modules", "docs.txt", "S", "delta"),
	},
}

var documentsPlan = fakePlan{
	Rationale: "The contract comes first, then the limiter that implements it.",
	Items: []fakeItem{
		{
			Key: "contract", Title: "Write the limiter contract", Objective: "Commit docs/contract.md to the repository.", Criteria: []string{"docs/contract.md exists in the repository"},
			Scope: []string{"docs/**"}, Kind: "document", Role: "architect", Size: "S", DependsOn: []string{},
		},
		builderItem("limiter", "Build the limiter", "limiter.txt", "S", "contract"),
	},
}

func roleItem(key, title, kind, role, file string, scope ...string) fakeItem {
	return fakeItem{
		Key: key, Title: title, Objective: "Commit " + file + " to the repository.", Criteria: []string{file + " exists in the repository"},
		Scope: scope, Kind: kind, Role: role, Size: "S", DependsOn: []string{},
	}
}

var rolesPlan = fakePlan{
	Rationale: "A requirements document, a test suite and a pipeline are independent of each other.",
	Items: []fakeItem{
		roleItem("prd", "Write the requirements", "document", "pm", "docs/prd.md", "docs/**"),
		roleItem("suite", "Write the test suite", "code", "qa", "suite.txt"),
		roleItem("pipeline", "Write the pipeline", "code", "devops", "pipeline.txt"),
	},
}

func researchItem(key, title, question string, deps ...string) fakeItem {
	return fakeItem{
		Key: key, Title: title, Objective: question, Criteria: []string{"names the trade-off between the candidates"},
		Kind: "research", Role: "researcher", Size: "S", DependsOn: append([]string{}, deps...),
	}
}

var researchPlan = fakePlan{
	Rationale: "The survey comes first, then the limiter that implements the answer.",
	Items: []fakeItem{
		researchItem("survey", "Survey rate-limiting algorithms", "Which rate-limiting algorithm should the public API use?"),
		builderItem("limiter", "Build the limiter", "limiter.txt", "S", "survey"),
	},
}

var researchOnlyPlan = fakePlan{
	Rationale: "Two questions, asked one after the other of the same researcher.",
	Items: []fakeItem{
		researchItem("libraries", "Compare Go rate-limiting libraries", "Which Go rate-limiting library fits a public API?"),
		researchItem("limits", "Survey the limits of the algorithms", "What limits does each rate-limiting algorithm have?"),
	},
}

func cyclicPlan() fakePlan {
	plan := validPlan
	plan.Items = append([]fakeItem{}, validPlan.Items...)
	plan.Items[0].DependsOn = []string{"beta"}
	plan.Items[1].DependsOn = []string{"alpha"}
	return plan
}

func emptyCriteriaPlan() fakePlan {
	plan := validPlan
	plan.Items = append([]fakeItem{}, validPlan.Items...)
	plan.Items[2].Criteria = nil
	return plan
}

func (f *fake) callPlanTool(plan fakePlan) (toolReply, error) {
	plan.Items = slices.Clone(plan.Items)
	for i := range plan.Items {
		plan.Items[i].Review = cmp.Or(plan.Items[i].Review, wholeReview)
	}
	arguments, err := json.Marshal(plan)
	if err != nil {
		return toolReply{}, err
	}
	toolUse := fmt.Sprintf("toolu_host_%d", f.requests+1)
	f.ask(map[string]any{
		"subtype": "hook_callback", "callback_id": "policy", "tool_use_id": toolUse,
		"input": map[string]any{"hook_event_name": "PreToolUse", "tool_name": planToolPrefix + planTool, "tool_input": jsontext.Value(arguments)},
	})
	return gatewayReply(planTool, string(arguments))
}

func (f *fake) proposeOnce(plan fakePlan) (accepted bool, stop bool) {
	reply, err := f.callPlanTool(plan)
	switch {
	case err != nil:
		f.text("plan_propose failed: " + err.Error())
		return false, true
	case reply.isError:
		f.text("plan_propose rejected: " + reply.text)
		return false, strings.Contains(reply.text, "no tries left")
	}
	f.text("plan_propose accepted: " + reply.text)
	return true, true
}

func (f *fake) hostPlanTurn() {
	f.init()
	f.proposeOnce(validPlan)
	f.result("planned", false, "completed")
}

const (
	questionMarker = "[question]"
	planAskedLine  = "The owner read your answer and wants a plan."
	fakeAnswer     = "The limiter reads its threshold from `LIMIT_RPS`, and **no code needs to change** to answer this.\n\n| Setting | Where |\n| --- | --- |\n| `LIMIT_RPS` | `internal/limit/config.go` |\n\nSee https://pkg.go.dev/golang.org/x/time/rate for the algorithm."
)

func (f *fake) hostAnswerOrPlanTurn(text string) {
	if !strings.Contains(text, questionMarker) || strings.Contains(text, planAskedLine) {
		f.hostPlanTurn()
		return
	}
	f.init()
	arguments, err := json.Marshal(map[string]string{"answer": fakeAnswer})
	if err != nil {
		f.text("goal_reply could not be written: " + err.Error())
		f.result("answered", true, "error")
		return
	}
	f.ask(map[string]any{
		"subtype": "hook_callback", "callback_id": "policy", "tool_use_id": fmt.Sprintf("toolu_host_%d", f.requests+1),
		"input": map[string]any{"hook_event_name": "PreToolUse", "tool_name": planToolPrefix + "goal_reply", "tool_input": jsontext.Value(arguments)},
	})
	reply, err := gatewayReply("goal_reply", string(arguments))
	switch {
	case err != nil:
		f.text("goal_reply failed: " + err.Error())
	case reply.isError:
		f.text("goal_reply rejected: " + reply.text)
	default:
		f.text("goal_reply accepted: " + reply.text)
	}
	f.result("answered", false, "completed")
}

func (f *fake) hostBadThenOkTurn() {
	f.init()
	if _, stop := f.proposeOnce(cyclicPlan()); !stop {
		f.proposeOnce(validPlan)
	}
	f.result("planned", false, "completed")
}

func (f *fake) hostBadTurn() {
	f.init()
	for range 5 {
		if _, stop := f.proposeOnce(emptyCriteriaPlan()); stop {
			break
		}
	}
	f.result("gave up", false, "completed")
}

func (f *fake) hostSilentTurn() {
	f.init()
	f.text("I read the goal and have nothing to propose.")
	f.result("silent", false, "completed")
}

func (f *fake) hostArgsTurn() {
	f.init()
	raw, _ := json.Marshal(os.Args[1:])
	f.text(string(raw))
	f.result("args", false, "completed")
}

func (f *fake) hostAbuseTurn() {
	f.init()
	for _, tool := range []string{"work_submit", "work_block", "work_note", "review_context", "review_diff", "review_verdict"} {
		reply, err := gatewayReply(tool, `{"text":"x","reason":"x","checklist":[]}`)
		if err != nil {
			f.text(tool + " failed: " + err.Error())
			continue
		}
		f.text(tool + " answered: " + reply.text)
	}
	f.result("abused", false, "completed")
}

func (f *fake) hostSleepTurn() {
	f.init()
	for range f.in {
	}
}
