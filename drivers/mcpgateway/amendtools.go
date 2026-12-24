package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const (
	goalStatusName   = "goal_status"
	goalAmendName    = "goal_amend"
	goalStatusSchema = `{"type":"object","additionalProperties":false,"properties":{}}`
)

var goalAmendSchema = `{"type":"object","additionalProperties":false,"properties":{` +
	`"goal":{"type":"string","description":"The id of a running goal, from goal_status."},` +
	`"reason":{"type":"string","description":"Why the goal needs to change."},` +
	`"brief":{"type":"string","description":"A new brief for the goal. Leave out to keep the current one."},` +
	`"add":{"type":"array","maxItems":30,"items":` + planItemSchema + `},` +
	`"drop":{"type":"array","maxItems":30,"items":{"type":"string"},"description":"Keys of tasks that have not started and are no longer needed."}},` +
	`"required":["goal","reason"]}`

const (
	goalStatusDescription = "List the goals that are running or ready to ship, with each one's brief, tasks and whether a change to it is waiting. Use it to find the id of the goal you want to change."
	goalAmendText         = "Change a running goal instead of opening a new goal or an unlinked task: add tasks, drop tasks that have not started, or give the goal a new brief. " +
		"Added tasks use the same fields as a plan item and may depend on tasks already in the goal. A dropped task must not have started, and so must everything that depends on it. " +
		"Only one change can wait at a time. The change goes through the project's auto-approval rules after a short hold the owner can stop, or waits for the owner; you are told what was decided."
)

type GoalAmender interface {
	List(ctx context.Context) (goal.GoalList, error)
	ProposeAmendment(ctx context.Context, id string, in domain.AmendmentInput) (goal.GoalView, error)
}

type goalAmendArgs struct {
	Goal   string        `json:"goal"`
	Reason string        `json:"reason"`
	Brief  string        `json:"brief"`
	Add    []planItemArg `json:"add"`
	Drop   []string      `json:"drop"`
}

func (a goalAmendArgs) input() domain.AmendmentInput {
	in := domain.AmendmentInput{Reason: a.Reason, Brief: a.Brief, Drop: a.Drop}
	for _, item := range a.Add {
		in.Add = append(in.Add, item.input())
	}
	return in
}

type goalAmendSwitch interface {
	MayAmendGoals(ctx context.Context) bool
}

func goalStatusLines(list goal.GoalList) string {
	var out strings.Builder
	for _, g := range list.Goals {
		if g.State != string(domain.GoalStateRunning) && g.State != string(domain.GoalStateReadyToShip) {
			continue
		}
		fmt.Fprintf(&out, "Goal %s (%s): %s\n", g.ID, g.State, g.Issue.MarkedBrief(g.Brief))
		for _, t := range g.Tasks {
			fmt.Fprintf(&out, "  - %s: %s (%s)\n", t.Key, t.Title, t.State)
		}
		if g.Amendment != nil {
			fmt.Fprintf(&out, "  A change is waiting: %s\n", g.Amendment.Reason)
		}
	}
	if out.Len() == 0 {
		return "No goal is running or ready to ship."
	}
	return strings.TrimRight(out.String(), "\n")
}

func goalAmendTools(amender GoalAmender) []Tool {
	if amender == nil {
		return nil
	}
	return []Tool{
		{
			Name: goalStatusName, InputSchema: jsontext.Value(goalStatusSchema), Description: goalStatusDescription,
			Call: func(ctx context.Context, _ jsontext.Value) (Result, error) {
				list, err := amender.List(ctx)
				if err != nil {
					return refusal(err)
				}
				return Result{Text: goalStatusLines(list)}, nil
			},
		},
		{
			Name: goalAmendName, InputSchema: jsontext.Value(goalAmendSchema), Description: goalAmendText,
			Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
				var args goalAmendArgs
				if err := decodeArgs(raw, &args); err != nil {
					return Result{Text: err.Error(), IsError: true}, nil
				}
				view, err := amender.ProposeAmendment(ctx, args.Goal, args.input())
				if err != nil {
					return refusal(err)
				}
				if !view.Auto.HeldUntil.IsZero() {
					return Result{Text: fmt.Sprintf("The change to goal %s is on hold until %s and goes through then unless the owner stops it. You will be told what was decided.", view.ID, view.Auto.HeldUntil.Format("15:04:05"))}, nil
				}
				return Result{Text: fmt.Sprintf("The change to goal %s waits for the owner to approve it. You will be told what was decided.", view.ID)}, nil
			},
		},
	}
}

func (b *Toolbox) WithGoalAmend(amender GoalAmender) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.amender = amender
	return b
}

func (b *Toolbox) goalAmend(ctx context.Context, agent any) []Tool {
	if switched, ok := agent.(goalAmendSwitch); !ok || !switched.MayAmendGoals(ctx) {
		return nil
	}
	b.mu.Lock()
	amender := b.amender
	b.mu.Unlock()
	return goalAmendTools(amender)
}
