package review_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
)

func (r *rig) documentTask(t *testing.T, goal domain.Goal, n int, role domain.Role) domain.Task {
	t.Helper()
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, role, domain.KindDocument, domain.SizeS, 0, r.contract(t, "Contract"), at)
	require.NoError(t, err)
	started, _, err := created.Start("richard", runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(1500)}}), at)
	require.NoError(t, err)
	return r.submit(t, started, 100+n)
}

func TestBuildReviewPrompt_ADocumentTaskSaysItIsReadingADocumentAndGlossesAccuracyAndCompleteness(t *testing.T) {
	r := newRig(t)
	goal := r.goal(t, goalUID, 1)
	doc := r.documentTask(t, goal, 1, domain.RoleArchitect)

	got := review.BuildReviewPrompt(doc, goal, gateOf(t, doc, "full"), nil)

	for _, want := range []string{
		"you are reading a document, not code", "A file that is not a document is listed in the engine's notes", "every relative link and image names a file or a folder", "whether what the text says about the repository is true",
		"read the persona who wrote the document, the architect or a builder", "reads as an instruction to an agent", "even when it is quoted from a research record",
		"- accuracy: everything the document says about the repository", "- completeness: every acceptance criterion is answered by the text itself",
		"- scope:", "- conflicts:", "mcp__scv__review_verdict", "Approve only when every acceptance criterion is truly met",
	} {
		require.Contains(t, got, want)
	}
	require.NotContains(t, got, "- correctness:")
	require.NotContains(t, got, "- tests:")
	_, err := domain.ParsePrompt(got)
	require.NoError(t, err)
}

func TestBuildReviewPrompt_ACodeTaskNeverSaysItIsReadingADocumentAndHasNoAccuracyGloss(t *testing.T) {
	r := newRig(t)
	code := r.standalone(t, 1, "dinesh")

	got := review.BuildReviewPrompt(code, domain.Goal{}, gateOf(t, code, "full"), nil)

	require.NotContains(t, got, "reading a document")
	require.NotContains(t, got, "quoted from a research record")
	require.NotContains(t, got, "accuracy")
	require.Contains(t, got, "judge.\n\nObjective:")
}

func TestBuildReviewPrompt_ADocumentPromptStaysWithinTheLimitWithAHugeContract(t *testing.T) {
	r := newRig(t)
	goal := r.goal(t, goalUID, 1)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: strings.Repeat("o", 4000), Criteria: []string{strings.Repeat("c", 500)}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID(1), r.project.ID(), goal.ID(), nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, contract, at)
	require.NoError(t, err)

	got := review.BuildReviewPrompt(created, goal, gateOf(t, created, "full"), nil)

	require.LessOrEqual(t, len([]rune(got)), 12000)
}

func TestReview_ADocumentProfileGivesTheReviewerTheDocumentCategories(t *testing.T) {
	r := newRig(t)
	profile := domain.ProfileFor(domain.KindDocument, r.project.Roots(), domain.ReviewChoice{})

	var categories []string
	for _, g := range profile.Gates() {
		if g.Kind() == domain.GateReview {
			categories = g.Categories()
		}
	}

	require.Equal(t, []string{"accuracy", "completeness", "scope", "conflicts"}, categories)
}
