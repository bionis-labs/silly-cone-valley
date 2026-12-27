package work_test

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func kindTask(t *testing.T, kind domain.TaskKind, role domain.Role, in domain.ContractInput) (domain.Task, domain.Project) {
	t.Helper()
	r := newRig(t)
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	id, _ := domain.ParseTaskID(taskUID)
	contract, err := domain.ParseContract(in)
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.project.ID(), goalID, nil, role, kind, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	return created, r.project
}

var contractFor = domain.ContractInput{Title: "Rate limit contract", Objective: "Describe the limit", Criteria: []string{"names the header", "names the status"}, Scope: []string{"docs/**"}}

func TestBuildPrompt_ACodeTaskHasAPinnedPrompt(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "Rate limit", Objective: "429 over the limit", Criteria: []string{"one", "two"}, Constraints: []string{"keep it small"}, Scope: []string{"internal/**"}})

	got := work.BuildPrompt(task, project, nil, nil)

	require.Equal(t, "eeec160413ecdfe7377f1f2c0b014ad633ed62f229a316803510aa5d1f51f52a", fmt.Sprintf("%x", sha256.Sum256([]byte(got))))
}

func TestBuildPrompt_AGoalCodeTaskNamesTheBuilderAndNoDocumentRules(t *testing.T) {
	code, project := kindTask(t, domain.KindCode, domain.RoleBuilder, contractFor)

	got := work.BuildPrompt(code, project, nil, nil)

	require.Contains(t, got, "you are a builder and you work alone")
	require.NotContains(t, got, "This task is a document")
}

func TestBuildPrompt_ADocumentTaskSaysItIsADocumentWhatCountsAsOneAndWhatTheEngineChecks(t *testing.T) {
	task, project := kindTask(t, domain.KindDocument, domain.RoleArchitect, contractFor)

	got := work.BuildPrompt(task, project, nil, nil)

	for _, want := range []string{
		"you are an architect and you work alone", "This task is a document", "Markdown in the repository",
		"change only documents; the reviewer sees any change to a file that is not a document and may send the work back", ".md, .markdown, .rst, .adoc, .png, .jpg, .jpeg, .gif or .webp",
		"each relative link and image must name a file or a folder that exists in the repository at your commit", "stays inside the repository and is not absolute",
		"Links to web addresses and anchors are not checked", "neither are links inside code fences and code spans", "a text file such as requirements.txt, an SVG", "the engine checks your change and then a reviewer reads it", "accuracy", "completeness", "scope and conflicts",
		"Task: Rate limit contract", "a1. names the header", "- docs/**", "mcp__scv__work_submit", "mcp__scv__work_block",
	} {
		require.Contains(t, got, want)
	}
	require.NotContains(t, got, "you are a builder")
	require.NotContains(t, got, "Other builders")
	require.NotContains(t, got, "the project's own checks")
	_, err := domain.ParsePrompt(got)
	require.NoError(t, err)
}

func TestBuildPrompt_ADocumentTaskOfABuilderNamesTheBuilderAndTheDocumentRules(t *testing.T) {
	task, project := kindTask(t, domain.KindDocument, domain.RoleBuilder, contractFor)

	got := work.BuildPrompt(task, project, nil, nil)

	require.Contains(t, got, "you are a builder and you work alone")
	require.Contains(t, got, "This task is a document")
}

func TestBuildPrompt_EveryWorkingRoleIsNamedByItsOwnArticleAndRoleInCodeAndDocumentTasks(t *testing.T) {
	for role, who := range map[domain.Role]string{
		domain.RolePM: "a PM", domain.RoleQA: "a QA engineer", domain.RoleLegal: "a lawyer",
		domain.RoleGrowth: "a growth lead", domain.RoleDevops: "a devops engineer", domain.RoleUX: "a UX designer",
	} {
		for _, kind := range []domain.TaskKind{domain.KindCode, domain.KindDocument} {
			if !slices.Contains(kind.Roles(), role) {
				continue
			}
			task, project := kindTask(t, kind, role, contractFor)

			got := work.BuildPrompt(task, project, nil, nil)

			require.Contains(t, got, "you are "+who+" and you work alone", "%s %s", role, kind)
			require.NotContains(t, got, "you are a builder", "%s %s", role, kind)
		}
	}
}

func TestBuildPrompt_ADocumentRetryStillCarriesWhatFailedAndStaysWithinTheLimit(t *testing.T) {
	task, project := kindTask(t, domain.KindDocument, domain.RoleArchitect, contractFor)

	got := work.BuildPrompt(task, project, []work.Failure{{Gate: "artifact", Summary: `docs/a.md: the link "gone.md" names no file at this commit`}, {Gate: "guard", Summary: strings.Repeat("noise ", 5000)}}, nil)

	require.Contains(t, got, `check artifact: docs/a.md: the link "gone.md" names no file at this commit`)
	require.Contains(t, got, "Fix this, commit, and submit again.")
	require.LessOrEqual(t, len([]rune(got)), 200000)
}

func TestBuildPrompt_TheListOfDocumentsInThePromptIsTheListTheGuardAccepts(t *testing.T) {
	task, project := kindTask(t, domain.KindDocument, domain.RoleArchitect, contractFor)

	got := work.BuildPrompt(task, project, nil, nil)

	extensions := domain.DocumentExtensions()
	require.Contains(t, got, "files ending in "+strings.Join(extensions[:len(extensions)-1], ", ")+" or "+extensions[len(extensions)-1]+".")
	for _, ext := range []string{".txt", ".svg"} {
		require.False(t, domain.IsDocumentPath("x"+ext), ext)
		require.NotContains(t, got, "ending in "+ext)
		require.NotContains(t, got, ", "+ext+",")
	}
}

func TestSetupNote_AnAgentKnowsItsHandInCanAnswerWithAConflict(t *testing.T) {
	code, project := kindTask(t, domain.KindCode, domain.RoleBuilder, contractFor)

	require.Contains(t, work.BuildPrompt(code, project, nil, nil), "unless the engine tells you to, in this message or in its answer to your hand-in")
}
