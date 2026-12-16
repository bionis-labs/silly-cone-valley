package bridges

import (
	"context"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

type reportReader interface {
	Show(ctx context.Context, root string, commit domain.GitHash, path string) (string, bool, error)
}

type researchWriter interface {
	WriteResearch(ctx context.Context, in records.ResearchDraft) (records.View, bool, error)
}

type researchPublisher struct {
	git       reportReader
	projects  projectReader
	records   researchWriter
	histories taskHistories
	now       func() time.Time
}

var _ integrate.Publisher = researchPublisher{}

func (p researchPublisher) Publish(ctx context.Context, t domain.Task) (domain.RecordID, error) {
	project, err := p.projects.GetProject(ctx, t.ProjectID())
	if err != nil {
		return "", err
	}
	body, truncated, err := p.git.Show(ctx, project.Home().Repository().String(), t.Submitted().Commit(), domain.ResearchReportFile)
	if err != nil {
		return "", err
	}
	if truncated {
		return "", fmt.Errorf("bridges: the report of task %s is longer than the engine reads, so it is not published", t.ID())
	}
	run, err := p.submittingRun(ctx, t)
	if err != nil {
		return "", err
	}
	view, _, err := p.records.WriteResearch(ctx, records.ResearchDraft{
		Task: t.ID().String(), Run: run, Project: t.ProjectID().String(), Title: t.Contract().Title().String(), Author: t.Persona().String(), Body: body, At: p.now(),
	})
	if err != nil {
		return "", err
	}
	return domain.RecordID(view.ID), nil
}

func (p researchPublisher) submittingRun(ctx context.Context, t domain.Task) (string, error) {
	var run string
	for after := uint64(0); ; {
		page, err := p.histories.TaskHistory(ctx, t.ID(), after, historyPage)
		if err != nil {
			return "", err
		}
		for _, e := range page {
			if submitted, ok := e.Event.(domain.TaskSubmitted); ok && submitted.Commit == t.Submitted().Commit().String() {
				run = submitted.RunID.String()
			}
			after = e.Seq
		}
		if len(page) < historyPage {
			return run, nil
		}
	}
}
