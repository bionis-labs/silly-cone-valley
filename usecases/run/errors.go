package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

var (
	ErrRunBusy         = errors.New("run: no room for another run")
	ErrPersonaBusy     = errors.New("run: the persona already has a live run")
	ErrBeingUpdated    = errors.New("run: the CLI is being updated")
	ErrLanePaused      = errors.New("run: the lane is paused")
	ErrRuntimeUnusable = errors.New("run: Claude Code cannot be used")
	ErrShuttingDown    = errors.New("run: the engine is shutting down")
	ErrApprovalClosed  = errors.New("run: the approval is closed")
	ErrUnknownRun      = errors.New("run: no such run")
	ErrPersonaChanged  = errors.New("run: the persona changed since the caller read it")
)

type classedError struct {
	message string
	kinds   []error
}

func (e classedError) Error() string { return e.message }

func (e classedError) Is(target error) bool {
	for _, kind := range e.kinds {
		if target == kind {
			return true
		}
	}
	return false
}

func conflictOf(kind error, format string, args ...any) error {
	return classedError{message: "conflict: " + fmt.Sprintf(format, args...), kinds: []error{kind, domain.ErrConflict}}
}

func notOnTheFloor(p domain.Persona) error {
	return errors.Join(&roster.RefusedError{Reason: p.Name().String() + " is not on the floor. Hire them back first."}, ErrPersonaChanged)
}

func unknownRun(id domain.RunID) error {
	return classedError{message: fmt.Sprintf("not found: run %s", id), kinds: []error{ErrUnknownRun, domain.ErrNotFound}}
}

func (s *Service) getRun(ctx context.Context, id domain.RunID) (domain.Run, error) {
	r, err := s.repo.GetRun(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Run{}, unknownRun(id)
	}
	return r, err
}
