package codexcli

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestFailureStatus_ACodexErrorInfoOfAQuotaIsAUsageLimitAndUnauthorizedIsASignInFailure(t *testing.T) {
	for _, info := range limitInfos {
		got := failureStatus("You have reached your limit.", info)
		require.Len(t, got, 1, info)
		require.Equal(t, run.StatusUsageLimit, got[0].(run.Status).Kind, info)
	}
	got := failureStatus("Please sign in.", "unauthorized")
	require.Equal(t, run.StatusAuthFailed, got[0].(run.Status).Kind)
	require.Empty(t, failureStatus("The model is overloaded.", "serverOverloaded"))
}

func TestErrorInfo_ReadsTheStructuredCodexErrorInfoOfATurnError(t *testing.T) {
	require.Equal(t, "usageLimitExceeded", errorInfo([]byte(`{"message":"x","codexErrorInfo":"usageLimitExceeded"}`)))
	require.Empty(t, errorInfo([]byte(`{"message":"x","codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":500}}}`)))
	require.Empty(t, errorInfo(nil))
}

func TestLimitStatus_AReachedLimitTypeIsAUsageLimitAndAnOpenWindowIsOnlyAReading(t *testing.T) {
	open := limitStatus([]byte(`{"rateLimits":{"primary":{"usedPercent":12.5,"windowDurationMins":300,"resetsAt":1900000000},"rateLimitReachedType":null}}`))
	require.Equal(t, run.StatusWindow, open[0].(run.Status).Kind)
	reached := limitStatus([]byte(`{"rateLimits":{"primary":{"usedPercent":100,"windowDurationMins":300,"resetsAt":1900000000},"rateLimitReachedType":"workspace_member_usage_limit_reached"}}`))
	require.Equal(t, run.StatusUsageLimit, reached[0].(run.Status).Kind)
}
