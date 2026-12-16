package standup_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

func researchFacts() standup.Facts {
	passing := func(id string) []standup.Receipt {
		return []standup.Receipt{{ID: id, Gate: "artifact", Passed: true}, {ID: id + "r", Gate: "review", Passed: true}}
	}
	return standup.Facts{
		At: noon, Since: yesterday, Previous: "standups/2026-11-26",
		Gathered: standup.Gathered{Shipped: []standup.Delivery{
			{
				At: yesterday.Add(10 * time.Hour), Goal: true, Published: true, ID: "goal-r", Title: "Compare three Go rate-limiting libraries",
				Tasks: []standup.DeliveredTask{
					{ID: "task-r1", Title: "Compare the libraries", Receipts: passing("rc-r1"), Record: "research/2026-11-26-compare-the-libraries"},
					{ID: "task-r2", Title: "Survey the benchmarks", Receipts: passing("rc-r2"), Record: "research/2026-11-26-survey-the-benchmarks-2"},
				},
			},
			{
				At: yesterday.Add(9 * time.Hour), Goal: true, ID: "goal-m", Title: "Add a rate limit to the public API", Branch: "scv/goal-goal-m",
				Landings: []standup.Landing{{Root: "api", PullRequest: "https://github.com/acme/api/pull/7"}},
				Tasks: []standup.DeliveredTask{
					{ID: "task-m1", Title: "Pick an algorithm", Receipts: passing("rc-m1"), Record: "research/2026-11-26-pick-an-algorithm"},
					{ID: "task-m2", Title: "Write the limiter", Receipts: []standup.Receipt{{ID: "rc-m2", Gate: "build", Passed: true}}},
					{ID: "task-m3", Title: "Check the headers", Receipts: []standup.Receipt{{ID: "rc-m3", Gate: "artifact", Passed: false}}, Record: "research/2026-11-26-check-the-headers"},
				},
			},
		}},
	}
}

func TestRender_APublishedGoalAndAMixedGoalListTheirResearchRecordsAsLinksAndAreFixedByAGoldenFile(t *testing.T) {
	_, body := standup.Render(researchFacts())

	golden(t, "render_research.md", body)
}

func TestRender_AResearchRecordIsALinkInTheShippedSectionAndTheStandupRecordLinksToExactlyTheRecordsOfPassingTasks(t *testing.T) {
	_, body := standup.Render(researchFacts())
	record, err := domain.ParseRecord(domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup", Status: "accepted", Author: "engine", Item: "none", Run: "none",
		Created: "2026-11-27T12:00:00Z", Updated: "2026-11-27T12:00:00Z", Body: body,
	})
	require.NoError(t, err)

	shipped := section(body, "Shipped")

	require.Contains(t, shipped, "Goal goal-r: Compare three Go rate-limiting libraries. Published to Records, nothing was pushed.\n")
	require.Contains(t, shipped, "Research: [[research/2026-11-26-compare-the-libraries|Compare the libraries]].")
	require.NotContains(t, shipped, "Branch scv/goal-goal-r", "a published goal has no branch")
	require.NotContains(t, shipped, "Pull request https://github.com/acme/api/pull/7\n  - Task task-m3")
	require.Equal(t, []string{
		"standups/2026-11-26", "research/2026-11-26-pick-an-algorithm", "research/2026-11-26-compare-the-libraries", "research/2026-11-26-survey-the-benchmarks-2",
	}, record.Links(), "a task whose checks did not pass is at risk, and its record is not linked as shipped")
}

func TestRender_ATaskOfAPublishedGoalWithNoPassingReceiptIsAtRiskAndItsRecordIsNotLinked(t *testing.T) {
	_, body := standup.Render(researchFacts())

	risks := section(body, "At risk")

	require.Contains(t, risks, "Task shipped with no receipt: Check the headers (task task-m3). It is part of goal goal-m.")
	require.NotContains(t, body, "research/2026-11-26-check-the-headers")
}

func TestRender_APublishedGoalWithNoPassingReceiptAtAllIsAtRiskAndNotShipped(t *testing.T) {
	facts := researchFacts()
	facts.Shipped = facts.Shipped[:1]
	facts.Shipped[0].Tasks = []standup.DeliveredTask{{ID: "task-r1", Title: "Compare the libraries", Receipts: []standup.Receipt{{ID: "x", Gate: "artifact", Passed: false}}, Record: "research/2026-11-26-compare-the-libraries"}}

	_, body := standup.Render(facts)

	require.Equal(t, "\nNothing.\n", section(body, "Shipped"))
	require.Contains(t, section(body, "At risk"), "shipped with no receipt")
	require.NotContains(t, body, "research/2026-11-26-compare-the-libraries")
}

func TestRender_AnIDThatIsNotAResearchRecordIsNeverWrittenAsALinkAndATitleCannotBreakTheLink(t *testing.T) {
	for name, record := range map[string]string{
		"a note":         "personas/laurie/notes/20261127-093000-x",
		"a climb":        "research/../decisions/x",
		"markup":         "research/x]] [[decisions/y",
		"a line break":   "research/x\n- [[decisions/y]]",
		"an empty":       "",
		"another folder": "decisions/2026-11-26-x",
	} {
		t.Run(name, func(t *testing.T) {
			facts := researchFacts()
			facts.Shipped = facts.Shipped[:1]
			facts.Shipped[0].Tasks[0].Record = record

			_, body := standup.Render(facts)

			require.NotContains(t, section(body, "Shipped"), "Research: [[research/2026-11-26-compare-the-libraries")
			require.NotContains(t, strings.Split(section(body, "Shipped"), "Task task-r1")[1][:120], "[[")
		})
	}
	facts := researchFacts()
	facts.Shipped = facts.Shipped[:1]
	facts.Shipped[0].Tasks[0].Title = "Bad]] [[decisions/x|[click](http://evil.example)"

	_, body := standup.Render(facts)

	require.Contains(t, section(body, "Shipped"), "Research: [[research/2026-11-26-compare-the-libraries|")
	require.NotContains(t, body, "](")
	require.NotContains(t, body, "decisions/x]]")
}

func TestRender_AStandupOfPublishedResearchHoldsNoMoneyAndOnlyTheTitlesAndIdsItWasGiven(t *testing.T) {
	facts := researchFacts()
	facts.Shipped = facts.Shipped[:1]

	_, body := standup.Render(facts)

	require.NotContains(t, body, "$")
	require.NotContains(t, body, "claim")
	require.NotContains(t, body, "observed")
	require.NotContains(t, body, "untrusted")
}

func TestRender_AGoalThatChangedFolderRootsSaysSoAndNeverThatItWasPushedOrPublishedToRecords(t *testing.T) {
	facts := researchFacts()
	facts.Gathered.Shipped[0].Folders = []string{"notes", "scripts"}
	facts.Gathered.Shipped[1].Folders = []string{"notes"}

	shipped := section(func() string { _, body := standup.Render(facts); return body }(), "Shipped")

	require.Contains(t, shipped, "Goal goal-r: Compare three Go rate-limiting libraries. Changed in place in the folder roots notes, scripts, which are never pushed.\n")
	require.Contains(t, shipped, "Changed in place in the folder roots notes, which are never pushed.")
	require.Contains(t, shipped, "Pull request https://github.com/acme/api/pull/7")
	require.NotContains(t, shipped, "Published to Records")
}
