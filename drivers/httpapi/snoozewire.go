package httpapi

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type needSnoozedData struct {
	Key   string `json:"key"`
	Until string `json:"until"`
}

type needWokenData struct {
	Key string `json:"key"`
}

func snoozeEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.NeedSnoozed:
		return needSnoozedData{Key: e.Key, Until: e.Until.UTC().Format(time.RFC3339Nano)}, true
	case domain.NeedWoken:
		return needWokenData{Key: e.Key}, true
	}
	return nil, false
}
