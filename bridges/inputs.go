package bridges

import (
	"context"
	"errors"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const historyPage = 1000

type recordBodies interface {
	Body(ctx context.Context, id string) (records.Content, error)
}

type runDetails interface {
	Detail(ctx context.Context, runID string, after uint64, limit int) (run.RunDetail, error)
}

type researchInputs struct {
	records   recordBodies
	histories taskHistories
	runs      runDetails
}

var _ work.Inputs = researchInputs{}

func (p researchInputs) Body(ctx context.Context, in domain.TaskInput) (string, error) {
	content, err := p.records.Body(ctx, in.Record.String())
	if err != nil {
		return "", err
	}
	if content.Type != domain.RecordResearch || content.Item != in.Task.String() {
		return "", domain.NotFound("record", in.Record)
	}
	return content.Body, nil
}

func (p researchInputs) Reads(ctx context.Context, id domain.TaskID) ([]domain.RecordRead, error) {
	runIDs, err := p.runsOf(ctx, id)
	if err != nil {
		return nil, err
	}
	var reads []domain.RecordRead
	for _, runID := range runIDs {
		events, err := p.eventsOf(ctx, runID)
		if err != nil {
			return nil, err
		}
		reads = append(reads, domain.RecordReads(events)...)
	}
	return reads, nil
}

func (p researchInputs) RunReads(ctx context.Context, id domain.RunID) ([]domain.RecordRead, error) {
	events, err := p.eventsOf(ctx, id)
	return domain.RecordReads(events), err
}

func (p researchInputs) runsOf(ctx context.Context, id domain.TaskID) ([]domain.RunID, error) {
	var runIDs []domain.RunID
	for after := uint64(0); ; {
		page, err := p.histories.TaskHistory(ctx, id, after, historyPage)
		if err != nil {
			return nil, err
		}
		for _, e := range page {
			if started, ok := e.Event.(domain.TaskStarted); ok && !slices.Contains(runIDs, started.RunID) {
				runIDs = append(runIDs, started.RunID)
			}
			after = e.Seq
		}
		if len(page) < historyPage {
			return runIDs, nil
		}
	}
}

func (p researchInputs) eventsOf(ctx context.Context, id domain.RunID) ([]domain.Event, error) {
	var events []domain.Event
	for after := uint64(0); ; {
		detail, err := p.runs.Detail(ctx, id.String(), after, historyPage)
		if errors.Is(err, domain.ErrNotFound) {
			return events, nil
		}
		if err != nil {
			return nil, err
		}
		for _, e := range detail.Events {
			events = append(events, e.Event)
			after = e.Seq
		}
		if !detail.More {
			return events, nil
		}
	}
}
