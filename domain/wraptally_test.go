package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	tallyTaskA = "11111111-1111-4111-8111-111111111111"
	tallyTaskB = "22222222-2222-4222-8222-222222222222"
	tallyGoalA = "33333333-3333-4333-8333-333333333333"
	tallyGoalB = "44444444-4444-4444-8444-444444444444"
	tallyRoomA = "55555555-5555-4555-8555-555555555555"
	tallyRoomB = "66666666-6666-4666-8666-666666666666"
)

func tallyWeek(t *testing.T) (domain.Week, *time.Location) {
	zone := santiago(t)
	return domain.WeekOf(time.Date(2026, 12, 9, 12, 0, 0, 0, zone), zone), zone
}

func TestWeekTally_CountsOnlyWhatHappenedInsideTheLocalWeek(t *testing.T) {
	week, zone := tallyWeek(t)
	tally := domain.NewWeekTally(week)
	inside := time.Date(2026, 12, 9, 10, 0, 0, 0, zone)

	tally.Add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: tallyTaskA}, At: inside})
	tally.Add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: tallyTaskB}, At: week.Start().Add(-time.Second)})
	tally.Add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: tallyTaskB}, At: week.End()})
	sundayNight := time.Date(2026, 12, 13, 23, 30, 0, 0, zone)
	tally.Add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: tallyTaskB}, At: sundayNight.UTC()})

	facts := tally.Facts()

	require.Equal(t, []domain.TaskID{tallyTaskA, tallyTaskB}, facts.Verified)
	require.Equal(t, 1, facts.Days[2].Verified)
	require.Equal(t, 1, facts.Days[6].Verified)
}

func TestWeekTally_ATaskVerifiedTwiceCountsOnceAndAGoalShippedAndPublishedCountsOnce(t *testing.T) {
	week, zone := tallyWeek(t)
	tally := domain.NewWeekTally(week)
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, zone)

	tally.Add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: tallyTaskA}, At: at})
	tally.Add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: tallyTaskA}, At: at.Add(time.Hour)})
	tally.Add(domain.GoalShipped{GoalScope: domain.GoalScope{GoalID: tallyGoalA}, At: at})
	tally.Add(domain.GoalPublished{GoalScope: domain.GoalScope{GoalID: tallyGoalA}, At: at.Add(time.Hour)})
	tally.Add(domain.GoalPublished{GoalScope: domain.GoalScope{GoalID: tallyGoalB}, At: at.Add(2 * time.Hour)})
	facts := tally.Facts()

	require.Len(t, facts.Verified, 1)
	require.Equal(t, []domain.WeekShipment{{Goal: tallyGoalA, At: at}, {Goal: tallyGoalB, At: at.Add(2 * time.Hour), Published: true}}, facts.Shipments)
	require.Equal(t, 2, facts.Days[1].Shipped)
}

func TestWeekTally_RanksPeopleByTaskRunsStartedAndBreaksTiesByID(t *testing.T) {
	week, zone := tallyWeek(t)
	tally := domain.NewWeekTally(week)
	at := time.Date(2026, 12, 10, 10, 0, 0, 0, zone)
	for _, who := range []domain.PersonaID{"gilfoyle", "dinesh", "gilfoyle", "jared", "dinesh"} {
		tally.Add(domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: tallyTaskA}, PersonaID: who, At: at})
	}
	tally.Add(domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: tallyTaskA}, PersonaID: "jared", At: week.End()})

	facts := tally.Facts()

	require.Equal(t, []domain.PersonaCount{{Persona: "dinesh", Count: 2}, {Persona: "gilfoyle", Count: 2}, {Persona: "jared", Count: 1}}, facts.Starts)
	require.Equal(t, 5, facts.Days[3].Starts)
}

func TestWeekTally_KeepsOnlyReviewReceipts(t *testing.T) {
	week, zone := tallyWeek(t)
	tally := domain.NewWeekTally(week)
	at := time.Date(2026, 12, 10, 10, 0, 0, 0, zone)

	tally.Add(domain.ReceiptRecorded{TaskScope: domain.TaskScope{TaskID: tallyTaskA}, ReceiptID: "r1", Gate: "review", At: at})
	tally.Add(domain.ReceiptRecorded{TaskScope: domain.TaskScope{TaskID: tallyTaskA}, ReceiptID: "r2", Gate: "guard", At: at})

	require.Equal(t, []domain.WeekReview{{Task: tallyTaskA, Receipt: "r1", At: at}}, tally.Facts().Reviews)
}

func TestWeekTally_ARoomEndsHowItsLastEventInTheWeekSaysAndOtherwiseStaysOpen(t *testing.T) {
	week, zone := tallyWeek(t)
	tally := domain.NewWeekTally(week)
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, zone)
	open := func(id domain.RoomID, state domain.RoomState) domain.RoomOpened {
		return domain.RoomOpened{RoomScope: domain.RoomScope{RoomID: id}, Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: [2]domain.PersonaID{"dinesh", "gilfoyle"}, Moderator: "erlich", Topic: "tabs or spaces", State: state, At: at}
	}

	tally.Add(open(tallyRoomA, domain.RoomStateOpen))
	tally.Add(open(tallyRoomB, domain.RoomStateOpen))
	tally.Add(domain.RoomDecided{RoomScope: domain.RoomScope{RoomID: tallyRoomA}, By: domain.RoomByOwner, At: at.Add(time.Hour)})
	tally.Add(domain.RoomClosed{RoomScope: domain.RoomScope{RoomID: tallyRoomA}, By: domain.RoomByOwner, At: at.Add(2 * time.Hour)})
	tally.Add(domain.RoomDecided{RoomScope: domain.RoomScope{RoomID: "77777777-7777-4777-8777-777777777777"}, By: domain.RoomByEngine, At: at})
	rooms := tally.Facts().Rooms

	require.Len(t, rooms, 2)
	require.Equal(t, domain.RoomEndedOwnerDecided, rooms[0].Ending)
	require.Equal(t, domain.RoomStillOpen, rooms[1].Ending)
	require.Equal(t, "tabs or spaces", rooms[0].Topic)
}

func TestWeekTally_RoomEndingsCoverAgreementEscalationClosureAndOpeningEscalated(t *testing.T) {
	week, zone := tallyWeek(t)
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, zone)
	cases := map[string]struct {
		state  domain.RoomState
		then   domain.Event
		ending domain.RoomEnding
	}{
		"parties agreed":           {domain.RoomStateOpen, domain.RoomDecided{RoomScope: domain.RoomScope{RoomID: tallyRoomA}, By: domain.RoomByEngine, At: at}, domain.RoomEndedAgreed},
		"escalated":                {domain.RoomStateOpen, domain.RoomEscalated{RoomScope: domain.RoomScope{RoomID: tallyRoomA}, At: at}, domain.RoomEndedEscalated},
		"closed":                   {domain.RoomStateOpen, domain.RoomClosed{RoomScope: domain.RoomScope{RoomID: tallyRoomA}, By: domain.RoomByOwner, At: at}, domain.RoomEndedClosed},
		"opened escalated already": {domain.RoomStateEscalated, nil, domain.RoomEndedEscalated},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			tally := domain.NewWeekTally(week)
			tally.Add(domain.RoomOpened{RoomScope: domain.RoomScope{RoomID: tallyRoomA}, Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, State: c.state, At: at})
			if c.then != nil {
				tally.Add(c.then)
			}

			require.Equal(t, c.ending, tally.Facts().Rooms[0].Ending)
		})
	}
}
