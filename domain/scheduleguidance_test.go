package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSessionToolsGuidance_PointsToSchedulesOnlyWhenTheRunCanMakeThem(t *testing.T) {
	const line = "make it with mcp__scv__schedule_save; the watch-and-schedule skill says how. Every schedule repeats. For something that happens once, tell the owner it cannot be scheduled yet."

	require.Contains(t, domain.SessionToolsGuidance([]string{"mcp__scv__schedule_save"}), line)
	require.NotContains(t, domain.SessionToolsGuidance([]string{"mcp__scv__memory_save"}), "schedule_save")
}

func TestSessionToolsGuidance_SaysTheHostsChatNeedsNoProjectOnlyWhenTheRunCanMakeOne(t *testing.T) {
	const line = "Your chat needs no project: answer general questions here. When the owner wants a new project, or to change what one works in, do it yourself with your shell, mcp__scv__project_add and mcp__scv__project_change; the set-up-a-project skill says how."

	require.Contains(t, domain.SessionToolsGuidance([]string{"mcp__scv__project_add"}), line)
	require.NotContains(t, domain.SessionToolsGuidance([]string{"mcp__scv__schedule_save"}), "project_add")
}

func TestSessionToolsGuidance_SaysTheHostChangesTheAppOnlyWhenTheRunCan(t *testing.T) {
	const line = "do it yourself with mcp__scv__app_change; the run-the-app skill says how."

	require.Contains(t, domain.SessionToolsGuidance([]string{"mcp__scv__app_change"}), line)
	require.NotContains(t, domain.SessionToolsGuidance([]string{"mcp__scv__project_add"}), "app_change")
}
