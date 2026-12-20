package domain

import (
	"fmt"
	"time"
)

type KeyWindow time.Duration

const (
	KeyWindowEveryConnect KeyWindow = 0
	KeyWindowHour         KeyWindow = KeyWindow(time.Hour)
	KeyWindowWorkday      KeyWindow = KeyWindow(8 * time.Hour)
	KeyWindowDay          KeyWindow = KeyWindow(24 * time.Hour)
	KeyWindowWeek         KeyWindow = KeyWindow(7 * 24 * time.Hour)

	DefaultKeyWindow = KeyWindowWorkday
)

var keyWindows = []KeyWindow{KeyWindowEveryConnect, KeyWindowHour, KeyWindowWorkday, KeyWindowDay, KeyWindowWeek}

func ParseKeyWindow(seconds int) (KeyWindow, error) {
	for _, w := range keyWindows {
		if w.Seconds() == seconds {
			return w, nil
		}
	}
	return 0, &ValidationError{Field: "key window", Reason: fmt.Sprintf("%d seconds is not one of the choices: every connect, 1 hour, 8 hours, 24 hours or 7 days.", seconds)}
}

func (w KeyWindow) Seconds() int { return int(time.Duration(w) / time.Second) }
