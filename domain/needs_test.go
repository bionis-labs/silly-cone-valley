package domain_test

import (
	"strings"
	"testing"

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
