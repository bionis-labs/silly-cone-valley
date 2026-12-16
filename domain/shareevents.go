package domain

import "time"

type ShareAdded struct {
	ShareID   ShareID
	PersonaID PersonaID
	RunID     RunID
	TaskID    TaskID
	Title     string
	Note      string
	Files     []SharedFile
	At        time.Time
}

func (ShareAdded) EventName() string { return "share.added" }

func (e ShareAdded) OccurredAt() time.Time { return e.At }

type ShareRemoved struct {
	ShareID ShareID
	At      time.Time
}

func (ShareRemoved) EventName() string { return "share.removed" }

func (e ShareRemoved) OccurredAt() time.Time { return e.At }

func ShareOf(e Event) (ShareID, bool) {
	switch e := e.(type) {
	case ShareAdded:
		return e.ShareID, true
	case ShareRemoved:
		return e.ShareID, true
	}
	return "", false
}
