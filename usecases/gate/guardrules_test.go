package gate_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRun_TheGuardPassesWithTheCountsOfEveryRuleAndOneNoteForTheReviewerPerKind(t *testing.T) {
	r := newRig(t)
	for i := range 9 {
		r.tree.changes = append(r.tree.changes, domain.FileChange{Path: "other/f" + string(rune('a'+i)) + ".go", Kind: domain.ChangeAdded, LinesAdded: 1})
	}
	r.tree.changes = append(r.tree.changes,
		domain.FileChange{Path: "a_test.go", Kind: domain.ChangeDeleted, LinesBefore: 9, LinesGone: 9},
		domain.FileChange{Path: "b_test.go", Kind: domain.ChangeAdded, LinesAdded: 9},
	)

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass"}, gateIDs(got))
	evidence := got[0].Evidence()[0]
	require.Equal(t, "11 files changed, with notes for the reviewer", evidence.Summary)
	require.Equal(t, []domain.RuleCount{
		{Rule: domain.GuardDeleted, Count: 1},
		{Rule: domain.GuardReplaced, Count: 1},
		{Rule: domain.GuardOutsideScope, Count: 11},
	}, evidence.Rules)
	require.Equal(t, []string{
		"This task deleted 1 protected file: \"a_test.go\".",
		"This task touched 11 files outside its scope: \"other/fa.go\", \"other/fb.go\", \"other/fc.go\" and 8 more.",
	}, evidence.Notes)
}

func TestRun_ACleanDiffPassesTheGuardWithNoNotes(t *testing.T) {
	r := newRig(t)
	r.tree.changes = []domain.FileChange{{Path: "internal/api/limit.go", Kind: domain.ChangeModified, LinesBefore: 10, LinesAdded: 3}}

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, domain.VerdictPass, got[0].Verdict())
	require.Equal(t, "1 file changed, no violations", got[0].Evidence()[0].Summary)
	require.Empty(t, got[0].Evidence()[0].Notes)
}
