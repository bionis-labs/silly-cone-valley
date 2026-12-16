package verify_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var everyNote = []string{
	"This task deleted 2 protected files: \"a_test.go\", \"b_test.go\".",
	"This task touched 1 file outside its scope: \"cmd/main.go\".",
}

func TestGuardNotes_ACommitWithNotesIsReviewedWithThemAndNeitherFrozenNorSentBack(t *testing.T) {
	r := newRig(t)
	r.checker.notes = everyNote
	attempts := r.task.Attempts()

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Equal(t, attempts, r.stored(t).Attempts())
	require.Zero(t, r.count(t, "task.breaker_tripped"))
	require.Zero(t, r.count(t, "task.frozen"))
	require.Zero(t, r.count(t, "task.changes_requested"))
	require.Len(t, r.reviewer.requests, 1)
	require.Equal(t, everyNote, r.reviewer.requests[0].Notes)
}

func TestGuardNotes_ACommitWithoutNotesTellsTheReviewerNone(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Empty(t, r.reviewer.requests[0].Notes)
}

func TestGuardNotes_AFailedGuardReceiptWithRuleCountsIsAPlainFailedGate(t *testing.T) {
	for name, rules := range map[string][]domain.RuleCount{
		"tests deleted": {{Rule: domain.GuardDeleted, Count: 2}},
		"no rules":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.checker.failing = "guard"
			r.checker.rules = rules

			got, err := r.svc.Verify(t.Context(), r.task.ID())

			require.NoError(t, err)
			require.Equal(t, domain.TaskStateChangesRequested, got.State())
			require.Zero(t, r.count(t, "task.breaker_tripped"))
			require.Zero(t, r.count(t, "task.frozen"))
		})
	}
}
