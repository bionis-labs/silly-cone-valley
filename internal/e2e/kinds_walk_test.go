package e2e_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	kindsBrief        = "Pick a rate-limiting algorithm for the public API, write it down as a contract, and implement it."
	kindsCompareBrief = "Compare three Go rate-limiting libraries."
)

func newKindsWorld(t *testing.T) *inputsWorld {
	t.Helper()
	file := filepath.Join(t.TempDir(), "inputs.jsonl")
	rw := newBareResearchWorld(t, nil, "SCV_FAKE_CLAUDE=kinds", "SCV_FAKE_INPUTS_FILE="+file)
	rw.laurie, rw.gilfoyl = talkTo(t, rw.taskWorld, "laurie"), talkTo(t, rw.taskWorld, "gilfoyle")
	return &inputsWorld{researchWorld: rw, inputsFile: file}
}

func TestKindsWalk_TheDemoGoalIsResearchedWrittenAndBuiltInOrderAndASecondGoalOfOnlyResearchEndsInRecordsWithNoPush(t *testing.T) {
	t.Parallel()
	kw := newKindsWorld(t)
	a := kw.a

	goal := kw.submitBrief(t, kindsBrief)
	proposed := a.awaitGoal(goal.ID, "proposed")
	var plan kindedGoalPage

	t.Run("the plan card lists research for Laurie, a document for Richard that waits for it and code that waits for the document", func(t *testing.T) {
		require.Equal(t, []string{"research", "contract", "limiter"}, planKeys(proposed.Goal))
		a.get("/api/v1/snapshot/goal/"+goal.ID, &plan)
		var kinds, roles []string
		for _, item := range plan.Goal.Plan.Items {
			kinds, roles = append(kinds, item.Kind), append(roles, item.Role)
		}
		require.Equal(t, []string{"research", "document", "code"}, kinds)
		require.Equal(t, []string{"researcher", "architect", "builder"}, roles)
		items := proposed.Goal.Plan.Items
		require.Empty(t, items[0].DependsOn)
		require.Equal(t, []string{"research"}, items[1].DependsOn)
		require.Equal(t, []string{"contract"}, items[2].DependsOn)
	})

	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, goal.ID))
	a.awaitGoal(goal.ID, "ready_to_ship")
	ids := kw.goalTasks(t, goal.ID)
	tl := kw.timelineOf(t, goal.ID, ids)
	var board researchBoard
	a.get("/api/v1/snapshot/board", &board)
	persona := map[string]string{}
	for _, tk := range board.Tasks {
		persona[tk.ID] = tk.Persona
	}

	t.Run("each task went to the persona of its kind", func(t *testing.T) {
		require.Equal(t, "laurie", persona[ids["research"]])
		require.Equal(t, "richard", persona[ids["contract"]])
		require.Equal(t, "dinesh", persona[ids["limiter"]])
	})

	t.Run("Laurie's first report was refused for an observed claim whose source was never opened, and her second passed in the same run", func(t *testing.T) {
		started := tl.started("research")
		require.Len(t, started, 1, "one attempt: a refusal costs none")
		texts, _ := kw.runTexts(t, started[0].RunID.String())
		require.True(t, hasText(texts, "research_submit rejected: the report has 1 problem"), "%v", texts)
		require.True(t, hasText(texts, "this task has opened no source yet, so no claim can be observed"))
		require.True(t, hasText(texts, "research_submit accepted: Submitted commit"))
	})

	t.Run("the record lists its sources as not opened and no claim as observed", func(t *testing.T) {
		var page struct {
			Record struct {
				Author    string `json:"author"`
				Untrusted bool   `json:"untrusted"`
			} `json:"record"`
			Body    string `json:"body"`
			Sources []struct {
				ID     string `json:"id"`
				Opened bool   `json:"opened"`
			} `json:"sources"`
		}
		record := ""
		for _, tk := range board.Tasks {
			if tk.ID == ids["research"] {
				record = tk.Record
			}
		}
		a.get("/api/v1/snapshot/record/"+record, &page)
		require.True(t, page.Record.Untrusted)
		require.Equal(t, "laurie", page.Record.Author)
		require.Len(t, page.Sources, 2)
		for _, source := range page.Sources {
			require.False(t, source.Opened, source.ID)
		}
		require.Contains(t, page.Body, "(single-source: s1)")
		require.Contains(t, page.Body, "(inferred from c1, c2)")
		require.NotContains(t, page.Body, "(observed")
	})

	t.Run("Richard's document quotes a claim of the record he read and Dinesh's worktree held the contract", func(t *testing.T) {
		reads := kw.readsBy(t, "Write the rate-limit contract")
		require.Len(t, reads, 1, "the record is one page")
		require.False(t, reads[0].Error)
		integration := repositoryOfGoal(t, kw.store, domain.GoalID(goal.ID))
		branch := domain.GoalID(goal.ID).Branch().String()
		contract := shell(t, integration, "git", "show", branch+":docs/rate-limit.md")
		require.Contains(t, contract, "> Library A implements a token bucket.")
		started := shell(t, integration, "git", "ls-tree", "-r", "--name-only", tl.started("limiter")[0].Bases[0].Commit.String())
		require.Contains(t, strings.Split(started, "\n"), "docs/rate-limit.md", "his worktree started from the goal tip that held the contract")
		limiterTexts, _ := kw.runTexts(t, tl.started("limiter")[0].RunID.String())
		require.False(t, hasText(limiterTexts, "Your inputs:"), "the code task depends on the document, not on the research")
	})

	shipped := a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, goal.ID))
	require.Contains(t, string(shipped), "shipped")
	body, err := os.ReadFile(filepath.Join(kw.ghDir, "pr-body.md"))
	require.NoError(t, err)
	branch := "scv/goal-" + goal.ID
	files := strings.Split(shell(t, kw.origin, "git", "ls-tree", "-r", "--name-only", "refs/heads/"+branch), "\n")
	require.Equal(t, []string{"README.md", "docs/rate-limit.md", "limiter.txt"}, files)

	kindsProof{
		b: kw.b, store: kw.store, goalID: goal.ID, invocations: argumentLists(t, kw.argsFile),
		prBody: string(body), branchFiles: files, strictInputReads: true,
	}.check(t)

	t.Run("the persona pages show the cards and no conversation changed", func(t *testing.T) {
		for _, name := range []string{"laurie", "richard", "dinesh", "gilfoyle"} {
			cards := 0
			for _, item := range kw.threadOf(t, name).Items {
				if item.Kind == "task" {
					cards++
				}
			}
			require.Positive(t, cards, name)
		}
		require.Equal(t, kw.laurie, kw.conversationOf(t, "laurie"))
		require.Equal(t, kw.gilfoyl, kw.conversationOf(t, "gilfoyle"))
	})

	compare := kw.submitBrief(t, kindsCompareBrief)
	a.awaitGoal(compare.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, compare.ID))
	a.awaitGoal(compare.ID, "shipped")
	compareIDs := kw.goalTasks(t, compare.ID)

	t.Run("the second goal has one research task and ends published with no push card, no pull request and no branch", func(t *testing.T) {
		require.Equal(t, []string{"libraries"}, slices.Sorted(maps.Keys(compareIDs)))
		var page struct {
			Goal struct {
				Published bool  `json:"published"`
				Landings  []any `json:"landings"`
			} `json:"goal"`
		}
		a.get("/api/v1/snapshot/goal/"+compare.ID, &page)
		require.True(t, page.Goal.Published)
		require.Empty(t, page.Goal.Landings)
		require.Equal(t, "refs/heads/"+branch, shell(t, kw.origin, "git", "for-each-ref", "--format=%(refname)"), "only the first goal was pushed")
		require.Equal(t, 2, kw.records(t).Counts["research"])
	})

	t.Run("the standup lists the second goal under Shipped with a link to its record", func(t *testing.T) {
		shippedSection := section(a.record(a.writeStandup()).Body, "Shipped")
		record := ""
		for _, tk := range kw.board(t).Tasks {
			if tk.ID == compareIDs["libraries"] {
				record = tk.Record
			}
		}
		require.NotEmpty(t, record)
		require.Contains(t, shippedSection, "Published to Records, nothing was pushed.")
		require.Contains(t, shippedSection, "[["+record+"|Compare three Go rate-limiting libraries]]")
		require.NotContains(t, shippedSection, "token bucket", "a claim is never quoted")
	})
}
