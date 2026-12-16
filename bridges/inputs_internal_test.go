package bridges

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	inputRecord = "research/2026-11-28-survey-limiters"
	inputTask   = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a31"
	readerTask  = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a34"
)

type fakeBodies struct {
	entry  records.Content
	body   string
	err    error
	asked  []string
	secret string
}

func (f *fakeBodies) Body(_ context.Context, id string) (records.Content, error) {
	f.asked = append(f.asked, id)
	content := f.entry
	content.Body = f.body
	return content, f.err
}

type fakeRunDetails struct {
	events   map[string][]feed.Entry
	missing  map[string]bool
	asked    []string
	pageSize int
	err      error
}

func (f *fakeRunDetails) Detail(_ context.Context, runID string, after uint64, limit int) (run.RunDetail, error) {
	f.asked = append(f.asked, fmt.Sprintf("%s>%d", runID, after))
	if f.err != nil {
		return run.RunDetail{}, f.err
	}
	if f.missing[runID] {
		return run.RunDetail{}, domain.NotFound("run", domain.RunID(runID))
	}
	size := min(limit, f.pageSize)
	var page []feed.Entry
	more := false
	for _, e := range f.events[runID] {
		if e.Seq <= after {
			continue
		}
		if len(page) == size {
			more = true
			break
		}
		page = append(page, e)
	}
	return run.RunDetail{Events: page, More: more}, nil
}

func startedEntry(seq uint64, runID string) feed.Entry {
	return feed.Entry{Seq: seq, Event: domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: readerTask}, RunID: domain.RunID(runID)}}
}

func readEntries(seq uint64, useID, input string, isError bool) []feed.Entry {
	return []feed.Entry{
		{Seq: seq, Event: domain.ToolRequested{ToolUseID: useID, Tool: domain.RecordsReadTool, Input: input, Verdict: domain.VerdictAllow}},
		{Seq: seq + 1, Event: domain.ToolCompleted{ToolUseID: useID, IsError: isError}},
	}
}

func TestResearchInputs_BodyIsTheRecordOfTheDependencyAndNothingElse(t *testing.T) {
	input := domain.TaskInput{Task: inputTask, Record: inputRecord, Title: "Survey"}
	for name, test := range map[string]struct {
		entry records.Content
		err   error
		want  error
	}{
		"the published record":                    {entry: records.Content{Type: domain.RecordResearch, Item: inputTask}},
		"a record written for another task":       {entry: records.Content{Type: domain.RecordResearch, Item: "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99"}, want: domain.ErrNotFound},
		"a record the owner stripped of its item": {entry: records.Content{Type: domain.RecordResearch}, want: domain.ErrNotFound},
		"a note at that id":                       {entry: records.Content{Type: domain.RecordNote, Item: inputTask}, want: domain.ErrNotFound},
		"a decision at that id":                   {entry: records.Content{Type: domain.RecordDecision, Item: inputTask}, want: domain.ErrNotFound},
		"a vault that cannot find it":             {err: domain.NotFound("record", domain.RecordID(inputRecord)), want: domain.ErrNotFound},
	} {
		bodies := &fakeBodies{entry: test.entry, body: "the survey text", err: test.err}

		body, err := researchInputs{records: bodies}.Body(t.Context(), input)

		if test.want != nil {
			require.ErrorIs(t, err, test.want, name)
			require.Empty(t, body, name)
			continue
		}
		require.NoError(t, err, name)
		require.Equal(t, "the survey text", body, name)
		require.Equal(t, []string{inputRecord}, bodies.asked, name)
	}
}

func TestResearchInputs_ReadsAreTheSuccessfulReadsOfEveryRunOfTheTaskAndOfNoOtherRun(t *testing.T) {
	history := pagedHistory{entries: []feed.Entry{startedEntry(1, firstRunUUID), startedEntry(2, secondRunUUID), startedEntry(3, firstRunUUID)}}
	var first, second []feed.Entry
	first = append(first, readEntries(1, "u1", `{"id":"`+inputRecord+`"}`, false)...)
	first = append(first, readEntries(3, "u2", `{"id":"`+inputRecord+`","offset":4000}`, true)...)
	second = append(second, readEntries(1, "u3", `{"id":"`+inputRecord+`","offset":4000}`, false)...)
	runs := &fakeRunDetails{events: map[string][]feed.Entry{
		firstRunUUID: first, secondRunUUID: second,
		"99999999-9999-4999-8999-999999999999": readEntries(1, "u9", `{"id":"research/2026-11-28-stranger"}`, false),
	}, pageSize: 1000}

	reads, err := researchInputs{histories: history, runs: runs}.Reads(t.Context(), readerTask)

	require.NoError(t, err)
	require.Equal(t, []domain.RecordRead{{Record: inputRecord, Offset: 0}, {Record: inputRecord, Offset: 4000}}, reads)
	require.Equal(t, []string{firstRunUUID + ">0", secondRunUUID + ">0"}, runs.asked, "each run once, and no run the task never started")
}

func TestResearchInputs_ALongRunIsReadInPagesAndARunTheStoreForgotIsSkipped(t *testing.T) {
	history := pagedHistory{entries: []feed.Entry{startedEntry(1, firstRunUUID), startedEntry(2, secondRunUUID)}}
	var events []feed.Entry
	for seq := uint64(1); seq <= 6; seq++ {
		events = append(events, feed.Entry{Seq: seq, Event: domain.ToolCompleted{ToolUseID: "other"}})
	}
	events = append(events, readEntries(7, "u1", `{"id":"`+inputRecord+`","offset":8000}`, false)...)
	runs := &fakeRunDetails{events: map[string][]feed.Entry{firstRunUUID: events}, missing: map[string]bool{secondRunUUID: true}, pageSize: 3}

	reads, err := researchInputs{histories: history, runs: runs}.Reads(t.Context(), readerTask)

	require.NoError(t, err)
	require.Equal(t, []domain.RecordRead{{Record: inputRecord, Offset: 8000}}, reads)
}

func TestResearchInputs_AHistoryThatCannotBeReadIsAnErrorAndNeverAnEmptyAnswer(t *testing.T) {
	history := pagedHistory{entries: []feed.Entry{startedEntry(1, firstRunUUID)}}
	broken := errors.New("the log is gone")

	_, err := researchInputs{histories: history, runs: &fakeRunDetails{err: broken, pageSize: 1000}}.Reads(t.Context(), readerTask)

	require.ErrorIs(t, err, broken)
	_, err = researchInputs{histories: failingHistory{broken}, runs: &fakeRunDetails{pageSize: 1000}}.Reads(t.Context(), readerTask)
	require.ErrorIs(t, err, broken)
}

type failingHistory struct{ err error }

func (h failingHistory) TaskHistory(context.Context, domain.TaskID, uint64, int) ([]feed.Entry, error) {
	return nil, h.err
}

func TestResearchInputs_ARunStartedAfterAThousandEventsOfTheTaskIsStillFound(t *testing.T) {
	var entries []feed.Entry
	for seq := uint64(1); seq <= historyPage; seq++ {
		entries = append(entries, feed.Entry{Seq: seq, Event: domain.TaskNoted{TaskScope: domain.TaskScope{TaskID: readerTask}}})
	}
	entries = append(entries, startedEntry(historyPage+1, secondRunUUID))
	runs := &fakeRunDetails{events: map[string][]feed.Entry{secondRunUUID: readEntries(1, "u1", `{"id":"`+inputRecord+`"}`, false)}, pageSize: 1000}

	reads, err := researchInputs{histories: pagedHistory{entries: entries}, runs: runs}.Reads(t.Context(), readerTask)

	require.NoError(t, err)
	require.Equal(t, []domain.RecordRead{{Record: inputRecord, Offset: 0}}, reads)
}
