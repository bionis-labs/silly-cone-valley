package bridges

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

type goalDecisions struct {
	goals   *goal.Service
	records *records.Service
	log     *slog.Logger
	caught  chan struct{}
	finish  func()
}

func newGoalDecisions(goals *goal.Service, store *records.Service, log *slog.Logger) goalDecisions {
	caught := make(chan struct{})
	return goalDecisions{goals: goals, records: store, log: log, caught: caught, finish: sync.OnceFunc(func() { close(caught) })}
}

var _ records.DecisionSource = goalDecisions{}

func (d goalDecisions) Approved(ctx context.Context) ([]records.DecisionInput, error) {
	approvals, err := d.goals.Approved(ctx)
	inputs := make([]records.DecisionInput, 0, len(approvals))
	for _, a := range approvals {
		inputs = append(inputs, decisionOf(a))
	}
	return inputs, err
}

func (d goalDecisions) write(ctx context.Context, a goal.Approval) error {
	view, _, err := d.records.WriteDecision(ctx, decisionOf(a))
	if err == nil && view.Uncommitted != "" {
		d.log.WarnContext(ctx, "bridges: a decision is saved but not committed yet", "decision", view.ID, "reason", view.Uncommitted, "error", view.CommitErr)
	}
	return err
}

func (d goalDecisions) catchUp() {
	d.records.StartDecisionCatchUp(d, func(written int, err error) {
		defer d.finish()
		if err != nil && !errors.Is(err, context.Canceled) {
			d.log.Warn("bridges: the decisions of some approved plans were not written, the records state says when the vault's history cannot be read, and the next start tries again", "written", written, "error", err)
		}
	})
}

func decisionOf(a goal.Approval) records.DecisionInput {
	items := make([]records.DecisionItem, 0, len(a.Goal.Plan.Items))
	for _, item := range a.Goal.Plan.Items {
		items = append(items, records.DecisionItem{
			Key: item.Key, Title: item.Title, Size: item.Size, Kind: item.Kind, Role: item.Role, Task: item.Task, DependsOn: item.DependsOnKeys,
		})
	}
	return records.DecisionInput{
		Goal: a.Goal.ID, Project: a.Goal.Project, Brief: a.Goal.Brief, Issue: a.Goal.Issue, Rationale: a.Goal.Plan.Rationale,
		Host: a.Host.String(), Items: items, ApprovedAt: a.At, Automatic: automaticNote(a),
	}
}

func automaticNote(a goal.Approval) string {
	if a.By != domain.ApprovedByEngine {
		return ""
	}
	return a.Note
}
