package records

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Draft struct {
	Type, Author, Title, Body string
	Name                      string
	Item, Run, Project        string
	DecidedBy                 string
	LedeBy                    string
	Untrusted                 bool
	At                        time.Time
	Since                     time.Time
}

type CollectInput struct {
	Type   string
	Author string
}

type View struct {
	ID        string
	Type      string
	Title     string
	Status    string
	Author    string
	DecidedBy string
	Item      string
	Run       string
	Project   string
	Created   time.Time
	Updated   time.Time
	Body      string
	Untrusted bool

	Uncommitted string
	CommitErr   error
}

func viewOf(r domain.Record) View {
	f := r.Front()
	return View{
		ID: f.ID.String(), Type: string(f.Type), Title: f.Title, Status: string(f.Status), Author: f.Author.String(), DecidedBy: f.DecidedBy.String(),
		Item: f.Item, Run: f.Run.String(), Project: f.Project.String(), Created: f.Created, Updated: f.Updated, Body: r.Body(), Untrusted: f.Untrusted,
	}
}

func (s *Service) Write(ctx context.Context, in Draft) (View, error) {
	recordType, err := domain.ParseRecordType(in.Type)
	if err != nil {
		return View{}, err
	}
	author, err := domain.ParseRecordAuthor(in.Author)
	if err != nil {
		return View{}, err
	}
	if err := checkDraftTrust(recordType, in.Untrusted); err != nil {
		return View{}, err
	}
	id := domain.NewRecordID(recordType, author, in.At, cmp.Or(in.Name, in.Title))
	stamp := in.At.UTC().Format(time.RFC3339)
	var since string
	if !in.Since.IsZero() {
		since = in.Since.UTC().Format(time.RFC3339)
	}
	record, err := domain.ParseRecord(domain.RecordInput{
		ID: id.String(), Type: in.Type, Title: in.Title, Status: string(domain.RecordAccepted), Author: in.Author, DecidedBy: in.DecidedBy, LedeBy: in.LedeBy, Untrusted: untrustedText(in.Untrusted),
		Item: in.Item, Run: in.Run, Project: in.Project, Since: since, Created: stamp, Updated: stamp, Body: in.Body,
	})
	if err != nil {
		return View{}, err
	}
	s.syncIfDue(ctx)
	created, err := s.vault.Create(ctx, record)
	if err != nil {
		return View{}, err
	}
	record, err = record.WithID(created)
	if err != nil {
		return View{}, err
	}
	view := viewOf(record)
	defer s.put(Found{ID: created, Path: created.Path(), Record: record})
	if err := s.history.Commit(ctx, Commit{
		ID: created, Author: view.Author, Subject: view.Type + ": " + view.Title, Item: cmp.Or(view.Item, domain.RecordUnset), Run: cmp.Or(view.Run, domain.RecordUnset), Since: record.Front().Since,
	}); err != nil {
		view.Uncommitted, view.CommitErr = "the commit failed", err
		if failure, ok := errors.AsType[*CommitFailure](err); ok {
			view.Uncommitted = failure.Reason
		}
	}
	return view, nil
}

func untrustedText(untrusted bool) string {
	if untrusted {
		return "true"
	}
	return ""
}

func checkDraftTrust(t domain.RecordType, untrusted bool) error {
	switch {
	case t == domain.RecordResearch && !untrusted:
		return &domain.ValidationError{Field: "untrusted", Reason: "a research record is written from the web, so the engine marks it untrusted"}
	case t != domain.RecordResearch && untrusted:
		return &domain.ValidationError{Field: "untrusted", Reason: "only a research record is written as untrusted"}
	}
	return nil
}

func (s *Service) Collect(ctx context.Context, in CollectInput) ([]View, error) {
	recordType, err := domain.ParseRecordType(in.Type)
	if err != nil {
		return nil, err
	}
	author, err := domain.ParseRecordAuthor(in.Author)
	if err != nil {
		return nil, err
	}
	var views []View
	err = s.vault.Scan(ctx, domain.RecordFolder(recordType, author), func(f Found) error {
		if f.Readable() && f.Record.Front().Type == recordType && f.Record.Front().Author == author {
			views = append(views, viewOf(f.Record))
		}
		return nil
	})
	return views, err
}
