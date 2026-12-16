package work

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/web"
)

func (s *Service) WithWeb(fetcher web.Fetcher) *Service {
	s.web = web.NewReader(fetcher, s.env.NewID)
	return s
}

func (s *Service) FetchPage(ctx context.Context, id domain.RunID, url string, offset int) (string, error) {
	current, err := s.taskOfRun(ctx, id)
	if err != nil {
		return "", err
	}
	if current.Kind() != domain.KindResearch {
		return "", fmt.Errorf("%w: only a research task reads the web", domain.ErrConflict)
	}
	return s.web.Read(ctx, url, offset, func(asked domain.WebAddress, page domain.WebPage) error {
		return s.recordFetch(ctx, current.ID(), id, asked, page)
	})
}

func (s *Service) recordFetch(ctx context.Context, task domain.TaskID, id domain.RunID, asked domain.WebAddress, page domain.WebPage) error {
	return s.writeFetch(ctx, task, func(events []domain.Event) bool {
		return domain.FetchKnown(task, events, asked, page.Final, page.Status)
	}, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.PageFetched(id, asked, page.Final, page.Status, s.env.Now())
	})
}

func (s *Service) ReviewFetch(ctx context.Context, task domain.TaskID, review domain.RunID, url string, offset int) (string, error) {
	return s.web.Read(ctx, url, offset, func(asked domain.WebAddress, page domain.WebPage) error {
		return s.writeFetch(ctx, task, func(events []domain.Event) bool {
			return domain.ReviewFetchKnown(task, review, events, asked, page.Final, page.Status)
		}, func(t domain.Task) (domain.Task, []domain.Event, error) {
			return t.ReviewPageFetched(review, asked, page.Final, page.Status, s.env.Now())
		})
	})
}

func (s *Service) writeFetch(ctx context.Context, id domain.TaskID, known func([]domain.Event) bool, fetched func(domain.Task) (domain.Task, []domain.Event, error)) error {
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	ctx = context.WithoutCancel(ctx)
	events, err := task.WholeHistory(ctx, s.store, id)
	if err != nil {
		return err
	}
	seen := known(events)
	_, err = s.store.UpdateTask(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		next, written, err := fetched(t)
		if err != nil || seen {
			return next, nil, err
		}
		return next, written, nil
	})
	return err
}

func (s *Service) Evidence(ctx context.Context, t domain.Task) (domain.ResearchEvidence, error) {
	events, err := task.WholeHistory(ctx, s.store, t.ID())
	if err != nil {
		return domain.ResearchEvidence{}, err
	}
	evidence, err := s.inputEvidence(ctx, t, func() ([]domain.RecordRead, error) { return s.inputs.Reads(ctx, t.ID()) })
	evidence.Opened = domain.OpenedAddresses(t.ID(), events)
	return evidence, err
}

func (s *Service) ReviewEvidence(ctx context.Context, t domain.Task, review domain.RunID) (domain.ResearchEvidence, error) {
	events, err := task.WholeHistory(ctx, s.store, t.ID())
	if err != nil {
		return domain.ResearchEvidence{}, err
	}
	evidence, err := s.inputEvidence(ctx, t, func() ([]domain.RecordRead, error) { return s.inputs.RunReads(ctx, review) })
	evidence.Opened = domain.ReviewOpenedAddresses(t.ID(), review, events)
	return evidence, err
}

func (s *Service) freshMarker(text string) (string, error) {
	return domain.FreshMarker(text, s.env.NewID)
}
