package records

import (
	"context"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type ResearchDraft struct {
	Task    string
	Run     string
	Project string
	Title   string
	Author  string
	Body    string
	At      time.Time
}

func (s *Service) WriteResearch(ctx context.Context, in ResearchDraft) (view View, written bool, err error) {
	if _, err := domain.ParseResearchMarkdown(in.Body); err != nil {
		return View{}, false, fmt.Errorf("records: the report is not a research document the engine wrote: %w", err)
	}
	s.publishing.Lock()
	defer s.publishing.Unlock()
	select {
	case <-s.ready:
	case <-ctx.Done():
		return View{}, false, ctx.Err()
	}
	if id, found := s.researchOf(in.Task); found {
		return View{ID: id.String(), Type: string(domain.RecordResearch), Item: in.Task}, false, nil
	}
	view, err = s.Write(ctx, Draft{
		Type: string(domain.RecordResearch), Author: in.Author, Title: in.Title, Body: in.Body, Untrusted: true,
		Item: in.Task, Run: in.Run, Project: in.Project, At: in.At.In(s.env.Now().Location()),
	})
	return view, err == nil, err
}

func (s *Service) researchOf(task string) (domain.RecordID, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.files {
		if e.readable() && e.front.Type == domain.RecordResearch && e.front.Item == task {
			return e.claimed, true
		}
	}
	return "", false
}
