package verify

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) watchGates(ctx context.Context, id domain.TaskID, submitted string, profile domain.GateProfile, history []domain.Event) (domain.Task, bool, error) {
	enforced := s.breakersOn == nil || s.breakersOn()
	return s.trip(ctx, id, domain.WatchGates(profile, history).Trip(submitted, enforced), enforced)
}

func (s *Service) trip(ctx context.Context, id domain.TaskID, trip domain.BreakerTrip, enforced bool) (domain.Task, bool, error) {
	if !trip.Tripped() {
		return domain.Task{}, false, nil
	}
	frozen, err := s.repo.UpdateTask(context.WithoutCancel(ctx), id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.TripBreaker(trip, enforced, s.env.Now())
	})
	if err != nil {
		return domain.Task{}, false, err
	}
	s.log.WarnContext(ctx, "verify: a circuit breaker tripped", "task", id.String(), "breaker", string(trip.Breaker), "count", trip.Count, "enforced", enforced)
	return frozen, enforced, nil
}
