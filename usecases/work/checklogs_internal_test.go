package work

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestPromptOf_ABuilderReadsTheFailedCheckLogsOfTheGoal(t *testing.T) {
	logs := domain.CheckLogsOf([]domain.PullCheck{{Name: "test", Log: "boom at x.go:3"}})

	prompt := promptOf(domain.Task{}, domain.Project{}, nil, startBrief{checkLogs: logs}, nil)

	require.Contains(t, prompt, "boom at x.go:3")
}
