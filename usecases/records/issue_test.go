package records_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func TestWriteDecision_AnIssueGoalIsNamedByItsIssueAndQuotesTheBriefAsMarkedData(t *testing.T) {
	in := decision()
	in.Issue = domain.IssueRef{Repo: "o/r", Number: 7}

	view, written, err := records.New(newVault(), &history{}, clock()).WriteDecision(t.Context(), in)

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "Plan approved: GitHub issue o/r#7", view.Title)
	require.Regexp(t, `(?s)> ===== ISSUE \w+ BEGIN =====\n> Add a rate limit to the public API\n.*> ===== ISSUE \w+ END =====`, records.RenderDecision(in))
}
