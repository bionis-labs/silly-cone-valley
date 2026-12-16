package knowledge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	reasonTaken = "An entry with this title is already kept here; change it instead."
	reasonGone  = "An entry with this title is kept here again, so the deleted one cannot come back under it. Change or delete the one that is there first."
)

type SaveInput struct {
	ID       string
	BaseHash string
	Level    string
	Project  string
	Root     string
	Title    string
	When     string
	Text     string
}

type Change string

const (
	Created Change = "created"
	Changed Change = "changed"
	Moved   Change = "moved"
)

type Saved struct {
	Entry       Entry
	Change      Change
	From        domain.RecordID
	Uncommitted string
	CommitErr   error
}

func (s *Service) placeOf(ctx context.Context, in SaveInput) (domain.KnowledgePlace, error) {
	level, err := domain.ParseKnowledgeLevel(in.Level)
	if err != nil {
		return domain.KnowledgePlace{}, err
	}
	var project domain.ProjectID
	var root domain.RootID
	if in.Project != "" {
		if project, err = domain.ParseProjectID(in.Project); err != nil {
			return domain.KnowledgePlace{}, err
		}
	}
	if in.Root != "" {
		if root, err = domain.ParseRootID(in.Root); err != nil {
			return domain.KnowledgePlace{}, err
		}
	}
	place, err := domain.NewKnowledgePlace(level, project, root)
	if err != nil || level == domain.KnowledgeGlobal {
		return place, err
	}
	projects, err := s.places.Projects(ctx)
	if err != nil {
		return domain.KnowledgePlace{}, err
	}
	i := slices.IndexFunc(projects, func(p Project) bool { return p.ID == project })
	switch {
	case i < 0:
		return domain.KnowledgePlace{}, &domain.ValidationError{Field: "project", Reason: "no project has this id"}
	case level == domain.KnowledgeRoot && !slices.Contains(projects[i].Roots, root):
		return domain.KnowledgePlace{}, &domain.ValidationError{Field: "root", Reason: fmt.Sprintf("%s has no root %s; its roots are %s", projects[i].Name, root, rootList(projects[i].Roots))}
	}
	return place, nil
}

func rootList(roots []domain.RootID) string {
	names := make([]string, len(roots))
	for i, r := range roots {
		names[i] = r.String()
	}
	return strings.Join(names, ", ")
}

func (s *Service) Save(ctx context.Context, w Writer, in SaveInput) (Saved, error) {
	text, err := domain.ParseKnowledgeText(in.Title, in.When, in.Text)
	if err != nil {
		return Saved{}, err
	}
	place, err := s.placeOf(ctx, in)
	if err != nil {
		return Saved{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.ID == "" {
		return s.create(ctx, w, place, text)
	}
	id, err := parseEntryID(in.ID)
	if err != nil {
		return Saved{}, err
	}
	current, err := s.read(ctx, id)
	if err != nil {
		return Saved{}, err
	}
	base := cmp.Or(in.BaseHash, s.baseOf(w.Run, id))
	if base != "" && base != current.Hash {
		return Saved{}, s.stale(ctx, w, current)
	}
	next, err := current.record.KnowledgeChanged(place, text, w.by(), s.env.Now())
	if err != nil {
		return Saved{}, err
	}
	saved := Saved{Change: Changed}
	if next.ID() != id {
		if taken, err := s.read(ctx, next.ID()); err == nil {
			return Saved{}, &RefusedError{Reason: reasonTaken + " Its id is " + taken.ID.String() + ".", Current: &taken}
		}
		saved.Change, saved.From = Moved, id
	}
	hash, err := s.vault.Rewrite(ctx, id, current.Hash, next)
	if _, ok := errors.AsType[*records.EditConflict](err); ok {
		latest, readErr := s.read(ctx, id)
		if readErr != nil {
			return Saved{}, err
		}
		return Saved{}, s.stale(ctx, w, latest)
	}
	if err != nil {
		return Saved{}, err
	}
	saved.Entry = entryOf(records.Found{ID: next.ID(), Record: next, Hash: hash}, s.env.Now())
	verb := "changed"
	if saved.Change == Moved {
		verb = "moved"
	}
	s.commit(ctx, &saved, w, verb)
	s.kept(ctx, w.Run, saved.Entry, saved.From)
	return saved, nil
}

func (s *Service) create(ctx context.Context, w Writer, place domain.KnowledgePlace, text domain.KnowledgeText) (Saved, error) {
	record, err := domain.NewKnowledgeEntry(place, text, w.by(), s.env.Now())
	if err != nil {
		return Saved{}, err
	}
	if taken, err := s.read(ctx, record.ID()); err == nil {
		return Saved{}, &RefusedError{Reason: reasonTaken + " Its id is " + taken.ID.String() + ".", Current: &taken}
	}
	created, err := s.vault.Create(ctx, record)
	if err != nil {
		return Saved{}, err
	}
	written, err := s.read(ctx, created)
	if err != nil {
		return Saved{}, err
	}
	saved := Saved{Entry: written, Change: Created}
	s.commit(ctx, &saved, w, "kept")
	s.kept(ctx, w.Run, saved.Entry, "")
	return saved, nil
}

func (s *Service) stale(ctx context.Context, w Writer, current Entry) error {
	who := s.nameOf(ctx, current.UpdatedBy)
	since := "after you opened it"
	if w.Run != "" {
		since = "after your run started"
		s.kept(ctx, w.Run, current, "")
	}
	return &RefusedError{
		Reason:  fmt.Sprintf("%s changed this entry at %s %s. This is the current text; save again with your change on top of it.", who, domain.LocalStamp(current.Updated, s.zone), since),
		Current: &current,
	}
}

func (s *Service) nameOf(ctx context.Context, author domain.RecordAuthor) string {
	switch author {
	case domain.RecordAuthorOwner:
		return "The owner"
	case "", domain.RecordAuthorEngine:
		return "Someone"
	}
	return cmp.Or(s.places.Name(ctx, domain.PersonaID(author)), author.String())
}

func (s *Service) commit(ctx context.Context, saved *Saved, w Writer, verb string) {
	err := s.history.Commit(ctx, records.Commit{
		ID: saved.Entry.ID, Moved: saved.From, Author: w.Author.String(), Subject: w.Author.String() + ": " + verb + " knowledge " + saved.Entry.Title,
		Item: cmp.Or(w.Item, domain.RecordUnset), Run: cmp.Or(w.Run.String(), domain.RecordUnset),
	})
	if err != nil {
		saved.Uncommitted, saved.CommitErr = "the commit failed", err
		if failure, ok := errors.AsType[*records.CommitFailure](err); ok {
			saved.Uncommitted = failure.Reason
		}
	}
}

func (s *Service) Retire(ctx context.Context, w Writer, raw, reason string) (Saved, error) {
	id, err := parseEntryID(raw)
	if err != nil {
		return Saved{}, err
	}
	reason, err = domain.ParseKnowledgeReason(reason, w.Author != domain.RecordAuthorOwner)
	if err != nil {
		return Saved{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.read(ctx, id)
	if err != nil || current.Retired {
		return Saved{Entry: current, Change: Changed}, err
	}
	next, err := current.record.KnowledgeRetired(w.Author, reason, s.env.Now())
	if err != nil {
		return Saved{}, err
	}
	saved, err := s.rewrite(ctx, w, current, next, "retired")
	if err == nil {
		s.kept(ctx, w.Run, saved.Entry, "")
	}
	return saved, err
}

func (s *Service) rewrite(ctx context.Context, w Writer, current Entry, next domain.Record, verb string) (Saved, error) {
	hash, err := s.vault.Rewrite(ctx, current.ID, current.Hash, next)
	if err != nil {
		return Saved{}, err
	}
	saved := Saved{Entry: entryOf(records.Found{ID: next.ID(), Record: next, Hash: hash}, s.env.Now()), Change: Changed}
	s.commit(ctx, &saved, w, verb)
	return saved, nil
}

var owner = Writer{Author: domain.RecordAuthorOwner}

func (s *Service) Restore(ctx context.Context, raw string) (Saved, error) {
	id, err := parseEntryID(raw)
	if err != nil {
		return Saved{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.read(ctx, id)
	switch {
	case err == nil && !current.Retired:
		return Saved{Entry: current, Change: Changed}, nil
	case err == nil:
		next, err := current.record.KnowledgeRestored(domain.RecordAuthorOwner, s.env.Now())
		if err != nil {
			return Saved{}, err
		}
		return s.rewrite(ctx, owner, current, next, "restored")
	case !errors.Is(err, domain.ErrNotFound):
		return Saved{}, err
	}
	found, err := s.vault.Recover(ctx, id)
	if err != nil {
		return Saved{}, domain.NotFound("knowledge entry", id)
	}
	if !found.Readable() || found.Record.Front().Type != domain.RecordKnowledge {
		return Saved{}, &records.ReadOnlyError{Reason: records.ReasonUnreadable}
	}
	created, err := s.vault.Create(ctx, found.Record)
	if err != nil {
		return Saved{}, err
	}
	if created != id {
		return Saved{}, &RefusedError{Reason: reasonGone}
	}
	restored, err := s.read(ctx, id)
	if err != nil {
		return Saved{}, err
	}
	saved := Saved{Entry: restored, Change: Created}
	s.commit(ctx, &saved, owner, "restored")
	return saved, nil
}

type Deleted struct {
	ID          domain.RecordID
	Title       string
	Commit      string
	Uncommitted string
	CommitErr   error
}

func (s *Service) Delete(ctx context.Context, raw string) (Deleted, error) {
	id, err := parseEntryID(raw)
	if err != nil {
		return Deleted{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.read(ctx, id)
	if err != nil {
		return Deleted{}, err
	}
	if err := s.vault.Remove(ctx, id, current.Hash); err != nil {
		return Deleted{}, err
	}
	saved := Saved{Entry: current}
	s.commit(ctx, &saved, owner, "deleted")
	deleted := Deleted{ID: id, Title: current.Title, Uncommitted: saved.Uncommitted, CommitErr: saved.CommitErr}
	if revisions, err := s.history.Log(ctx, id.Path(), 1); err == nil && len(revisions) > 0 {
		deleted.Commit = revisions[0].Commit
	}
	return deleted, nil
}
