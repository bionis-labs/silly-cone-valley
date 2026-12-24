package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSessionToolsGuidance_PointsToSchedulesOnlyWhenTheRunCanMakeThem(t *testing.T) {
	const line = "make it with mcp__scv__schedule_save; the watch-and-schedule skill says how."

	require.Contains(t, domain.SessionToolsGuidance([]string{"mcp__scv__schedule_save"}), line)
	require.NotContains(t, domain.SessionToolsGuidance([]string{"mcp__scv__memory_save"}), "schedule_save")
}
