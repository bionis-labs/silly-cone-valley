package domain

import (
	"cmp"
	"time"
)

type RoomHoldKind string

const (
	RoomHoldNone   RoomHoldKind = ""
	RoomHoldWait   RoomHoldKind = "wait"
	RoomHoldNeed   RoomHoldKind = "need"
	RoomHoldResume RoomHoldKind = "resume"
	RoomHoldBound  RoomHoldKind = "bound"
)

const ownerRetriesPastTheAttempts = 1

type RoomHold struct {
	Kind         RoomHoldKind
	Reason       string
	Persona      PersonaID
	PastAttempts bool
}

func HoldOf(r Room, t Task) RoomHold {
	switch {
	case r.trigger.Kind == RoomTriggerOwner, r.trigger.TaskID != t.ID():
		return RoomHold{}
	case r.state == RoomStateClosed && r.closedBy == RoomByEngine:
		return RoomHold{}
	case t.Attempts() != r.trigger.Attempt:
		return RoomHold{}
	}
	switch r.state {
	case RoomStateOpen, RoomStateDeciding:
		return RoomHold{Kind: RoomHoldWait, Reason: "in a war room: " + r.topic.text}
	case RoomStateEscalated:
		return RoomHold{Kind: RoomHoldNeed, Reason: "needs you: " + r.ending}
	case RoomStateClosed:
		return RoomHold{Kind: RoomHoldNeed, Reason: "needs you: you closed the war room"}
	case RoomStateDecided:
		return RoomHold{Kind: RoomHoldResume, Persona: r.parties[0], PastAttempts: r.decision.By == RoomByOwner}
	}
	return RoomHold{}
}

func HoldOfTask(rooms []Room, t Task) RoomHold {
	var wait, need, resume RoomHold
	var resumedAt, decidedAt time.Time
	var standing *Room
	for i, r := range rooms {
		switch hold := HoldOf(r, t); hold.Kind {
		case RoomHoldWait:
			wait = cmp.Or(wait, hold)
		case RoomHoldNeed:
			need = cmp.Or(need, hold)
		case RoomHoldResume:
			if resume.Kind == RoomHoldNone || r.decision.At.After(resumedAt) {
				resume, resumedAt = hold, r.decision.At
			}
		}
		if r.standsFor(t) && (standing == nil || r.decision.At.After(decidedAt)) {
			standing, decidedAt = &rooms[i], r.decision.At
		}
	}
	switch {
	case wait.Kind != RoomHoldNone:
		return wait
	case need.Kind != RoomHoldNone:
		return need
	case resume.Kind != RoomHoldNone:
		return resume
	case standing != nil:
		return RoomHold{Kind: RoomHoldBound, Persona: standing.parties[0], PastAttempts: standing.decision.By == RoomByOwner && t.Attempts() <= standing.trigger.Attempt+ownerRetriesPastTheAttempts}
	}
	return RoomHold{}
}

func (r Room) standsFor(t Task) bool {
	return r.state == RoomStateDecided && r.trigger.Kind != RoomTriggerOwner && r.trigger.TaskID == t.ID() && t.State() == TaskStateReady && t.Attempts() > r.trigger.Attempt
}
