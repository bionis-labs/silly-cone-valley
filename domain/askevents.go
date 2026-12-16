package domain

import "time"

type AskOpened struct {
	AskID     AskID
	Kind      AskKind
	PersonaID PersonaID
	RunID     RunID
	TaskID    TaskID
	GoalID    GoalID
	RoomID    RoomID
	AskedIn   AskedIn
	Body      AskBody
	Why       string
	Blocking  bool
	DecideBy  time.Time
	To        Role
	At        time.Time
}

func (AskOpened) EventName() string { return "ask.opened" }

func (e AskOpened) OccurredAt() time.Time { return e.At }

type AskAnswered struct {
	AskID   AskID
	Answers []AskPick
	Verdict AskVerdict
	Note    string
	By      PersonaID
	At      time.Time
}

func (AskAnswered) EventName() string { return "ask.answered" }

func (e AskAnswered) OccurredAt() time.Time { return e.At }

type AskDismissed struct {
	AskID AskID
	Note  string
	At    time.Time
}

func (AskDismissed) EventName() string { return "ask.dismissed" }

func (e AskDismissed) OccurredAt() time.Time { return e.At }

type AskWithdrawn struct {
	AskID  AskID
	RunID  RunID
	Reason string
	At     time.Time
}

func (AskWithdrawn) EventName() string { return "ask.withdrawn" }

func (e AskWithdrawn) OccurredAt() time.Time { return e.At }

type AskDelivered struct {
	AskID   AskID
	RunID   RunID
	Route   AskRoute
	Persona PersonaID
	At      time.Time
}

func (AskDelivered) EventName() string { return "ask.delivered" }

func (e AskDelivered) OccurredAt() time.Time { return e.At }

func AskOf(e Event) (AskID, bool) {
	switch e := e.(type) {
	case AskOpened:
		return e.AskID, true
	case AskAnswered:
		return e.AskID, true
	case AskDismissed:
		return e.AskID, true
	case AskWithdrawn:
		return e.AskID, true
	case AskDelivered:
		return e.AskID, true
	}
	return "", false
}
