package domain

import (
	"fmt"
	"time"
)

type LockWindow time.Duration

const (
	LockWindowEveryOpen LockWindow = 0
	LockWindowHour      LockWindow = LockWindow(time.Hour)
	LockWindowWorkday   LockWindow = LockWindow(8 * time.Hour)
	LockWindowDay       LockWindow = LockWindow(24 * time.Hour)
	LockWindowWeek      LockWindow = LockWindow(7 * 24 * time.Hour)

	DefaultLockWindow = LockWindowWorkday
)

var lockWindows = []LockWindow{LockWindowEveryOpen, LockWindowHour, LockWindowWorkday, LockWindowDay, LockWindowWeek}

func ParseLockWindow(seconds int) (LockWindow, error) {
	for _, w := range lockWindows {
		if w.Seconds() == seconds {
			return w, nil
		}
	}
	return 0, &ValidationError{Field: "lock window", Reason: fmt.Sprintf("%d seconds is not one of the choices: every open, 1 hour, 8 hours, 24 hours or 7 days.", seconds)}
}

func (w LockWindow) Seconds() int { return int(time.Duration(w) / time.Second) }
