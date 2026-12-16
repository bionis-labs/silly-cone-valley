package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var metricsStart = time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)

func minute(minutes int) time.Time { return metricsStart.Add(time.Duration(minutes) * time.Minute) }

func opened(run domain.RunID, id string, minutes int) domain.Event {
	return domain.ApprovalOpened{RunID: run, ApprovalID: domain.ApprovalID(id), At: minute(minutes)}
}

func decided(run domain.RunID, id string, minutes int) domain.Event {
	return domain.ApprovalDecided{RunID: run, ApprovalID: domain.ApprovalID(id), At: minute(minutes)}
}

func TestMeasureInbox_CountsCardsAndDecisionTimeAndActiveTime(t *testing.T) {
	events := []domain.Event{
		domain.RunStarted{RunID: "a", At: minute(0)},
		opened("a", "1", 10), decided("a", "1", 12),
		opened("a", "2", 20), decided("a", "2", 30),
		opened("a", "3", 40), domain.ApprovalExpired{RunID: "a", ApprovalID: "3", At: minute(50)},
		domain.RunEnded{RunID: "a", At: minute(60)},
	}

	got := domain.MeasureInbox(events, minute(600))

	require.Equal(t, 3, got.Opened)
	require.Equal(t, 2, got.Decided)
	require.Equal(t, time.Hour, got.ActiveTime)
	require.Equal(t, 6*time.Minute, got.MedianDecision)
	perHour, ok := got.CardsPerAgentHour()
	require.True(t, ok)
	require.InDelta(t, 3.0, perHour, 1e-9)
}

func TestMeasureInbox_ARunStillActiveCountsUpToNowAndAPausedOneStopsCounting(t *testing.T) {
	events := []domain.Event{
		domain.RunStarted{RunID: "a", At: minute(0)},
		domain.RunHibernated{RunID: "a", At: minute(30)},
		domain.RunResumed{RunID: "a", At: minute(90)},
		domain.RunStarted{RunID: "b", At: minute(100)},
		domain.RunInterrupted{RunID: "b", At: minute(110)},
	}

	got := domain.MeasureInbox(events, minute(120))

	require.Equal(t, 30*time.Minute+30*time.Minute+10*time.Minute, got.ActiveTime)
}

func TestMeasureInbox_MedianOfAnOddCountIsTheMiddleOne(t *testing.T) {
	events := []domain.Event{
		opened("a", "1", 0), decided("a", "1", 1),
		opened("a", "2", 0), decided("a", "2", 9),
		opened("a", "3", 0), decided("a", "3", 3),
	}

	require.Equal(t, 3*time.Minute, domain.MeasureInbox(events, minute(10)).MedianDecision)
}

func TestMeasureInbox_ADecisionWithoutItsOpeningIsIgnored(t *testing.T) {
	got := domain.MeasureInbox([]domain.Event{decided("a", "1", 5)}, minute(10))

	require.Zero(t, got.Decided)
	require.False(t, got.HasDecisions())
}

func TestCardsPerAgentHour_IsUnknownUnderTenMinutesOfActiveTime(t *testing.T) {
	_, ok := domain.InboxMetrics{Opened: 2, ActiveTime: 9 * time.Minute}.CardsPerAgentHour()

	require.False(t, ok)
}

func TestMeasureInbox_TimeWhenTheEngineWasDownIsNotRunTime(t *testing.T) {
	events := []domain.Event{
		domain.RunStarted{RunID: "a", At: minute(0)},
		domain.RunMessage{RunID: "a", At: minute(20)},
		domain.RunInterrupted{RunID: "a", Reason: domain.InterruptEngineRestart, At: minute(900)},
	}

	got := domain.MeasureInbox(events, minute(1000))

	require.Equal(t, 20*time.Minute, got.ActiveTime)
}
