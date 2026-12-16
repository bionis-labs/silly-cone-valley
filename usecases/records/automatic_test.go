package records_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const automatic = "Approved automatically by Erlich: 2 items, sizes M S, rule: project auto-approval"

func TestRenderDecision_AnAutomaticApprovalSaysByWhichRuleAndThatTheEngineApproved(t *testing.T) {
	in := decision()
	in.Automatic = automatic

	body := records.RenderDecision(in)
	in.FromLog = true
	fromLog := records.RenderDecision(in)

	require.True(t, strings.HasPrefix(body, automatic+". The engine approved this plan on 2026-11-27 12:04 +00:00, once its hold had ended with nobody stopping it. erlich proposed it.\n\n## Goal"), body)
	require.NotContains(t, body, "The owner approved")
	require.True(t, strings.HasPrefix(fromLog, automatic+". The engine approved this plan on 2026-11-27 12:04 +00:00, once its hold had ended with nobody stopping it. This decision was written at start"), fromLog)
}

func TestWriteDecision_AnAutomaticApprovalIsDecidedByTheEngineAndStillAuthoredByTheHost(t *testing.T) {
	in := decision()
	in.Automatic = automatic

	view, written, err := records.New(newVault(), &history{}, clock()).WriteDecision(t.Context(), in)

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "engine", view.DecidedBy)
	require.Equal(t, "erlich", view.Author)
	require.Contains(t, view.Body, automatic)
}
