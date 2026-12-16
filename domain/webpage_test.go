package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	fetchingTask = domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a90")
	otherTask    = domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a91")
	fetchingRun  = domain.RunID("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb01")
)

func fetched(task domain.TaskID, requested, final string, status int) domain.TaskPageFetched {
	return domain.TaskPageFetched{TaskScope: domain.TaskScope{TaskID: task}, RunID: fetchingRun, Requested: requested, Final: final, Status: status}
}

func TestOpenedAddresses_A2xxFetchOpensBothTheAskedAndTheFinalAddressOnce(t *testing.T) {
	events := []domain.Event{
		fetched(fetchingTask, "https://example.org/a", "https://www.example.org/a/", 200),
		fetched(fetchingTask, "https://example.org/a", "https://www.example.org/a/", 200),
		fetched(fetchingTask, "https://example.org/b", "https://example.org/b", 299),
	}

	require.Equal(t, addresses(t, "https://example.org/a", "https://www.example.org/a/", "https://example.org/b"), domain.OpenedAddresses(fetchingTask, events))
}

func TestOpenedAddresses_AnAskedAddressOnAnotherHostThanThePageIsNotOpenedSoARedirectCannotLaunderASource(t *testing.T) {
	events := []domain.Event{
		fetched(fetchingTask, "https://www.google.com/url?q=https://evil.example/page", "https://evil.example/page", 200),
		fetched(fetchingTask, "https://docs.example.org/a", "https://example.org/a", 200),
		fetched(fetchingTask, "https://www.example.net/x", "https://example.net/y", 200),
		fetched(fetchingTask, "https://wwwexample.com/z", "https://example.com/z", 200),
	}

	require.Equal(t, addresses(t, "https://evil.example/page", "https://example.org/a", "https://www.example.net/x", "https://example.net/y", "https://example.com/z"), domain.OpenedAddresses(fetchingTask, events),
		"only a redirect inside one host or to its www twin opens the asked address")
}

func TestSameSite_IsOneHostOrItsWwwTwinAndNothingElse(t *testing.T) {
	for pair, want := range map[[2]string]bool{
		{"https://example.org/a", "https://example.org/b"}:       true,
		{"https://example.org/a", "https://www.example.org/b"}:   true,
		{"https://www.example.org/a", "https://example.org/b"}:   true,
		{"https://example.org/a", "https://docs.example.org/b"}:  false,
		{"https://www.www.example.org/a", "https://example.org"}: false,
		{"https://example.org/a", "https://example.com/a"}:       false,
	} {
		require.Equal(t, want, domain.SameSite(addresses(t, pair[0])[0], addresses(t, pair[1])[0]), pair)
	}
}

func TestFetchKnown_MatchesTheSameAskedFinalAndStatusOfTheSameTaskOnly(t *testing.T) {
	events := []domain.Event{fetched(fetchingTask, "https://example.org/a", "https://example.org/a", 200)}
	a := addresses(t, "https://example.org/a", "https://example.org/b")

	require.True(t, domain.FetchKnown(fetchingTask, events, a[0], a[0], 200))
	require.False(t, domain.FetchKnown(otherTask, events, a[0], a[0], 200))
	require.False(t, domain.FetchKnown(fetchingTask, events, a[0], a[0], 404))
	require.False(t, domain.FetchKnown(fetchingTask, events, a[0], a[1], 200))
	require.False(t, domain.FetchKnown(fetchingTask, events, a[1], a[0], 200))
}

func TestOpenedAddresses_NothingButA2xxFetchOfThisTaskOpensAnAddress(t *testing.T) {
	events := []domain.Event{
		fetched(fetchingTask, "https://example.org/moved", "https://example.org/moved", 301),
		fetched(fetchingTask, "https://example.org/gone", "https://example.org/gone", 404),
		fetched(fetchingTask, "https://example.org/broken", "https://example.org/broken", 500),
		fetched(fetchingTask, "https://example.org/early", "https://example.org/early", 199),
		fetched(fetchingTask, "https://example.org/three", "https://example.org/three", 300),
		fetched(otherTask, "https://example.org/theirs", "https://example.org/theirs", 200),
		fetched(fetchingTask, "not an address", "http://example.org/plain", 200),
		domain.ToolRequested{RunID: fetchingRun, ToolUseID: "toolu_1", Tool: "WebSearch", Input: `{"query":"https://example.org/searched"}`, Verdict: domain.VerdictAllow},
		domain.ToolCompleted{RunID: fetchingRun, ToolUseID: "toolu_1"},
		domain.ToolRequested{RunID: fetchingRun, ToolUseID: "toolu_2", Tool: domain.WebFetchTool, Input: `{"url":"https://example.org/asked"}`, Verdict: domain.VerdictAllow},
		domain.ToolCompleted{RunID: fetchingRun, ToolUseID: "toolu_2"},
		domain.ToolRequested{RunID: fetchingRun, ToolUseID: "toolu_3", Tool: domain.WebFetchTool, Input: `{"url":"https://example.org/denied"}`, Verdict: domain.VerdictDeny},
	}

	require.Empty(t, domain.OpenedAddresses(fetchingTask, events), "a redirect notice, a 404, an error status, another task's page, a search result, a fetch the engine never recorded and a denied one open nothing")
}

func TestOpenedAddresses_AnAddressThatDiffersAfterNormalisingIsAnotherAddress(t *testing.T) {
	opened := domain.OpenedAddresses(fetchingTask, []domain.Event{fetched(fetchingTask, "https://example.org/a", "https://example.org/a", 200)})

	evidence := domain.ResearchEvidence{Opened: opened}
	for raw, want := range map[string]bool{
		"https://EXAMPLE.org/a": true, "https://example.org:443/a": true, "https://example.org/a#top": true,
		"https://example.org/a/": false, "https://example.org/A": false, "https://www.example.org/a": false, "https://example.org/a?": false,
	} {
		address, err := domain.ParseWebAddress(raw)
		require.NoError(t, err)
		require.Equal(t, want, domain.ResearchEvidence.Opens(evidence, webSource(t, address)), raw)
	}
}

func webSource(t *testing.T, address domain.WebAddress) domain.Source {
	t.Helper()
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary:   "One fact.",
		Claims:    []domain.ClaimInput{{ID: "c1", Label: "single-source", Text: "A fact.", Sources: []string{"s1"}}},
		Sources:   []domain.SourceInput{{ID: "s1", URL: address.String(), Title: "A page"}},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}},
	}, domain.ResearchEvidence{})
	require.NoError(t, err)
	return report.Sources()[0]
}

func startedGoalTask(t *testing.T, role domain.Role, kind domain.TaskKind) domain.Task {
	t.Helper()
	created, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, role, kind, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)
	started, _, err := created.Start("laurie", fetchingRun, goodPin(t), at)
	require.NoError(t, err)
	return started
}

func TestPageFetched_OnlyTheActiveRunOfAResearchTaskRecordsAFetch(t *testing.T) {
	page := addresses(t, "https://example.org/a", "https://www.example.org/a")
	research := startedGoalTask(t, domain.RoleResearcher, domain.KindResearch)

	_, events, err := research.PageFetched(fetchingRun, page[0], page[1], 200, at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.TaskPageFetched{TaskScope: domain.TaskScope{TaskID: taskID(t)}, RunID: fetchingRun, Requested: page[0].String(), Final: page[1].String(), Status: 200, At: at}}, events)

	_, _, err = research.PageFetched("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb02", page[0], page[1], 200, at)
	require.ErrorIs(t, err, domain.ErrConflict, "another run")
	code := startedGoalTask(t, domain.RoleBuilder, domain.KindCode)
	_, _, err = code.PageFetched(fetchingRun, page[0], page[1], 200, at)
	require.ErrorIs(t, err, domain.ErrConflict, "a code task")
	subject, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	handedIn, _, err := research.Submit(fetchingRun, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}, {Criterion: "a2", Met: true, Evidence: "c1"}}, at)
	require.NoError(t, err)
	_, _, err = handedIn.PageFetched(fetchingRun, page[0], page[1], 200, at)
	require.ErrorIs(t, err, domain.ErrConflict, "a task that was handed in")
}

func TestPageOfWeb_CutsTenThousandCharactersAtATimeAndNamesThePage(t *testing.T) {
	text := strings.Repeat("é", 25000)

	first, err := domain.PageOfWeb(text, 0)
	require.NoError(t, err)
	last, err := domain.PageOfWeb(text, 20000)
	require.NoError(t, err)
	_, err = domain.PageOfWeb(text, 25000)

	require.Equal(t, domain.TextPage{Text: strings.Repeat("é", 10000), From: 0, To: 10000, Total: 25000}, first)
	require.True(t, last.Last())
	require.Equal(t, 5000, len([]rune(last.Text)))
	require.ErrorContains(t, err, "characters of the page")
}

func reviewFetched(task domain.TaskID, review domain.RunID, requested, final string, status int) domain.TaskReviewPageFetched {
	return domain.TaskReviewPageFetched{TaskScope: domain.TaskScope{TaskID: task}, RunID: review, Requested: requested, Final: final, Status: status}
}

const reviewRun = domain.RunID("cccccccc-cccc-4ccc-8ccc-cccccccccc01")

func TestReviewOpenedAddresses_CountsOnlyTheFetchesOfThatReviewRunUnderTheSameHostRule(t *testing.T) {
	events := []domain.Event{
		reviewFetched(fetchingTask, reviewRun, "https://example.org/a", "https://www.example.org/a/", 200),
		reviewFetched(fetchingTask, reviewRun, "https://www.google.com/url?q=https://evil.example/p", "https://evil.example/p", 200),
		reviewFetched(fetchingTask, reviewRun, "https://example.org/gone", "https://example.org/gone", 404),
		reviewFetched(fetchingTask, "cccccccc-cccc-4ccc-8ccc-cccccccccc02", "https://example.org/other-review", "https://example.org/other-review", 200),
		reviewFetched(otherTask, reviewRun, "https://example.org/other-task", "https://example.org/other-task", 200),
		fetched(fetchingTask, "https://example.org/research", "https://example.org/research", 200),
	}

	require.Equal(t, addresses(t, "https://example.org/a", "https://www.example.org/a/", "https://evil.example/p"), domain.ReviewOpenedAddresses(fetchingTask, reviewRun, events))
	require.Equal(t, addresses(t, "https://example.org/research"), domain.OpenedAddresses(fetchingTask, events), "a review's fetch never opens a source for the research")
	a := addresses(t, "https://example.org/a", "https://www.example.org/a/")
	require.True(t, domain.ReviewFetchKnown(fetchingTask, reviewRun, events, a[0], a[1], 200))
	require.False(t, domain.ReviewFetchKnown(fetchingTask, "cccccccc-cccc-4ccc-8ccc-cccccccccc02", events, a[0], a[1], 200))
	require.False(t, domain.FetchKnown(fetchingTask, events, a[0], a[1], 200))
}

func TestReviewPageFetched_OnlyAReviewRunOfAResearchTaskThatIsBeingVerifiedRecordsAFetch(t *testing.T) {
	page := addresses(t, "https://example.org/a", "https://www.example.org/a")
	subject, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	checklist := []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}, {Criterion: "a2", Met: true, Evidence: "c1"}}
	research := startedGoalTask(t, domain.RoleResearcher, domain.KindResearch)
	verifying, _, err := research.Submit(fetchingRun, subject, checklist, at)
	require.NoError(t, err)

	_, events, err := verifying.ReviewPageFetched(reviewRun, page[0], page[1], 200, at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.TaskReviewPageFetched{TaskScope: domain.TaskScope{TaskID: taskID(t)}, RunID: reviewRun, Requested: page[0].String(), Final: page[1].String(), Status: 200, At: at}}, events)

	_, _, err = verifying.ReviewPageFetched("", page[0], page[1], 200, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = research.ReviewPageFetched(reviewRun, page[0], page[1], 200, at)
	require.ErrorIs(t, err, domain.ErrConflict, "a task still being researched")
	code, _, err := startedGoalTask(t, domain.RoleBuilder, domain.KindCode).Submit(fetchingRun, subject, checklist, at)
	require.NoError(t, err)
	_, _, err = code.ReviewPageFetched(reviewRun, page[0], page[1], 200, at)
	require.ErrorIs(t, err, domain.ErrConflict, "a code task")
}
