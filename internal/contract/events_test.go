package contract_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

func TestSampleWorkEvents_CoverEveryWorkAndGoalEventName(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range contract.SampleWorkEvents(t) {
		seen[e.EventName()] = true
	}

	require.ElementsMatch(t, []string{
		"goal.submitted", "goal.plan_proposed", "goal.plan_failed", "goal.plan_sent_back", "goal.approved", "goal.ready", "goal.shipped", "goal.delivered", "goal.cancelled",
		"task.goal_created", "task.merged", "task.merge_failed", "task.review_waiting", "task.check_stalled", "goal.replanning", "goal.root_added", "goal.replied", "task.published", "goal.published",
		"project.added", "task.created", "task.edited", "task.ready", "task.started", "task.submitted", "task.blocked", "task.noted", "task.released",
		"task.changes_requested", "task.verified", "task.sent_back", "task.review_set", "task.landed", "task.delivered", "task.frozen", "task.unfrozen", "task.deferred", "task.undeferred",
		"task.cancelled", "receipt.recorded", "task.page_fetched", "task.review_page_fetched", "task.breaker_tripped", "firstrun.closed",
		"project.auto_approval_set", "project.root_added", "project.root_changed", "project.root_removed", "goal.auto_approval_held", "goal.auto_approval_stopped",
		"goal.amendment_proposed", "goal.amendment_rejected", "goal.amended",
		"room.opened", "room.said", "room.turn_failed", "room.decided", "room.escalated", "room.closed",
	}, slices.Collect(maps.Keys(seen)))
}

func TestSampleGoalEvents_CoverEveryGoalEventName(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range contract.SampleGoalEvents(t) {
		seen[e.EventName()] = true
	}

	require.ElementsMatch(t, []string{
		"goal.submitted", "goal.plan_proposed", "goal.plan_failed", "goal.plan_sent_back", "goal.approved", "goal.ready", "goal.shipped", "goal.delivered", "goal.cancelled",
		"task.goal_created", "task.merged", "task.merge_failed", "task.review_waiting", "task.check_stalled", "goal.replanning", "goal.root_added", "goal.replied", "task.published", "goal.published",
	}, slices.Collect(maps.Keys(seen)))
}
