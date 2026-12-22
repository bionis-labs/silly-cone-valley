package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func needKeys(needs []domain.Need) []string {
	keys := make([]string, 0, len(needs))
	for _, need := range needs {
		keys = append(keys, need.Key)
	}
	return keys
}

func TestNeedsOf_ANamedPersonaIsInTheLineAndAnUnknownOneIsLeftOut(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{Approvals: []domain.NeedApprovalFact{{ID: "a1", Persona: "  Richard "}, {ID: "a2"}, {ID: "a3", Persona: strings.Repeat("é", 100)}}})

	require.Equal(t, "Richard is waiting for your approval.", needs[0].Detail)
	require.Equal(t, "A request is waiting for your approval.", needs[1].Detail)
	require.Equal(t, strings.Repeat("é", 40)+" is waiting for your approval.", needs[2].Detail)
}

func TestNeedsOf_WhatTheInboxDoesNotCountIsNotANeed(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{
		Tasks: []domain.NeedTaskFact{
			{ID: "in-a-goal", State: "verified", GoalID: "g1"},
			{ID: "running", State: "active", GoalID: "g1"},
		},
		Goals: []domain.NeedGoalFact{
			{ID: "g1", State: "running", TaskIDs: []string{"in-a-goal", "running"}},
			{ID: "held", State: "proposed", Held: true},
			{ID: "thinking", State: "planning"},
			{ID: "done", State: "shipped"},
			{ID: "cancelled-and-clean", State: "cancelled", TaskIDs: []string{"gone"}},
		},
		Rooms: []domain.NeedRoomFact{
			{ID: "owner-closed", State: "closed", TaskID: "running"},
			{ID: "talking", State: "open"},
			{ID: "of-a-task", State: "escalated", TaskID: "running", Attempt: 1},
		},
		Lane: domain.NeedLaneFact{Paused: true, Reason: "owner"},
	})

	require.Empty(t, needs)
}

func TestNeedsOf_ATaskWhoseWaitIsAnEscalatedRoomOfThisAttemptIsTheRoomNotTheTask(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{
		Tasks: []domain.NeedTaskFact{{ID: "t1", WaitingNeedsYou: true, Attempts: 2}, {ID: "t2", WaitingNeedsYou: true, Attempts: 2}, {ID: "t3", Attention: "blocked", WaitingNeedsYou: true, Attempts: 2}},
		Rooms: []domain.NeedRoomFact{{ID: "r1", State: "escalated", TaskID: "t1", Attempt: 2}, {ID: "old", State: "escalated", TaskID: "t2", Attempt: 1}, {ID: "r3", State: "escalated", TaskID: "t3", Attempt: 2}},
	})

	require.Equal(t, []string{"room:r1", "task:t2", "task:t3"}, needKeys(needs))
	require.Equal(t, domain.NeedRoom, needs[0].Kind)
	require.Equal(t, "#/rooms/r1", needs[0].Href)
}

func TestNeedsOf_ACardWhosePushWaitsForConfirmationIsOneNeedTheConfirmation(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{
		Approvals:     []domain.NeedApprovalFact{{ID: "push", Persona: "Dinesh"}, {ID: "read", Persona: "Dinesh"}},
		Confirmations: []domain.NeedConfirmationFact{{ID: "c1", Persona: "Dinesh", Card: "push"}, {ID: "c2"}},
	})

	require.Equal(t, []string{"approval:read", "confirmation:c1", "confirmation:c2"}, needKeys(needs))
}

func TestNeedsOf_AKeyChangesWhenTheNeedIsAnotherOneOfTheSameGoal(t *testing.T) {
	proposed := domain.NeedsOf(domain.NeedFacts{Goals: []domain.NeedGoalFact{{ID: "g1", State: "proposed"}}})
	shipping := domain.NeedsOf(domain.NeedFacts{Goals: []domain.NeedGoalFact{{ID: "g1", State: "ready_to_ship"}}})

	require.Equal(t, []string{"goal:g1:plan"}, needKeys(proposed))
	require.Equal(t, []string{"goal:g1:ship"}, needKeys(shipping))
}

func TestNeedsOf_NoBodyCarriesTextFromAGoalATaskACommandOrAFile(t *testing.T) {
	const marker = "RM-RF-SECRET"
	facts := domain.NeedFacts{
		Approvals:       []domain.NeedApprovalFact{{ID: marker + "-approval"}},
		Goals:           []domain.NeedGoalFact{{ID: marker + "-goal", State: "proposed"}, {ID: marker + "-fail", State: "planning", Problem: marker}},
		Tasks:           []domain.NeedTaskFact{{ID: marker + "-task", Attention: "frozen"}},
		Rooms:           []domain.NeedRoomFact{{ID: marker + "-room", State: "escalated"}},
		HireRoles:       []string{marker},
		BlockedRuntimes: []domain.RuntimeKind{domain.RuntimeClaude},
	}

	for _, need := range domain.NeedsOf(facts) {
		notice := domain.NoticeOf([]domain.Need{need})
		require.NotContains(t, notice.Title+notice.Body, marker, need.Key)
	}
	require.NotContains(t, domain.NoticeOf(domain.NeedsOf(facts)).Body, marker)
}

func TestNeedsOf_AShipOrApproveConfirmationIsCountedByItsGoalOrTask(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{
		Goals: []domain.NeedGoalFact{{ID: "g1", State: "ready_to_ship"}},
		Confirmations: []domain.NeedConfirmationFact{
			{ID: "c1", Command: "goal.ship"},
			{ID: "c2", Command: "task.approve"},
			{ID: "c3", Command: "project.set_auto_approval"},
			{ID: "c4", Command: "approval.decide", Card: "a1"},
		},
	})

	require.ElementsMatch(t, []string{"goal:g1:ship", "confirmation:c3", "confirmation:c4"}, needKeys(needs))
}

func TestNeedsOf_AGitHubEventIsAGitHubNeedWithItsLineMinusTheAddressAndTheSettingsRoute(t *testing.T) {
	line := `Dani approved o/r#7 "Add it" (https://github.com/o/r/pull/7)`
	needs := domain.NeedsOf(domain.NeedFacts{GitHub: []domain.NeedGitHubFact{{Key: "github:approved:https://github.com/o/r/pull/7:1", Line: line, Address: "https://github.com/o/r/pull/7"}}})

	require.Equal(t, []domain.Need{{Key: "github:approved:https://github.com/o/r/pull/7:1", Kind: domain.NeedGitHub, Detail: `Dani approved o/r#7 "Add it"`, Href: "#/settings"}}, needs)
}

func TestNeedsOf_TheNoticeOfGitHubEventsSaysUpdatesAndTheOwnerCanSwitchTheKindOff(t *testing.T) {
	one := domain.Need{Key: "github:a", Kind: domain.NeedGitHub, Detail: "Dani approved o/r#7", Href: "#/settings"}
	two := domain.Need{Key: "github:b", Kind: domain.NeedGitHub, Detail: "Dani commented on o/r#7", Href: "#/settings"}

	single := domain.NoticeOf([]domain.Need{one})
	require.Equal(t, "GitHub activity", single.Title)
	require.Equal(t, "Dani approved o/r#7", single.Body)
	require.Equal(t, "2 updates waiting.", domain.NoticeOf([]domain.Need{one, two}).Body)
	require.Equal(t, "1 task, 1 update waiting.", domain.NoticeOf([]domain.Need{one, {Key: "task:t", Kind: domain.NeedTask}}).Body)

	off, err := domain.NewNotifyPrefs([]string{"github"}, "")
	require.NoError(t, err)
	require.False(t, off.Wants(domain.NeedGitHub))
	require.True(t, off.Wants(domain.NeedTask))
}

func TestNeedsOf_DoneFactsBecomeDoneNeeds(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{Done: []domain.NeedDoneFact{
		{Key: "done:g1", Line: "Fix\u202e the login\n was pushed.", Href: "#/goals/g1"},
		{Key: "done:g2:push-failed", Line: "Add search could not be pushed.", Href: "#/goals/g2"},
	}})

	require.Equal(t, []domain.Need{
		{Key: "done:g1", Kind: domain.NeedDone, Detail: "Fix the login was pushed.", Href: "#/goals/g1"},
		{Key: "done:g2:push-failed", Kind: domain.NeedDone, Detail: "Add search could not be pushed.", Href: "#/goals/g2"},
	}, needs)
}

func TestNoticeOf_OneDoneNeedTitlesGoalUpdate(t *testing.T) {
	one := domain.Need{Key: "done:g1", Kind: domain.NeedDone, Detail: "Fix the login was pushed.", Href: "#/goals/g1"}
	two := domain.Need{Key: "done:g2", Kind: domain.NeedDone, Detail: "Add search was pushed.", Href: "#/goals/g2"}

	single := domain.NoticeOf([]domain.Need{one})
	require.Equal(t, "Goal update", single.Title)
	require.Equal(t, "Fix the login was pushed.", single.Body)
	require.Equal(t, "#/goals/g1", single.Href)
	require.Equal(t, "2 goal updates waiting.", domain.NoticeOf([]domain.Need{one, two}).Body)
	require.Equal(t, "1 task, 1 goal update waiting.", domain.NoticeOf([]domain.Need{one, {Key: "task:t", Kind: domain.NeedTask}}).Body)

	prefs, err := domain.NewNotifyPrefs(nil, "")
	require.NoError(t, err)
	require.True(t, prefs.Wants(domain.NeedDone), "a new kind is on until the owner switches it off")
}

func TestNeedsOf_BriefFactIsABriefNeed(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{Brief: []domain.NeedDoneFact{
		{Key: "brief:2026-12-22", Line: "Your morning brief is ready.", Href: "#/brief"},
	}})

	require.Equal(t, []domain.Need{
		{Key: "brief:2026-12-22", Kind: domain.NeedBrief, Detail: "Your morning brief is ready.", Href: "#/brief"},
	}, needs)
}

func TestNoticeOf_BriefTitle(t *testing.T) {
	one := domain.Need{Key: "brief:2026-12-22", Kind: domain.NeedBrief, Detail: "Your morning brief is ready.", Href: "#/brief"}
	two := domain.Need{Key: "brief:2026-12-23", Kind: domain.NeedBrief, Detail: "Your morning brief is ready.", Href: "#/brief"}

	single := domain.NoticeOf([]domain.Need{one})
	require.Equal(t, "Morning brief", single.Title)
	require.Equal(t, "Your morning brief is ready.", single.Body)
	require.Equal(t, "#/brief", single.Href)
	require.Equal(t, "2 morning briefs waiting.", domain.NoticeOf([]domain.Need{one, two}).Body)
	require.Equal(t, "1 task, 1 morning brief waiting.", domain.NoticeOf([]domain.Need{one, {Key: "task:t", Kind: domain.NeedTask}}).Body)
}

func TestNotifier_BriefKindCanBeSwitchedOff(t *testing.T) {
	on, err := domain.NewNotifyPrefs(nil, "")
	require.NoError(t, err)
	require.True(t, on.Wants(domain.NeedBrief), "a new kind is on until the owner switches it off")

	off, err := domain.NewNotifyPrefs([]string{"brief"}, "")
	require.NoError(t, err)
	notifier := domain.NewNotifier()
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	_, posted := notifier.Step(now, nil, off)
	require.False(t, posted)

	brief := domain.Need{Key: "brief:2026-12-22", Kind: domain.NeedBrief, Detail: "Your morning brief is ready.", Href: "#/brief"}
	_, posted = notifier.Step(now.Add(time.Minute), []domain.Need{brief}, off)
	require.False(t, posted, "the switch holds a brief back")
}

func TestNeedsOf_ACardAndItsConfirmationCarryWhenTheCardExpires(t *testing.T) {
	expires := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	needs := domain.NeedsOf(domain.NeedFacts{
		Approvals:     []domain.NeedApprovalFact{{ID: "a1", ExpiresAt: expires}, {ID: "a2", ExpiresAt: expires.Add(time.Hour)}},
		Confirmations: []domain.NeedConfirmationFact{{ID: "c1", Card: "a2", Command: "git.push"}, {ID: "c2", Command: "git.push"}},
	})

	byKey := map[string]time.Time{}
	for _, need := range needs {
		byKey[need.Key] = need.Expires
	}
	require.Equal(t, map[string]time.Time{"approval:a1": expires, "confirmation:c1": expires.Add(time.Hour), "confirmation:c2": {}}, byKey)
}

func TestNeedsOf_AChangeToAGoalWaitsUntilItIsReadOrHeld(t *testing.T) {
	of := func(goal domain.NeedGoalFact) []domain.Need {
		return domain.NeedsOf(domain.NeedFacts{Goals: []domain.NeedGoalFact{goal}})
	}

	require.Equal(t, []domain.Need{{Key: "goal:g1:amendment", Kind: domain.NeedPlan, Detail: "A change to a running goal is ready for you to read.", Href: "#/goals/g1"}}, of(domain.NeedGoalFact{ID: "g1", State: "running", Amendment: true}))
	require.Empty(t, of(domain.NeedGoalFact{ID: "g1", State: "running", Amendment: true, Held: true}))
	require.Equal(t, []string{"goal:g1:amendment"}, needKeys(of(domain.NeedGoalFact{ID: "g1", State: "ready_to_ship", Amendment: true})))
	require.Equal(t, []string{"goal:g1:ship"}, needKeys(of(domain.NeedGoalFact{ID: "g1", State: "ready_to_ship", Amendment: true, Held: true})))
	require.Equal(t, []string{"goal:g1:ship"}, needKeys(of(domain.NeedGoalFact{ID: "g1", State: "ready_to_ship"})))
}

func TestNeedsOf_ASuggestedGoalAndANoteAreNeeds(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{Suggestions: []string{"s1"}, Notes: []domain.NeedNoteFact{{ID: "n1", Persona: " Richard "}, {ID: "n2"}}})

	require.Equal(t, []domain.Need{
		{Key: "suggestion:s1", Kind: domain.NeedSuggestion, Detail: "The host suggests a goal.", Href: "#/inbox"},
		{Key: "note:n1", Kind: domain.NeedNote, Detail: "Richard has a note for you to accept.", Href: "#/inbox"},
		{Key: "note:n2", Kind: domain.NeedNote, Detail: "A note waits for you to accept.", Href: "#/inbox"},
	}, needs)
}

func TestNoticeOf_SuggestionsAndNotes(t *testing.T) {
	suggestions := domain.NeedsOf(domain.NeedFacts{Suggestions: []string{"s1", "s2"}})
	notes := domain.NeedsOf(domain.NeedFacts{Notes: []domain.NeedNoteFact{{ID: "n1"}}})

	require.Equal(t, "A suggested goal", domain.NoticeOf(suggestions[:1]).Title)
	require.Equal(t, "A note to accept", domain.NoticeOf(notes).Title)
	summary := domain.NoticeOf(append(suggestions, notes...))
	require.Equal(t, "3 things need you", summary.Title)
	require.Equal(t, "2 suggested goals, 1 note waiting.", summary.Body)
}
