package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var progressAt = time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)

func progressItems(states ...domain.ProgressState) []domain.ProgressItem {
	items := make([]domain.ProgressItem, len(states))
	for i, state := range states {
		items[i] = domain.ProgressItem{Text: "Step " + string(rune('A'+i)), State: state}
	}
	return items
}

func TestParseProgressItems_KeepsOneToTwentyTrimmedOneLineItemsInAKnownState(t *testing.T) {
	got, err := domain.ParseProgressItems([]domain.ProgressItem{{Text: "  Write the cache tests ", State: "doing"}, {Text: strings.Repeat("é", 120), State: "blocked"}})
	require.NoError(t, err)
	require.Equal(t, []domain.ProgressItem{{Text: "Write the cache tests", State: domain.ProgressDoing}, {Text: strings.Repeat("é", 120), State: domain.ProgressBlocked}}, got)

	twenty := progressItems(make([]domain.ProgressState, 20)...)
	for i := range twenty {
		twenty[i].State = domain.ProgressPending
	}
	_, err = domain.ParseProgressItems(twenty)
	require.NoError(t, err)

	for name, items := range map[string][]domain.ProgressItem{
		"no items":       nil,
		"21 items":       append(twenty, domain.ProgressItem{Text: "One more", State: "pending"}),
		"an empty text":  {{Text: "   ", State: "pending"}},
		"121 characters": {{Text: strings.Repeat("x", 121), State: "pending"}},
		"a line break":   {{Text: "First\nSecond", State: "pending"}},
		"a return":       {{Text: "First\rSecond", State: "pending"}},
		"a NUL":          {{Text: "Fi\x00rst", State: "pending"}},
		"broken UTF-8":   {{Text: "Fi\xffrst", State: "pending"}},
		"an odd state":   {{Text: "First", State: "started"}},
		"no state":       {{Text: "First"}},
	} {
		_, err := domain.ParseProgressItems(items)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestProgress_TheToolAnswersWithACountByStateAndNothingElse(t *testing.T) {
	list := domain.Progress{Items: progressItems(domain.ProgressPending, domain.ProgressDone, domain.ProgressDoing, domain.ProgressPending, domain.ProgressDone, domain.ProgressPending)}
	require.Equal(t, "Kept 6 items: 2 done, 1 doing, 3 pending.", list.KeptText())
	require.Equal(t, "Kept 1 item: 1 blocked.", domain.Progress{Items: progressItems(domain.ProgressBlocked)}.KeptText())
}

func TestProgressAfter_AListGoesOnItsTaskOrOnThePersonaAndANewConversationOrASendHomeClearsThePersonas(t *testing.T) {
	items := progressItems(domain.ProgressDone, domain.ProgressDoing)

	mark, ok := domain.ProgressAfter(domain.ProgressSet{PersonaID: "dinesh", RunID: "run-1", TaskID: "task-1", Items: items, At: progressAt})
	require.True(t, ok)
	require.Equal(t, domain.ProgressMark{Task: "task-1", List: domain.Progress{Items: items, Run: "run-1", At: progressAt}}, mark)

	mark, ok = domain.ProgressAfter(domain.ProgressSet{PersonaID: "dinesh", RunID: "run-2", Items: items, At: progressAt})
	require.True(t, ok)
	require.Equal(t, domain.ProgressMark{Persona: "dinesh", List: domain.Progress{Items: items, Run: "run-2", At: progressAt}}, mark)

	for _, e := range []domain.Event{domain.ConversationEnded{PersonaID: "dinesh", Session: "s-1", At: progressAt}, domain.PersonaDismissed{PersonaID: "dinesh", At: progressAt}} {
		mark, ok := domain.ProgressAfter(e)
		require.True(t, ok, e.EventName())
		require.Equal(t, domain.ProgressMark{Persona: "dinesh"}, mark, e.EventName())
		require.False(t, mark.List.Kept())
	}

	_, ok = domain.ProgressAfter(domain.PersonaRehired{PersonaID: "dinesh", At: progressAt})
	require.False(t, ok)
}

func TestProgressSet_TheEventHoldsItsOwnCopyOfTheItems(t *testing.T) {
	items := progressItems(domain.ProgressDoing)
	set := domain.ProgressSet{PersonaID: "dinesh", RunID: "run-1", Items: items, At: progressAt}
	list := set.List()
	items[0].Text = "changed"
	require.Equal(t, "Step A", list.Items[0].Text)
	require.Equal(t, "progress.set", set.EventName())
	require.Equal(t, progressAt, set.OccurredAt())
}

func TestProgressSection_AModelReadsBackItsOwnLastListBetweenMarkersThatCarryTheRunID(t *testing.T) {
	require.Empty(t, domain.ProgressSection("run-2", domain.Progress{}))
	list := domain.Progress{Run: "run-1", At: progressAt, Items: []domain.ProgressItem{
		{Text: "Read the store", State: domain.ProgressDone},
		{Text: "Write the cache tests", State: domain.ProgressDoing},
		{Text: "Wire the cache", State: domain.ProgressPending},
		{Text: "Ask about eviction", State: domain.ProgressBlocked},
	}}
	require.Equal(t, "===== CHECKLIST run-2 BEGIN =====\n"+
		"Your checklist when you stopped:\n"+
		"- [done] Read the store\n"+
		"- [doing] Write the cache tests\n"+
		"- [pending] Wire the cache\n"+
		"- [blocked] Ask about eviction\n"+
		"Keep it with mcp__scv__task_progress: each call replaces the whole list.\n"+
		"===== CHECKLIST run-2 END =====", domain.ProgressSection("run-2", list))
}

func TestKeepsChecklist_OnlyARunThatWasIssuedTheToolKeepsAChecklist(t *testing.T) {
	require.False(t, domain.KeepsChecklist([]string{"mcp__scv__owner_ask", "mcp__scv__review_verdict"}))
	require.True(t, domain.KeepsChecklist([]string{"mcp__scv__work_submit", "mcp__scv__task_progress"}))
}
