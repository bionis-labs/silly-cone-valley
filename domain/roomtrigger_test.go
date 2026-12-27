package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func commitOf(letter string) string { return strings.Repeat(letter, 40) }

func reviewReceipt(t *testing.T, commit string, categories ...string) domain.Receipt {
	t.Helper()
	input := domain.VerdictInput{Verdict: "approved", Categories: passingCategories()}
	if len(categories) > 0 {
		input = domain.VerdictInput{Verdict: "changes_requested"}
		for _, category := range categories {
			input.Findings = append(input.Findings, domain.FindingInput{Severity: "major", Category: category, Path: "a.go", Line: 3, Text: "Missing.", Fix: "Add it."})
		}
	}
	review, err := domain.ParseVerdict(input, reviewCategories)
	require.NoError(t, err)
	gate, err := domain.ParseGateID("review")
	require.NoError(t, err)
	subject, err := domain.ParseSubject(commit, treeB)
	require.NoError(t, err)
	receipt, err := domain.NewReviewReceipt(taskID(t), gate, subject, review, at, at.Add(time.Second))
	require.NoError(t, err)
	return receipt
}

func gateFailure(t *testing.T, commit string) domain.Receipt {
	t.Helper()
	gate, err := domain.ParseGateID("build")
	require.NoError(t, err)
	subject, err := domain.ParseSubject(commit, treeB)
	require.NoError(t, err)
	receipt, err := domain.NewReceipt(taskID(t), gate, subject, domain.VerdictFail, nil, at, at.Add(time.Second))
	require.NoError(t, err)
	return receipt
}

func TestReviewPingPong(t *testing.T) {
	cases := []struct {
		name     string
		receipts []domain.Receipt
		want     []string
	}{
		{"two reviews sharing tests fire", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), reviewReceipt(t, commitOf("b"), "tests")}, []string{"tests"}},
		{"every shared category is named, in the newest review's order",
			[]domain.Receipt{reviewReceipt(t, commitOf("a"), "tests", "scope", "correctness"), reviewReceipt(t, commitOf("b"), "correctness", "tests", "conflicts")}, []string{"correctness", "tests"}},
		{"a category listed twice is named once", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), reviewReceipt(t, commitOf("b"), "tests", "tests")}, []string{"tests"}},
		{"disjoint categories do not fire", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), reviewReceipt(t, commitOf("b"), "scope")}, nil},
		{"an approval between breaks the streak", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), reviewReceipt(t, commitOf("b")), reviewReceipt(t, commitOf("c"), "tests")}, nil},
		{"an approval as the newest review does not fire", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), reviewReceipt(t, commitOf("b"))}, nil},
		{"the same commit reviewed twice does not fire", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), reviewReceipt(t, commitOf("a"), "tests")}, nil},
		{"a single review does not fire", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests")}, nil},
		{"no receipt does not fire", nil, nil},
		{"a gate failure between does not break the streak",
			[]domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), gateFailure(t, commitOf("b")), reviewReceipt(t, commitOf("c"), "tests")}, []string{"tests"}},
		{"plain receipts alone do not fire", []domain.Receipt{gateFailure(t, commitOf("a")), gateFailure(t, commitOf("b"))}, nil},
		{"only the newest two reviews count", []domain.Receipt{reviewReceipt(t, commitOf("a"), "tests"), reviewReceipt(t, commitOf("b"), "scope"), reviewReceipt(t, commitOf("c"), "tests")}, nil},
	}
	for _, c := range cases {
		require.Equal(t, c.want, domain.ReviewPingPong(c.receipts), c.name)
	}
}

func mergeFailed(conflicts ...string) domain.Event {
	return domain.TaskMergeFailed{TaskScope: domain.TaskScope{TaskID: taskUID}, Report: "report", Conflicts: conflicts, Base: commitOf("a"), At: at}
}

func TestConflictStreak(t *testing.T) {
	started := domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: taskUID}, Attempt: 2, At: at}
	verified := domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: taskUID}, Commit: commitOf("a"), At: at}
	merged := domain.TaskMerged{TaskScope: domain.TaskScope{TaskID: taskUID}, Commit: commitOf("a"), At: at}
	cases := []struct {
		name    string
		history []domain.Event
		pending []string
		fires   bool
	}{
		{"two conflicted merges fire", []domain.Event{mergeFailed("a.go"), started, verified}, []string{"a.go"}, true},
		{"one shared path counts", []domain.Event{mergeFailed("a.go", "b.go")}, []string{"b.go", "c.go"}, true},
		{"a conflict in other files is a new disagreement", []domain.Event{mergeFailed("a.go")}, []string{"b.go", "c.go"}, false},
		{"a single conflicted merge does not fire", []domain.Event{started}, []string{"a.go"}, false},
		{"a check failure between breaks the streak", []domain.Event{mergeFailed("a.go"), mergeFailed()}, []string{"a.go"}, false},
		{"a moved branch about to be written is not a conflict", []domain.Event{mergeFailed("a.go")}, nil, false},
		{"old events without conflicts do not fire", []domain.Event{mergeFailed(), mergeFailed()}, []string{"a.go"}, false},
		{"a merge between ends the streak", []domain.Event{mergeFailed("a.go"), merged}, []string{"a.go"}, false},
		{"three in a row still fire", []domain.Event{mergeFailed("a.go"), mergeFailed("a.go")}, []string{"a.go"}, true},
		{"a failure before the break does not count", []domain.Event{mergeFailed("a.go"), mergeFailed(), mergeFailed("a.go")}, []string{"a.go"}, true},
		{"no history does not fire", nil, []string{"a.go"}, false},
	}
	for _, c := range cases {
		require.Equal(t, c.fires, domain.ConflictStreak(c.history, c.pending), c.name)
	}
}

func TestMergeFailedOn_RecordsTheConflictingPathsAndMergeFailedRecordsNone(t *testing.T) {
	verified := goalTaskIn(t, domain.TaskStateVerified)

	_, events, err := verified.MergeFailedOn("", "conflict in a.go", []string{"a.go", "b/c.go"}, hash(t, commitC), at)
	require.NoError(t, err)
	require.Equal(t, []string{"a.go", "b/c.go"}, events[0].(domain.TaskMergeFailed).Conflicts)

	_, events, err = verified.MergeFailed("the branch moved", hash(t, commitC), at)
	require.NoError(t, err)
	require.Empty(t, events[0].(domain.TaskMergeFailed).Conflicts)

	for name, paths := range map[string][]string{
		"an empty path": {""},
		"too long":      {strings.Repeat("x", 2001)},
		"too many":      make([]string, 201),
	} {
		if name == "too many" {
			for i := range paths {
				paths[i] = "a.go"
			}
		}
		_, _, err = verified.MergeFailedOn("", "c", paths, hash(t, commitC), at)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}
