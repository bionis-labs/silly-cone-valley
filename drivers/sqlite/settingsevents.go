package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type settingsChangedPayload struct {
	Key  string `json:"key"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

func (s *Store) AppendSettingsChanged(ctx context.Context, change domain.SettingsChanged) error {
	return s.commitWork(ctx, "record a settings change", func(*sql.Tx) (bool, error) { return true, nil }, []domain.Event{change})
}

func encodeSettingsEvent(e domain.Event) (any, bool) {
	change, ok := e.(domain.SettingsChanged)
	if !ok {
		return nil, false
	}
	return settingsChangedPayload{Key: string(change.Key), From: change.From, To: change.To}, true
}

func decodeSettingsEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	if eventType != "settings.changed" {
		return nil, false, nil
	}
	p, err := decodePayload[settingsChangedPayload](payload)
	if err != nil {
		return nil, true, err
	}
	return domain.SettingsChanged{Key: domain.LiveKey(p.Key), From: p.From, To: p.To, At: at}, true, nil
}
