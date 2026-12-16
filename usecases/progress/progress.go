package progress

import (
	"context"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Repository interface {
	SetProgress(ctx context.Context, set domain.ProgressSet) error
	PersonaProgress(ctx context.Context) (map[domain.PersonaID]domain.Progress, error)
	TasksProgress(ctx context.Context) (map[domain.TaskID]domain.Progress, error)
	TaskProgress(ctx context.Context, id domain.TaskID) (domain.Progress, error)
}

type Places interface {
	OriginOf(ctx context.Context, run domain.RunID) (domain.AskOrigin, error)
}

type Service struct {
	repo   Repository
	places Places
	now    func() time.Time
}

func New(repo Repository, places Places, now func() time.Time) *Service {
	return &Service{repo: repo, places: places, now: now}
}

func (s *Service) Set(ctx context.Context, run domain.RunID, items []domain.ProgressItem) (string, error) {
	ctx = context.WithoutCancel(ctx)
	parsed, err := domain.ParseProgressItems(items)
	if err != nil {
		return "", err
	}
	set, keeps, err := s.ownerOf(ctx, run)
	if err != nil {
		return "", err
	}
	if !keeps {
		return "", fmt.Errorf("%w: this run keeps no checklist", domain.ErrConflict)
	}
	set.Items, set.At = parsed, s.now()
	if err := s.repo.SetProgress(ctx, set); err != nil {
		return "", err
	}
	return set.List().KeptText(), nil
}

func (s *Service) Checklist(ctx context.Context, run domain.RunID) (domain.Progress, error) {
	set, keeps, err := s.ownerOf(ctx, run)
	if err != nil || !keeps {
		return domain.Progress{}, err
	}
	if set.TaskID != "" {
		return s.repo.TaskProgress(ctx, set.TaskID)
	}
	lists, err := s.repo.PersonaProgress(ctx)
	return lists[set.PersonaID], err
}

func (s *Service) ownerOf(ctx context.Context, run domain.RunID) (domain.ProgressSet, bool, error) {
	origin, err := s.places.OriginOf(ctx, run)
	if err != nil {
		return domain.ProgressSet{}, false, err
	}
	set := domain.ProgressSet{PersonaID: origin.Persona, RunID: run}
	switch origin.In {
	case domain.AskedInTask, domain.AskedInResearch:
		set.TaskID = origin.Task
		return set, true, nil
	case domain.AskedInConversation:
		return set, true, nil
	}
	return domain.ProgressSet{}, false, nil
}

func (s *Service) OfPersonas(ctx context.Context) (map[domain.PersonaID]domain.Progress, error) {
	return s.repo.PersonaProgress(ctx)
}

func (s *Service) OfTasks(ctx context.Context) (map[domain.TaskID]domain.Progress, error) {
	return s.repo.TasksProgress(ctx)
}

func (s *Service) OfTask(ctx context.Context, id string) (domain.Progress, error) {
	task, err := domain.ParseTaskID(id)
	if err != nil {
		return domain.Progress{}, err
	}
	return s.repo.TaskProgress(ctx, task)
}
