package bridges

import (
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
)

func standupPlan(s config.Standup) (domain.StandupSlot, domain.QuietHours, error) {
	slot := domain.StandupOff
	if !s.Off {
		at, err := domain.NewTimeOfDay(s.At)
		if err != nil {
			return domain.StandupOff, domain.QuietHours{}, fmt.Errorf("bridges: the standup slot: %w", err)
		}
		slot = domain.StandupAt(at)
	}
	if !s.Quiet {
		return slot, domain.QuietHours{}, nil
	}
	from, err := domain.NewTimeOfDay(s.QuietFrom)
	if err != nil {
		return domain.StandupOff, domain.QuietHours{}, fmt.Errorf("bridges: the start of quiet hours: %w", err)
	}
	to, err := domain.NewTimeOfDay(s.QuietTo)
	if err != nil {
		return domain.StandupOff, domain.QuietHours{}, fmt.Errorf("bridges: the end of quiet hours: %w", err)
	}
	quiet, err := domain.NewQuietHours(from, to)
	if err != nil {
		return domain.StandupOff, domain.QuietHours{}, fmt.Errorf("bridges: quiet hours: %w", err)
	}
	return slot, quiet, nil
}
