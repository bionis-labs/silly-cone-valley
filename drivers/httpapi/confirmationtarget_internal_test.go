package httpapi

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestConfirmationTarget_APushNamesItsGoalAnApprovalItsTaskAndNothingElseNamesAnything(t *testing.T) {
	for name, tc := range map[string]struct {
		command, payload string
		goal, task       string
	}{
		"push":             {"goal.ship", `{"goal_id":"g1","stage":"pushed"}`, "g1", ""},
		"task approval":    {"task.approve", `{"task_id":"t1"}`, "", "t1"},
		"another command":  {"approval.decide", `{"approval_id":"a1","decision":"allow"}`, "", ""},
		"unreadable":       {"goal.ship", `{"goal_id":`, "", ""},
		"unknown field":    {"task.approve", `{"task_id":"t1","other":1}`, "", ""},
		"an empty payload": {"goal.ship", ``, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dto := toConfirmationDTO(domain.Confirmation{Command: tc.command, Payload: tc.payload})

			require.Equal(t, tc.goal, dto.GoalID)
			require.Equal(t, tc.task, dto.TaskID)
		})
	}
}
