package handoff_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
)

func TestPrompt_TheGoalOfAnIssueIsMarkedData(t *testing.T) {
	detail := ready()
	detail.Goal.Issue = domain.IssueRef{Repo: "o/r", Number: 7}

	text := handoff.Prompt(detail)

	require.Regexp(t, `===== ISSUE \w+ BEGIN =====\nTurn the Lovable PoC into an internal tool, in Spanish\n===== ISSUE \w+ END =====`, text)
}
