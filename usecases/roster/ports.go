package roster

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Snapshot struct {
	AsOf      uint64
	Personas  []domain.Persona
	Dismissed []domain.Persona
	Everyone  []domain.Persona
}

type Repository interface {
	Snapshot(ctx context.Context) (Snapshot, error)
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
	UpdatePersona(ctx context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error)
	UpdatePersonas(ctx context.Context, ids []domain.PersonaID, change func([]domain.Persona) ([]domain.Persona, []domain.Event, error)) ([]domain.Persona, error)
	Seed(ctx context.Context, personas []domain.Persona, events ...domain.Event) error
}

type Activity interface {
	WhileIdle(ctx context.Context, ids []domain.PersonaID, do func() error) (ran bool, err error)
	WhileNotPlanning(ctx context.Context, do func() error) (ran bool, err error)
	EngagementOf(ctx context.Context, id domain.PersonaID) (domain.Engagement, error)
	Working(ctx context.Context, id domain.PersonaID) (bool, error)
}

type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return e.Reason }

func (e *RefusedError) Is(target error) bool { return target == domain.ErrConflict }
