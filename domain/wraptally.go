package domain

import (
	"cmp"
	"slices"
	"time"
)

type RoomEnding string

const (
	RoomEndedAgreed       RoomEnding = "agreed"
	RoomEndedOwnerDecided RoomEnding = "owner_decided"
	RoomEndedEscalated    RoomEnding = "escalated"
	RoomEndedClosed       RoomEnding = "closed"
	RoomStillOpen         RoomEnding = "open"
)

type WeekDayCount struct {
	Start    time.Time
	Verified int
	Shipped  int
	Starts   int
}

type WeekShipment struct {
	Goal      GoalID
	At        time.Time
	Published bool
}

type WeekRoom struct {
	ID        RoomID
	Kind      RoomTriggerKind
	Topic     string
	Parties   [2]PersonaID
	Moderator PersonaID
	Opened    time.Time
	Ending    RoomEnding
}

type WeekReview struct {
	Task    TaskID
	Receipt string
	At      time.Time
}

type PersonaCount struct {
	Persona PersonaID
	Count   int
}

type WeekFacts struct {
	Week      Week
	Days      [daysInWeek]WeekDayCount
	Verified  []TaskID
	Shipments []WeekShipment
	Starts    []PersonaCount
	Reviews   []WeekReview
	Rooms     []WeekRoom
}

type WeekTally struct {
	week      Week
	days      [daysInWeek]WeekDayCount
	verified  []TaskID
	seenTasks map[TaskID]bool
	shipments []WeekShipment
	seenGoals map[GoalID]bool
	starts    map[PersonaID]int
	reviews   []WeekReview
	rooms     []WeekRoom
	roomAt    map[RoomID]int
}

func NewWeekTally(week Week) *WeekTally {
	t := &WeekTally{week: week, seenTasks: map[TaskID]bool{}, seenGoals: map[GoalID]bool{}, starts: map[PersonaID]int{}, roomAt: map[RoomID]int{}}
	for i := range t.days {
		t.days[i].Start = week.Day(i)
	}
	return t
}

func (t *WeekTally) Add(e Event) {
	at := e.OccurredAt()
	if !t.week.Contains(at) {
		return
	}
	day := &t.days[t.week.DayIndex(at)]
	switch ev := e.(type) {
	case TaskVerified:
		if !t.seenTasks[ev.TaskID] {
			t.seenTasks[ev.TaskID] = true
			t.verified = append(t.verified, ev.TaskID)
			day.Verified++
		}
	case GoalShipped:
		t.ship(ev.GoalID, at, false, day)
	case GoalPublished:
		t.ship(ev.GoalID, at, true, day)
	case TaskStarted:
		t.starts[ev.PersonaID]++
		day.Starts++
	case ReceiptRecorded:
		if ev.Gate == reviewGateName {
			t.reviews = append(t.reviews, WeekReview{Task: ev.TaskID, Receipt: ev.ReceiptID, At: at})
		}
	case RoomOpened, RoomDecided, RoomEscalated, RoomClosed:
		t.room(e)
	}
}

func (t *WeekTally) ship(id GoalID, at time.Time, published bool, day *WeekDayCount) {
	if t.seenGoals[id] {
		return
	}
	t.seenGoals[id] = true
	t.shipments = append(t.shipments, WeekShipment{Goal: id, At: at, Published: published})
	day.Shipped++
}

func (t *WeekTally) room(e Event) {
	if opened, ok := e.(RoomOpened); ok {
		ending := RoomStillOpen
		if opened.State == RoomStateEscalated {
			ending = RoomEndedEscalated
		}
		t.roomAt[opened.RoomID] = len(t.rooms)
		t.rooms = append(t.rooms, WeekRoom{ID: opened.RoomID, Kind: opened.Trigger.Kind, Topic: opened.Topic, Parties: opened.Parties, Moderator: opened.Moderator, Opened: opened.At, Ending: ending})
		return
	}
	id, _ := RoomOf(e)
	i, known := t.roomAt[id]
	if !known {
		return
	}
	switch ev := e.(type) {
	case RoomDecided:
		t.rooms[i].Ending = RoomEndedAgreed
		if ev.By == RoomByOwner {
			t.rooms[i].Ending = RoomEndedOwnerDecided
		}
	case RoomEscalated:
		t.rooms[i].Ending = RoomEndedEscalated
	case RoomClosed:
		if t.rooms[i].Ending == RoomStillOpen {
			t.rooms[i].Ending = RoomEndedClosed
		}
	}
}

func (t *WeekTally) Facts() WeekFacts {
	starts := make([]PersonaCount, 0, len(t.starts))
	for p, n := range t.starts {
		starts = append(starts, PersonaCount{Persona: p, Count: n})
	}
	return WeekFacts{
		Week: t.week, Days: t.days, Verified: slices.Clone(t.verified), Shipments: slices.Clone(t.shipments),
		Starts: RankPersonas(starts), Reviews: slices.Clone(t.reviews), Rooms: slices.Clone(t.rooms),
	}
}

func RankPersonas(counts []PersonaCount) []PersonaCount {
	ranked := slices.Clone(counts)
	slices.SortFunc(ranked, func(a, z PersonaCount) int {
		return cmp.Or(cmp.Compare(z.Count, a.Count), cmp.Compare(a.Persona, z.Persona))
	})
	return ranked
}
