package standup_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

var update = flag.Bool("update", false, "rewrite the golden files")

var (
	noon      = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	yesterday = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
)

func emptyFacts() standup.Facts {
	return standup.Facts{At: noon, Since: noon.Add(-24 * time.Hour)}
}

func busyFacts() standup.Facts {
	return standup.Facts{
		At:       noon,
		Since:    yesterday,
		Previous: "standups/2026-11-26",
		Decided: []standup.Decision{
			{At: yesterday.Add(5 * time.Hour), ID: "decisions/2026-11-26-add-a-rate-limit-to-the-public-api", Title: "Plan approved: Add a rate limit to the public API"},
			{At: yesterday.Add(2 * time.Hour), ID: "decisions/2026-11-26-fix-the-login-redirect", Title: "Plan approved: Fix the login redirect"},
		},
		Gathered: standup.Gathered{
			Needs: []standup.Need{
				{Kind: standup.NeedPlan, ID: "goal-b", Title: "Add search to the docs"},
				{Kind: standup.NeedReplan, ID: "goal-f", Title: "Draft the launch post", Detail: "the host stopped without proposing a plan"},
				{Kind: standup.NeedPushGoal, ID: "goal-a", Title: "Add a rate limit to the public API"},
				{Kind: standup.NeedPushTask, ID: "task-9", Title: "Tidy the README"},
				{Kind: standup.NeedBlocked, ID: "task-7", Title: "Wire the limiter", Detail: "the staging key is missing"},
				{Kind: standup.NeedFrozen, ID: "task-8", Title: "Move the config", Detail: "the base moved"},
				{Kind: standup.NeedWaiting, ID: "task-6", Title: "Document the limit", Detail: "it ran out of attempts"},
				{At: yesterday.Add(20 * time.Hour), Kind: standup.NeedApproval, ID: "approval-1", Title: "Bash", Persona: "Dinesh"},
				{At: yesterday.Add(21 * time.Hour), Kind: standup.NeedSuggestion, ID: "suggestion-1", Title: "Cache the session lookups", Persona: "Erlich"},
			},
			Shipped: []standup.Delivery{
				{
					At: yesterday.Add(10 * time.Hour), Goal: true, ID: "goal-a", Title: "Add a rate limit to the public API", Branch: "scv/goal-goal-a",
					Landings: []standup.Landing{{Root: "api", PullRequest: "https://github.com/acme/api/pull/7"}},
					Tasks: []standup.DeliveredTask{
						{ID: "task-1", Title: "Write the limiter", Receipts: []standup.Receipt{{ID: "rc-1a", Gate: "clean", Passed: true}, {ID: "rc-1b", Gate: "review", Passed: true}}},
						{ID: "task-2", Title: "Document the limit", Receipts: []standup.Receipt{{ID: "rc-2a", Gate: "clean", Passed: true}}},
					},
				},
				{
					At: yesterday.Add(8 * time.Hour), ID: "task-5", Title: "Bump the linter", Branch: "scv/task-5", Landings: []standup.Landing{{Root: "api", Compare: "https://github.com/acme/api/compare/main...task-5"}},
					Tasks: []standup.DeliveredTask{{ID: "task-5", Title: "Bump the linter", Receipts: []standup.Receipt{{ID: "rc-5a", Gate: "clean", Passed: true}}}},
				},
				{
					At: yesterday.Add(9 * time.Hour), Goal: true, ID: "goal-c", Title: "Rename the config keys", Branch: "scv/goal-goal-c",
					Tasks: []standup.DeliveredTask{
						{ID: "task-3", Title: "Rename the keys", Receipts: []standup.Receipt{{ID: "rc-3a", Gate: "clean", Passed: true}}},
						{ID: "task-4", Title: "Update the examples", Receipts: []standup.Receipt{{ID: "rc-4a", Gate: "clean", Passed: false}}},
					},
				},
			},
			Progress: []standup.Progress{
				{ID: "task-11", Title: "Add the retry header", State: "verifying", Persona: "Gilfoyle", Attempt: 1},
				{ID: "task-10", Title: "Log the rejected calls", State: "active", Persona: "Dinesh", Attempt: 2},
				{Goal: true, ID: "goal-d", Title: "Cache the session lookups", State: "running", Done: 1, Total: 3},
				{Goal: true, ID: "goal-e", Title: "Draft the launch post", State: "planning"},
			},
			Risks: []standup.Risk{
				{Kind: standup.RiskStalled, ID: "task-12", Title: "Publish the docs", Detail: "the build check has not finished"},
				{Kind: standup.RiskRetry, ID: "task-10", Title: "Log the rejected calls", Attempt: 2},
			},
			Usage: standup.Usage{Runs: 6, Turns: 41, InputTokens: 182340, OutputTokens: 40211, LimitPauses: 1, Lane: "usage_limit", LaneResumes: noon.Add(3 * time.Hour)},
		},
		Knowledge: &standup.KnowledgeTally{Kept: 3, Changed: 1, Retired: 1, Stale: 4},
	}
}

func TestRender_TheKnowledgeLineCountsWhatWasKeptChangedAndRetiredAndWhatIsOld(t *testing.T) {
	for want, tally := range map[string]standup.KnowledgeTally{
		"Knowledge: 3 entries kept, 1 changed, 1 retired; 4 not changed in 60 days.": {Kept: 3, Changed: 1, Retired: 1, Stale: 4},
		"Knowledge: 1 entry kept, 0 changed, 0 retired.":                             {Kept: 1},
		"Knowledge: nothing kept, changed or retired; 2 not changed in 60 days.":     {Stale: 2},
		"Knowledge: nothing kept, changed or retired.":                               {},
	} {
		facts := emptyFacts()
		facts.Knowledge = &tally
		_, body := standup.Render(facts)
		require.Contains(t, body, ".\n\n"+want+"\n\n## Needs you\n", "the line sits with the period, above every section, so no section reads it as its own")
	}
	_, body := standup.Render(emptyFacts())
	require.NotContains(t, body, "Knowledge:", "a standup with no knowledge service says nothing about it")
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.WriteFile(path, []byte(got+"\n"), 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, string(want), got+"\n")
}

func TestRender_AnEmptyDayIsPinnedByAGoldenFile(t *testing.T) {
	title, body := standup.Render(emptyFacts())

	require.Equal(t, "Standup 2026-11-27 12:00", title)
	golden(t, "render_empty.md", body)
}

func TestRender_ABusyDayIsPinnedByAGoldenFile(t *testing.T) {
	_, body := standup.Render(busyFacts())

	golden(t, "render_busy.md", body)
}

func section(body, name string) string {
	_, rest, found := strings.Cut(body, "## "+name+"\n")
	if !found {
		return ""
	}
	text, _, _ := strings.Cut(rest, "\n## ")
	return text
}

func TestRender_AShippedTaskWithNoPassingReceiptIsAtRiskAndNotShipped(t *testing.T) {
	_, body := standup.Render(busyFacts())

	shipped, risks := section(body, "Shipped"), section(body, "At risk")

	require.Contains(t, risks, "Task shipped with no receipt: Update the examples (task task-4). It is part of goal goal-c.")
	require.NotContains(t, shipped, "task-4")
	require.NotContains(t, shipped, "rc-4a")
	require.Contains(t, shipped, "Task task-3: Rename the keys. Receipts: clean rc-3a.")
	require.Contains(t, shipped, "Goal goal-c")
}

func TestRender_AGoalPushedInTwoRepositoriesNamesEachLinkWithItsRepository(t *testing.T) {
	facts := emptyFacts()
	facts.Shipped = []standup.Delivery{{
		At: yesterday, Goal: true, ID: "goal-r", Title: "Share the token", Branch: "scv/goal-r",
		Landings: []standup.Landing{{Root: "api", PullRequest: "https://github.com/acme/api/pull/3"}, {Root: "web", Compare: "https://github.com/acme/web/compare/main...scv/goal-r"}},
		Tasks:    []standup.DeliveredTask{{ID: "task-r", Title: "Pass the token", Receipts: []standup.Receipt{{ID: "rc-r", Gate: "clean", Passed: true}}}},
	}}

	_, body := standup.Render(facts)

	require.Contains(t, section(body, "Shipped"), "Goal goal-r: Share the token. Branch scv/goal-r. Pull request in api https://github.com/acme/api/pull/3. Compare in web https://github.com/acme/web/compare/main...scv/goal-r.")
}

func TestRender_ATaskWithNoReceiptAtAllIsAtRiskAndAGoalWithNoTaskReceiptIsNotShipped(t *testing.T) {
	facts := emptyFacts()
	facts.Shipped = []standup.Delivery{
		{At: yesterday, ID: "task-5", Title: "Bump the linter", Tasks: []standup.DeliveredTask{{ID: "task-5", Title: "Bump the linter"}}},
		{At: yesterday, Goal: true, ID: "goal-x", Title: "Empty goal"},
		{At: yesterday, Goal: true, ID: "goal-y", Title: "Failing goal", Tasks: []standup.DeliveredTask{{ID: "task-6", Title: "Only a failure", Receipts: []standup.Receipt{{ID: "rc", Gate: "clean"}}}}},
	}

	_, body := standup.Render(facts)

	require.Equal(t, "\nNothing.\n", section(body, "Shipped"))
	risks := section(body, "At risk")
	require.Contains(t, risks, "Task shipped with no receipt: Bump the linter (task task-5).")
	require.Contains(t, risks, "Goal shipped with no receipt: Empty goal (goal goal-x).")
	require.Contains(t, risks, "Task shipped with no receipt: Only a failure (task task-6). It is part of goal goal-y.")
}

func shuffled(f standup.Facts) standup.Facts {
	g := f
	g.Decided = slices.Clone(f.Decided)
	slices.Reverse(g.Decided)
	g.Needs = slices.Clone(f.Needs)
	slices.Reverse(g.Needs)
	g.Shipped = slices.Clone(f.Shipped)
	slices.Reverse(g.Shipped)
	g.Progress = slices.Clone(f.Progress)
	slices.Reverse(g.Progress)
	g.Risks = slices.Clone(f.Risks)
	slices.Reverse(g.Risks)
	return g
}

func TestRender_TheSameFactsInAnyOrderGiveTheSameBytes(t *testing.T) {
	_, once := standup.Render(busyFacts())
	_, twice := standup.Render(busyFacts())
	_, reversed := standup.Render(shuffled(busyFacts()))

	require.Equal(t, once, twice)
	require.Equal(t, once, reversed)
}

var currency = regexp.MustCompile(`[$€£¥₹]|\bUSD\b|\bEUR\b|(?i:\bcosts?\b|\bprice|\bdollars?\b|\bbilling\b|\bspend\b|\bspent\b)`)

func strings_(v reflect.Value, out *[]string) {
	switch v.Kind() {
	case reflect.String:
		*out = append(*out, v.String())
	case reflect.Struct:
		for i := range v.NumField() {
			strings_(v.Field(i), out)
		}
	case reflect.Slice:
		for i := range v.Len() {
			strings_(v.Index(i), out)
		}
	}
}

func fieldNames(t reflect.Type, out *[]string) {
	switch t.Kind() {
	case reflect.Slice:
		fieldNames(t.Elem(), out)
	case reflect.Struct:
		for i := range t.NumField() {
			*out = append(*out, t.Field(i).Name)
			fieldNames(t.Field(i).Type, out)
		}
	}
}

func TestRender_TheFixturesHoldNoCurrencyAndTheRenderAddsNone(t *testing.T) {
	var fixture []string
	strings_(reflect.ValueOf(busyFacts()), &fixture)
	strings_(reflect.ValueOf(emptyFacts()), &fixture)
	require.NotEmpty(t, fixture)
	for _, text := range fixture {
		require.NotRegexp(t, currency, text, "the fixture holds money or cost wording")
	}

	for _, facts := range []standup.Facts{emptyFacts(), busyFacts()} {
		title, body := standup.Render(facts)
		require.NotRegexp(t, currency, title)
		require.NotRegexp(t, currency, body)
	}
}

func TestFacts_HaveNoFieldThatCouldCarryMoney(t *testing.T) {
	var names []string
	fieldNames(reflect.TypeFor[standup.Facts](), &names)

	require.NotEmpty(t, names)
	for _, name := range names {
		require.NotRegexp(t, `(?i)cost|price|usd|dollar|money|spend|billing|amount`, name)
	}
}

func TestRender_TextThatLooksLikeALinkIsNeutralisedSoOnlyTheChainAndTheDecisionsAreLinks(t *testing.T) {
	facts := busyFacts()
	facts.Needs = append(facts.Needs, standup.Need{Kind: standup.NeedPlan, ID: "goal-z", Title: "See [[decisions/2026-11-26-fix-the-login-redirect]] and [[personas/dinesh/notes/x]]"})
	facts.Progress = append(facts.Progress, standup.Progress{ID: "task-z", Title: "[[standups/2026-11-01]]", State: "active", Persona: "[[evil]]", Attempt: 1})

	_, body := standup.Render(facts)
	record, err := domain.ParseRecord(domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup 2026-11-27", Status: "accepted", Author: "engine", Created: noon.Format(time.RFC3339), Updated: noon.Format(time.RFC3339), Body: body,
	})

	require.NoError(t, err)
	require.Equal(t, []string{
		"standups/2026-11-26",
		"decisions/2026-11-26-fix-the-login-redirect",
		"decisions/2026-11-26-add-a-rate-limit-to-the-public-api",
	}, record.Links())
}

func TestRender_AFieldWithLineBreaksOrControlCharactersStaysOneBulletOfBoundedLength(t *testing.T) {
	facts := emptyFacts()
	facts.Needs = []standup.Need{{Kind: standup.NeedBlocked, ID: "task-1", Title: "first\nsecond\r\n- third\u202e" + strings.Repeat("x", 500), Detail: "line one\n## Not a heading"}}

	_, body := standup.Render(facts)

	needs := strings.Split(strings.TrimSpace(section(body, "Needs you")), "\n")
	require.Len(t, needs, 1)
	require.True(t, strings.HasPrefix(needs[0], "- Task blocked: first second - third "))
	require.NotContains(t, body, "\u202e")
	require.Less(t, len([]rune(needs[0])), 500)
	require.NotContains(t, strings.ReplaceAll(body, "\n## Needs you", ""), "\n## Not a heading")
}

func TestRender_TheTitleIsTheDateAndTheMinuteOfTheClockInItsOwnLocation(t *testing.T) {
	santiago := time.FixedZone("CLST", -3*3600)
	facts := emptyFacts()
	facts.At = time.Date(2026, 11, 26, 23, 30, 0, 0, santiago)

	title, body := standup.Render(facts)

	require.Equal(t, "Standup 2026-11-26 23:30", title)
	require.Contains(t, body, "to 2026-11-26 23:30 -03:00.")
	require.NotContains(t, body, "UTC")
}

func TestRender_AListOfReceiptsLongerThanALineIsNeverCut(t *testing.T) {
	var receipts []standup.Receipt
	for i := range 12 {
		receipts = append(receipts, standup.Receipt{ID: "sha256:" + strings.Repeat(string(rune('a'+i)), 64), Gate: "clean", Passed: true})
	}
	facts := emptyFacts()
	facts.Shipped = []standup.Delivery{{At: yesterday, ID: "task-5", Title: "Bump the linter", Tasks: []standup.DeliveredTask{{ID: "task-5", Title: "Bump the linter", Receipts: receipts}}}}

	_, body := standup.Render(facts)

	for _, r := range receipts {
		require.Contains(t, section(body, "Shipped"), r.ID)
	}
}

func TestRender_ADecisionTitleWithLinkSyntaxCannotCloseItsOwnLinkOrOpenAnother(t *testing.T) {
	facts := emptyFacts()
	facts.Decided = []standup.Decision{{At: yesterday, ID: "decisions/2026-11-26-odd", Title: "Odd | title ]] with [[standups/2026-01-01]] inside"}}

	_, body := standup.Render(facts)
	record, err := domain.ParseRecord(domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup", Status: "accepted", Author: "engine", Created: noon.Format(time.RFC3339), Updated: noon.Format(time.RFC3339), Body: body,
	})

	require.NoError(t, err)
	require.Equal(t, []string{"decisions/2026-11-26-odd"}, record.Links())
	require.Contains(t, section(body, "Decided"), "[[decisions/2026-11-26-odd|Odd title with standups/2026-01-01 inside]]")
}

func TestRender_NoCombinationOfBracketsOrMarkupInAnyFieldMakesALinkAnImageOrATag(t *testing.T) {
	titles := []string{
		"[[[decisions/forged]]",
		"[[[[decisions/forged]]",
		"x[[[standups/forged|label]]",
		"![[[personas/erlich/notes/secret]]",
		"[\u202e[decisions/bidi]]",
		"[\n[decisions/newline]]",
		"[\t[decisions/tab]]",
		"[\u200b[decisions/zwsp]]",
		"%%[[decisions/forged]]%%",
		"end%%",
		"x%%%%y %%%",
	}
	for _, title := range titles {
		facts := emptyFacts()
		facts.Needs = []standup.Need{{Kind: standup.NeedPlan, ID: "goal-z", Title: title, Detail: title, Persona: title}}
		facts.Progress = []standup.Progress{{ID: "task-z", Title: title, State: "active", Persona: title, Attempt: 1}}
		facts.Risks = []standup.Risk{{Kind: standup.RiskStalled, ID: "task-y", Title: title, Detail: title}}
		facts.Decided = []standup.Decision{{At: yesterday, ID: "decisions/2026-11-26-ok", Title: title}}
		facts.Shipped = []standup.Delivery{{At: noon, ID: "task-s", Title: title, Branch: title, Landings: []standup.Landing{{Root: "api", Compare: title}}, Tasks: []standup.DeliveredTask{{ID: title, Title: title, Receipts: []standup.Receipt{{ID: title, Gate: title, Passed: true}}}}}}

		_, body := standup.Render(facts)
		record, err := domain.ParseRecord(domain.RecordInput{
			ID: "standups/2026-11-27", Type: "standup", Title: "Standup", Status: "accepted", Author: "engine", Created: noon.Format(time.RFC3339), Updated: noon.Format(time.RFC3339), Body: body,
		})

		require.NoError(t, err, title)
		require.Equal(t, []string{"decisions/2026-11-26-ok"}, record.Links(), "%q forged a link", title)
		require.NotContains(t, body, "%%", "%q left an Obsidian comment marker", title)
	}
}

func TestRender_AnImageOrATagInAModelsTextIsWrittenAsPlainTextThatCommonMarkDoesNotRender(t *testing.T) {
	facts := emptyFacts()
	facts.Needs = []standup.Need{
		{Kind: standup.NeedPlan, ID: "goal-z", Title: "![](https://example.com/x.png) and <img src=https://example.com/x> and [doc](decisions/x.md)"},
		{Kind: standup.NeedBlocked, ID: "task-z", Title: "<script>alert(1)</script>", Detail: "<<b>>"},
	}

	_, body := standup.Render(facts)

	require.Equal(t, "\n- Approve the plan: ! [] (https://example.com/x.png) and < img src=https://example.com/x> and [doc] (decisions/x.md) (goal goal-z).\n"+
		"- Task blocked: < script>alert(1)< /script> (task task-z). < < b>>.\n", section(body, "Needs you"))
}

func TestRender_NeedsAreOrderedByWhatTheyAskOfYouBeforeTimeOrID(t *testing.T) {
	facts := emptyFacts()
	facts.Needs = []standup.Need{
		{Kind: standup.NeedSuggestion, At: yesterday, ID: "a", Title: "suggestion", Persona: "Erlich"},
		{Kind: standup.NeedWaiting, ID: "a", Title: "waiting"},
		{Kind: standup.NeedPushGoal, ID: "z", Title: "push goal"},
		{Kind: standup.NeedPlan, ID: "z", Title: "plan"},
		{Kind: standup.NeedReplan, ID: "z", Title: "replan"},
		{Kind: standup.NeedApproval, ID: "a", Title: "Bash", Persona: "Dinesh"},
		{Kind: standup.NeedBlocked, ID: "z", Title: "blocked"},
		{Kind: standup.NeedFrozen, ID: "a", Title: "frozen"},
		{Kind: standup.NeedPushTask, ID: "m", Title: "push task"},
	}

	_, body := standup.Render(facts)

	var kinds []string
	for _, l := range strings.Split(strings.TrimSpace(section(body, "Needs you")), "\n") {
		kinds = append(kinds, strings.SplitN(strings.TrimPrefix(l, "- "), ":", 2)[0])
	}
	require.Equal(t, []string{
		"Approve the plan", "Planning failed, plan it again", "Push the goal", "Approve the push of the task", "Task blocked", "Task frozen", "Task waiting for you", "Approval waiting", "Goal suggested by Erlich",
	}, kinds[:9])
}

func TestRender_EveryStateOfTheLaneHasItsOwnSentence(t *testing.T) {
	resumes := noon.Add(2 * time.Hour)
	cases := map[standup.Lane]string{
		standup.LaneOpen:       "- The lane is open.",
		standup.LaneUsageLimit: "- The lane is paused by a usage limit. It resumes at 2026-11-27 14:00 +00:00.",
		standup.LaneLogin:      "- The lane is paused: the CLI needs a new login.",
		standup.LaneOwner:      "- The lane is paused, as you asked.",
		standup.LanePaused:     "- The lane is paused.",
	}
	for lane, want := range cases {
		facts := emptyFacts()
		facts.Usage = standup.Usage{Lane: lane, LaneResumes: resumes}

		_, body := standup.Render(facts)

		require.Equal(t, want, lastLine(section(body, "Usage")), lane)
	}
	facts := emptyFacts()
	facts.Usage = standup.Usage{Lane: standup.LaneUsageLimit}
	_, body := standup.Render(facts)
	require.Equal(t, "- The lane is paused by a usage limit.", lastLine(section(body, "Usage")))
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}

func bigFacts(goals, tasksEach, receiptsEach int) standup.Facts {
	facts := emptyFacts()
	for g := range goals {
		delivery := standup.Delivery{At: yesterday.Add(time.Duration(g) * time.Second), Goal: true, ID: fmt.Sprintf("goal-%04d", g), Title: fmt.Sprintf("Goal number %d", g), Branch: fmt.Sprintf("scv/goal-%04d", g), Landings: []standup.Landing{{Root: "api", PullRequest: fmt.Sprintf("https://github.com/acme/api/pull/%d", g)}}}
		for k := range tasksEach {
			shipped := standup.DeliveredTask{ID: fmt.Sprintf("task-%04d-%03d", g, k), Title: fmt.Sprintf("Task %d of goal %d", k, g)}
			for r := range receiptsEach {
				shipped.Receipts = append(shipped.Receipts, standup.Receipt{ID: fmt.Sprintf("sha256:%064x", g*1000000+k*1000+r), Gate: "clean", Passed: true})
			}
			delivery.Tasks = append(delivery.Tasks, shipped)
		}
		facts.Shipped = append(facts.Shipped, delivery)
	}
	return facts
}

func TestRender_ASectionOfMoreThanAHundredListsTheFirstHundredAndCountsTheRest(t *testing.T) {
	facts := bigFacts(150, 1, 1)
	for i := range 130 {
		facts.Decided = append(facts.Decided, standup.Decision{At: yesterday.Add(time.Duration(i) * time.Second), ID: fmt.Sprintf("decisions/2026-11-26-d%03d", i), Title: "Plan approved"})
	}

	_, body := standup.Render(facts)

	golden(t, "render_big.md", body)
	require.Equal(t, 100, strings.Count(section(body, "Shipped"), "\n- Goal "))
	require.Contains(t, section(body, "Shipped"), "\n- 50 more are not listed.\n")
	require.Contains(t, section(body, "Decided"), "\n- 30 more are not listed.\n")
	require.Contains(t, body, "Goal goal-0000:", "the oldest are the ones listed")
	require.NotContains(t, body, "Goal goal-0100:")
}

func TestRender_TwoThousandShippedGoalsStillMakeABodyTheVaultAccepts(t *testing.T) {
	facts := bigFacts(2000, 5, 6)

	_, body := standup.Render(facts)

	require.LessOrEqual(t, len(body), domain.MaxRecordBodyBytes)
	_, err := domain.ParseRecord(domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup", Status: "accepted", Author: "engine", Created: noon.Format(time.RFC3339), Updated: noon.Format(time.RFC3339), Body: body,
	})
	require.NoError(t, err)
	require.Contains(t, section(body, "Shipped"), "more are not listed.")
}

func TestRender_ADayTooHeavyForOneHundredLinesStepsTheCapDownUntilTheBodyFits(t *testing.T) {
	facts := bigFacts(40, 100, 12)

	_, once := standup.Render(facts)
	_, twice := standup.Render(facts)

	require.Equal(t, once, twice)
	require.LessOrEqual(t, len(once), domain.MaxRecordBodyBytes)
	require.Contains(t, section(once, "Shipped"), "more are not listed.")
	require.Contains(t, section(once, "Shipped"), "  - 95 more are not listed.")
	require.Contains(t, section(once, "Shipped"), ", and 7 more.", "12 receipts at the cap of 5")
	firstTask := strings.Split(section(once, "Shipped"), "\n")[2]
	require.Equal(t, 5, strings.Count(firstTask, "sha256:"), "only the cap's worth of receipt ids are written")
}

func TestRender_AGoalWithMoreThanAHundredTasksListsTheFirstHundredAndCountsTheRest(t *testing.T) {
	_, body := standup.Render(bigFacts(1, 150, 1))

	shipped := section(body, "Shipped")
	require.Equal(t, 100, strings.Count(shipped, "\n  - Task "))
	require.Contains(t, shipped, "\n  - 50 more are not listed.\n")
	require.NotContains(t, shipped, "\n- 50 more are not listed.")
}

func TestRender_AGoalIsListedBeforeATaskInProgressEvenWhenItsIDSortsAfter(t *testing.T) {
	facts := emptyFacts()
	facts.Progress = []standup.Progress{
		{ID: "a-task", Title: "A task", State: "active", Persona: "Dinesh", Attempt: 1},
		{Goal: true, ID: "z-goal", Title: "A goal", State: "running", Done: 1, Total: 2},
	}

	_, body := standup.Render(facts)

	lines := strings.Split(strings.TrimSpace(section(body, "In progress")), "\n")
	require.Len(t, lines, 2)
	require.True(t, strings.HasPrefix(lines[0], "- Goal z-goal"), lines[0])
	require.True(t, strings.HasPrefix(lines[1], "- Task a-task"), lines[1])
}

func TestRender_AReceiptIDOrGateLongerThanOneHundredCharactersIsCutAtOneHundred(t *testing.T) {
	long := strings.Repeat("a", 150)
	facts := emptyFacts()
	facts.Shipped = []standup.Delivery{{At: yesterday, ID: "task-5", Title: "Bump", Tasks: []standup.DeliveredTask{{ID: "task-5", Title: "Bump", Receipts: []standup.Receipt{{ID: long, Gate: long, Passed: true}}}}}}

	_, body := standup.Render(facts)

	shipped := section(body, "Shipped")
	require.Contains(t, shipped, "Receipts: "+strings.Repeat("a", 100)+" "+strings.Repeat("a", 100)+".")
	require.NotContains(t, shipped, strings.Repeat("a", 101))
}

func TestRender_AnObsidianCommentMarkerInAnyFieldIsBrokenUpSoNoPairSurvives(t *testing.T) {
	facts := emptyFacts()
	facts.Needs = []standup.Need{{Kind: standup.NeedApproval, ID: "a%%", Title: "title%%", Detail: "%%detail", Persona: "%%persona"}}
	facts.Progress = []standup.Progress{{ID: "task-1", Title: "%%", State: "active", Persona: "%%", Attempt: 1}}

	_, body := standup.Render(facts)

	require.NotContains(t, body, "%%")
	require.Contains(t, section(body, "Needs you"), "title% %")
}

func TestRender_TagCharactersAndInvisibleFormatCharactersInAFieldBecomeSpacesLikeAnyControlCharacter(t *testing.T) {
	payload := "\U000E0049\U000E0067\U000E006E\U000E006F\U000E0072\U000E0065\u200b\u2060\ufeff\u00ad\ufe0f\U000E0100\u034f\u115f\u1160\u3164\uffa0"
	facts := emptyFacts()
	facts.Needs = []standup.Need{{Kind: standup.NeedPlan, ID: "goal-b", Title: "Add search" + payload + "to the docs"}}

	_, body := standup.Render(facts)

	require.Contains(t, body, "- Approve the plan: Add search to the docs (goal goal-b).")
	for _, r := range body {
		require.False(t, r >= 0xE0000 && r <= 0xE007F || r == 0x200b || r == 0x2060 || r == 0xfeff || r == 0xad || unicode.Is(unicode.Variation_Selector, r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r), "%U", r)
	}
}
