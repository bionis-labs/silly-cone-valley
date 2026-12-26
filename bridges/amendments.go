package bridges

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func (b *Bridges) startAmendments(team hostTeam, toolbox *mcpgateway.Toolbox, logger *slog.Logger) {
	teller := hostTeller{team: team, offer: b.Thread.Offer}
	b.Goal.AfterAmendment(func(ctx context.Context, o goal.AmendmentOutcome) {
		if _, err := teller.Tell(ctx, amendmentText(o)); err != nil {
			logger.WarnContext(ctx, "bridges: the host could not be told how a goal change was decided", "goal", o.Goal.ID, "error", err)
		}
	})
	b.Goal.AfterReadiness(func(ctx context.Context, id domain.GoalID) {
		if _, err := b.Integrate.Ready(ctx, id); err != nil {
			logger.WarnContext(ctx, "bridges: a goal could not be checked for readiness after a change", "goal", id.String(), "error", err)
		}
	})
	toolbox.WithGoalAmend(b.Goal)
}

func amendmentText(o goal.AmendmentOutcome) string {
	var out strings.Builder
	if o.Decision == goal.AmendmentRejected {
		fmt.Fprintf(&out, "%s%s (%q) was rejected", domain.AmendmentRejectedOpening, o.Goal.ID, o.Reason)
		if o.Note != "" {
			fmt.Fprintf(&out, ": %s", o.Note)
		}
		out.WriteString(".")
		return out.String()
	}
	by := "the owner"
	if o.By == domain.ApprovedByEngine {
		by = "the project's auto-approval"
	}
	fmt.Fprintf(&out, "%s%s (%q) was approved by %s.", domain.AmendmentApprovedOpening, o.Goal.ID, o.Reason, by)
	if len(o.Added) > 0 {
		fmt.Fprintf(&out, " Added: %s.", strings.Join(o.Added, ", "))
	}
	if len(o.Dropped) > 0 {
		fmt.Fprintf(&out, " Dropped: %s.", strings.Join(o.Dropped, ", "))
	}
	if o.Brief {
		out.WriteString(" The brief was updated.")
	}
	return out.String()
}
