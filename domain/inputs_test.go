package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	inputTaskA = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	inputTaskB = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"
	inputTaskC = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a03"
	inputTaskD = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a04"
)

func goalTaskOf(t *testing.T, id string, deps []domain.TaskID, kind domain.TaskKind, role domain.Role, goal domain.GoalID) domain.Task {
	t.Helper()
	task, _, err := domain.CreateGoalTask(domain.TaskID(id), projectOf(t), goal, deps, role, kind, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)
	return task
}

func researchDone(t *testing.T, id string, record domain.RecordID) domain.Task {
	t.Helper()
	task := walkTask(t, goalTaskOf(t, id, nil, domain.KindResearch, domain.RoleResearcher, goalID(t)), domain.TaskStateVerified)
	done, events, err := task.Publish(record, at)
	return advance(t, done, events, err)
}

func TestTaskInputs_AreTheRecordsOfTheDoneResearchDependenciesInTheOrderOfTheDependencies(t *testing.T) {
	first := researchDone(t, inputTaskA, "research/2026-11-28-first")
	second := researchDone(t, inputTaskB, "research/2026-11-28-second")
	reader := goalTaskOf(t, inputTaskC, []domain.TaskID{inputTaskB, inputTaskA}, domain.KindCode, domain.RoleBuilder, goalID(t))

	inputs := reader.Inputs([]domain.Task{first, second, reader})

	require.Equal(t, []domain.TaskInput{
		{Task: inputTaskB, Record: "research/2026-11-28-second", Title: "Add rate limiting"},
		{Task: inputTaskA, Record: "research/2026-11-28-first", Title: "Add rate limiting"},
	}, inputs)
	require.Equal(t, []domain.RecordID{"research/2026-11-28-second", "research/2026-11-28-first"}, domain.InputRecords(inputs))
}

func TestTaskInputs_NothingElseIsAnInput(t *testing.T) {
	published := researchDone(t, inputTaskA, "research/2026-11-28-first")
	notDone := goalTaskOf(t, inputTaskB, nil, domain.KindResearch, domain.RoleResearcher, goalID(t))
	verified := walkTask(t, goalTaskOf(t, inputTaskD, nil, domain.KindResearch, domain.RoleResearcher, goalID(t)), domain.TaskStateVerified)
	code := goalTaskOf(t, "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a05", nil, domain.KindCode, domain.RoleBuilder, goalID(t))
	otherGoal := researchDoneInGoal(t, "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a06", "research/2026-11-28-elsewhere", "0f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	stranger := researchDone(t, "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a07", "research/2026-11-28-stranger")
	codeDone := walkTask(t, goalTaskOf(t, "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a09", nil, domain.KindCode, domain.RoleBuilder, goalID(t)), domain.TaskStateDone)
	documentDone := walkTask(t, goalTaskOf(t, "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a10", nil, domain.KindDocument, domain.RoleArchitect, goalID(t)), domain.TaskStateDone)
	cancelled := walkTask(t, goalTaskOf(t, "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a08", nil, domain.KindResearch, domain.RoleResearcher, goalID(t)), domain.TaskStateCancelled)
	listed := []domain.TaskID{inputTaskB, inputTaskD, "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a05", "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a06", "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a08", "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a09", "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a10", "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99"}
	reader := goalTaskOf(t, inputTaskC, listed, domain.KindCode, domain.RoleBuilder, goalID(t))

	inputs := reader.Inputs([]domain.Task{published, notDone, verified, code, otherGoal, stranger, cancelled, codeDone, documentDone, reader})

	require.Empty(t, inputs, "a research task that is not done, a code task that is not done and one that is, a document task that is done, another goal's task, a task the reader does not depend on, a cancelled task and an unknown id")
}

func researchDoneInGoal(t *testing.T, id string, record domain.RecordID, goal string) domain.Task {
	t.Helper()
	other, err := domain.ParseGoalID(goal)
	require.NoError(t, err)
	task := walkTask(t, goalTaskOf(t, id, nil, domain.KindResearch, domain.RoleResearcher, other), domain.TaskStateVerified)
	done, events, err := task.Publish(record, at)
	return advance(t, done, events, err)
}

func TestTaskInputs_AStandaloneTaskHasNoneAndTheDependencyOfAResearchTaskIsReadLikeAnyOther(t *testing.T) {
	first := researchDone(t, inputTaskA, "research/2026-11-28-first")
	later := goalTaskOf(t, inputTaskB, []domain.TaskID{inputTaskA}, domain.KindResearch, domain.RoleResearcher, goalID(t))

	require.Len(t, later.Inputs([]domain.Task{first, later}), 1)
	require.Empty(t, taskIn(t, domain.TaskStateReady).Inputs([]domain.Task{first}))
}

func TestFindInput_MatchesTheRecordIDExactlyAndNothingThatLooksLikeIt(t *testing.T) {
	inputs := []domain.TaskInput{{Task: inputTaskA, Record: "research/2026-11-28-first", Title: "First"}}

	found, ok := domain.FindInput(inputs, "research/2026-11-28-first")
	require.True(t, ok)
	require.Equal(t, domain.TaskID(inputTaskA), found.Task)
	for _, id := range []string{
		"", "research/2026-11-28-first-2", "research/2026-11-28-First", "RESEARCH/2026-11-28-first", "research/2026-11-28-first/", "research//2026-11-28-first",
		"research/../research/2026-11-28-first", "/research/2026-11-28-first", " research/2026-11-28-first", "research/2026-11-28-first ", "research/2026-11-28-first.md",
		"research/2026-11-28-first\x00", "research/2026-11-28-fir", "decisions/2026-11-28-first", "record:research/2026-11-28-first",
	} {
		_, ok := domain.FindInput(inputs, id)

		require.False(t, ok, "%q", id)
	}
}

func TestPageOfRecord_CutsFourThousandCharactersAtATimeNeverInsideACharacter(t *testing.T) {
	body := strings.Repeat("é", 9500)

	first, err := domain.PageOfRecord(body, 0)
	require.NoError(t, err)
	middle, err := domain.PageOfRecord(body, 4000)
	require.NoError(t, err)
	last, err := domain.PageOfRecord(body, 8000)
	require.NoError(t, err)

	require.Equal(t, domain.TextPage{Text: strings.Repeat("é", 4000), From: 0, To: 4000, Total: 9500}, first)
	require.False(t, first.Last())
	require.False(t, middle.Last())
	require.Equal(t, domain.TextPage{Text: strings.Repeat("é", 1500), From: 8000, To: 9500, Total: 9500}, last)
	require.True(t, last.Last())
	require.Equal(t, body, first.Text+middle.Text+last.Text, "the pages tile the body")
}

func TestPageOfRecord_AnOffsetMayStartAnywhereInsideTheRecordAndNowhereElse(t *testing.T) {
	body := strings.Repeat("a", 10)

	page, err := domain.PageOfRecord(body, 9)
	require.NoError(t, err)
	require.Equal(t, "a", page.Text)
	for _, offset := range []int{-1, 10, 11, 1 << 40} {
		_, err := domain.PageOfRecord(body, offset)

		require.ErrorIs(t, err, domain.ErrInvalid, "%d", offset)
	}
	empty, err := domain.PageOfRecord("", 0)
	require.NoError(t, err)
	require.True(t, empty.Last())
	_, err = domain.PageOfRecord("", 1)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestPageOfRecord_AFullPageEndsExactlyAtTheEndOfARecordOfThatLength(t *testing.T) {
	page, err := domain.PageOfRecord(strings.Repeat("a", 4000), 0)

	require.NoError(t, err)
	require.True(t, page.Last())
	_, err = domain.PageOfRecord(strings.Repeat("a", 4000), 4000)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func readEvents(tool string, verdict domain.Verdict, input string, isError bool, id string) []domain.Event {
	return []domain.Event{
		domain.ToolRequested{ToolUseID: id, Tool: tool, Input: input, Verdict: verdict},
		domain.ToolCompleted{ToolUseID: id, IsError: isError},
	}
}

func TestRecordReads_AreTheAllowedCallsOfTheToolThatSucceeded(t *testing.T) {
	const record = `"research/2026-11-28-first"`
	var events []domain.Event
	events = append(events, readEvents(domain.RecordsReadTool, domain.VerdictAllow, `{"id":`+record+`}`, false, "u1")...)
	events = append(events, readEvents(domain.RecordsReadTool, domain.VerdictAllow, `{"id":`+record+`,"offset":4000}`, false, "u2")...)
	events = append(events, readEvents(domain.RecordsReadTool, domain.VerdictAllow, `{"id":`+record+`,"offset":8000}`, true, "u3")...)
	events = append(events, readEvents(domain.RecordsReadTool, domain.VerdictDeny, `{"id":`+record+`,"offset":1}`, false, "u4")...)
	events = append(events, readEvents("mcp__scv__work_note", domain.VerdictAllow, `{"id":`+record+`,"offset":2}`, false, "u5")...)
	events = append(events, domain.ToolRequested{ToolUseID: "u6", Tool: domain.RecordsReadTool, Input: `{"id":` + record + `,"offset":3}`, Verdict: domain.VerdictAllow})
	events = append(events, domain.ToolCompleted{ToolUseID: "unknown", IsError: false})

	reads := domain.RecordReads(events)

	require.Equal(t, []domain.RecordRead{{Record: "research/2026-11-28-first", Offset: 0}, {Record: "research/2026-11-28-first", Offset: 4000}}, reads)
}

func TestRecordReads_ARegularSessionsReadCountsOnceTheCLIRanItAndAnAskedOneDoesNot(t *testing.T) {
	const record = `"research/2026-11-28-first"`
	var events []domain.Event
	events = append(events, readEvents(domain.RecordsReadTool, domain.VerdictLeftToRuntime, `{"id":`+record+`}`, false, "u1")...)
	events = append(events, readEvents(domain.RecordsReadTool, domain.VerdictAsk, `{"id":`+record+`,"offset":4000}`, false, "u2")...)
	events = append(events, domain.ToolRequested{ToolUseID: "u3", Tool: domain.RecordsReadTool, Input: `{"id":` + record + `,"offset":8000}`, Verdict: domain.VerdictLeftToRuntime})

	require.Equal(t, []domain.RecordRead{{Record: "research/2026-11-28-first", Offset: 0}}, domain.RecordReads(events))
}

func TestRecordReads_AnInputThatIsCutOrMalformedCountsForNothing(t *testing.T) {
	for name, input := range map[string]string{
		"cut":             `{"id":"research/2026-11-28-first","offs`,
		"not json":        `research/2026-11-28-first`,
		"no id":           `{"offset":0}`,
		"id not text":     `{"id":7}`,
		"id not a record": `{"id":"../etc/passwd"}`,
		"negative offset": `{"id":"research/2026-11-28-first","offset":-1}`,
		"fractional":      `{"id":"research/2026-11-28-first","offset":1.5}`,
		"offset as text":  `{"id":"research/2026-11-28-first","offset":"0"}`,
	} {
		events := readEvents(domain.RecordsReadTool, domain.VerdictAllow, input, false, "u1")

		require.Empty(t, domain.RecordReads(events), name)
	}
}

func TestReadInFull_NeedsEveryCharacterOfTheRecordToHaveBeenServed(t *testing.T) {
	const record = domain.RecordID("research/2026-11-28-first")
	read := func(offsets ...int) []domain.RecordRead {
		reads := make([]domain.RecordRead, len(offsets))
		for i, o := range offsets {
			reads[i] = domain.RecordRead{Record: record, Offset: o}
		}
		return reads
	}
	for name, test := range map[string]struct {
		length int
		reads  []domain.RecordRead
		full   bool
	}{
		"one page is the whole of a short record":     {3000, read(0), true},
		"a record of exactly one page":                {4000, read(0), true},
		"the first page only":                         {9000, read(0), false},
		"the pages one after the other":               {9000, read(0, 4000, 8000), true},
		"the pages in another order":                  {9000, read(8000, 0, 4000), true},
		"a gap between two pages":                     {9000, read(0, 5000), false},
		"overlapping pages":                           {9000, read(0, 3000, 7000), true},
		"a later page without the start":              {9000, read(4000, 8000), false},
		"the end alone":                               {9000, read(8000), false},
		"nothing read":                                {9000, nil, false},
		"an empty record is read by its first page":   {0, read(0), true},
		"an empty record with nothing read":           {0, nil, false},
		"another record's pages do not count":         {9000, append(read(0, 4000), domain.RecordRead{Record: "research/other", Offset: 8000}), false},
		"a page that starts past the reach is no use": {9000, read(0, 4001, 8000), false},
	} {
		require.Equal(t, test.full, domain.ReadInFull(test.length, test.reads, record), name)
	}
}

func TestParseRecordsReadInput_AcceptsAnIDAndAWholeNumberOffsetAndNothingElse(t *testing.T) {
	const id = `"research/2026-11-28-first"`
	for name, test := range map[string]struct {
		raw  string
		want domain.RecordsReadInput
	}{
		"an id":                    {`{"id":` + id + `}`, domain.RecordsReadInput{ID: "research/2026-11-28-first"}},
		"an offset of zero":        {`{"id":` + id + `,"offset":0}`, domain.RecordsReadInput{ID: "research/2026-11-28-first"}},
		"an offset":                {`{"id":` + id + `,"offset":4000}`, domain.RecordsReadInput{ID: "research/2026-11-28-first", Offset: 4000}},
		"the members in any order": {`{"offset":8000,"id":` + id + `}`, domain.RecordsReadInput{ID: "research/2026-11-28-first", Offset: 8000}},
		"white space":              {" {\n \"id\" : " + id + " , \"offset\" : 12 }\n", domain.RecordsReadInput{ID: "research/2026-11-28-first", Offset: 12}},
		"an id that names nothing": {`{"id":"not a record"}`, domain.RecordsReadInput{ID: "not a record"}},
	} {
		got, err := domain.ParseRecordsReadInput([]byte(test.raw))

		require.NoError(t, err, name)
		require.Equal(t, test.want, got, name)
	}
}

var refusedRecordsReadInputs = map[string]string{
	"a null offset":                    `{"id":"research/2026-11-28-first","offset":null}`,
	"a name in another case":           `{"id":"research/2026-11-28-first","Offset":4000}`,
	"the id in another case":           `{"ID":"research/2026-11-28-first"}`,
	"an exponent":                      `{"id":"research/2026-11-28-first","offset":4e3}`,
	"a fraction that is whole":         `{"id":"research/2026-11-28-first","offset":4000.0}`,
	"a fraction":                       `{"id":"research/2026-11-28-first","offset":1.5}`,
	"a negative offset":                `{"id":"research/2026-11-28-first","offset":-1}`,
	"a negative zero":                  `{"id":"research/2026-11-28-first","offset":-0}`,
	"a leading zero":                   `{"id":"research/2026-11-28-first","offset":01}`,
	"two zeros":                        `{"id":"research/2026-11-28-first","offset":00}`,
	"a plus sign":                      `{"id":"research/2026-11-28-first","offset":+1}`,
	"an offset as text":                `{"id":"research/2026-11-28-first","offset":"0"}`,
	"an offset as a bool":              `{"id":"research/2026-11-28-first","offset":true}`,
	"an offset that overflows":         `{"id":"research/2026-11-28-first","offset":99999999999999999999}`,
	"an offset past the largest int32": `{"id":"research/2026-11-28-first","offset":2147483648}`,
	"an unknown member":                `{"id":"research/2026-11-28-first","path":"/etc/passwd"}`,
	"the id twice":                     `{"id":"research/2026-11-28-first","id":"research/2026-11-28-other"}`,
	"the offset twice":                 `{"id":"research/2026-11-28-first","offset":0,"offset":4000}`,
	"no id":                            `{"offset":0}`,
	"an id that is null":               `{"id":null}`,
	"an id that is a number":           `{"id":7}`,
	"an id that is a list":             `{"id":["research/2026-11-28-first"]}`,
	"an empty object":                  `{}`,
	"null":                             `null`,
	"a list":                           `["research/2026-11-28-first"]`,
	"text":                             `"research/2026-11-28-first"`,
	"a cut input":                      `{"id":"research/2026-11-28-first","offs`,
	"nothing":                          ``,
}

func TestParseRecordsReadInput_RefusesEveryShapeThatTwoReadersCouldTakeDifferently(t *testing.T) {
	for name, raw := range refusedRecordsReadInputs {
		_, err := domain.ParseRecordsReadInput([]byte(raw))

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestRecordReads_CountsNoCallThatParseRecordsReadInputRefuses(t *testing.T) {
	for name, raw := range refusedRecordsReadInputs {
		events := readEvents(domain.RecordsReadTool, domain.VerdictAllow, raw, false, "u1")

		require.Empty(t, domain.RecordReads(events), name)
	}
}
