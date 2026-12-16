package records

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const ownerAuthor = "owner"

type EditInput struct {
	ID       string
	BaseHash string
	Title    string
	Body     string
}

type Edited struct {
	ID          string
	BaseHash    string
	Updated     time.Time
	Revision    *Revision
	Uncommitted string
	CommitErr   error
}

func parseBaseHash(s string) (string, error) {
	if len(s) != 64 || strings.ContainsFunc(s, func(r rune) bool { return !('0' <= r && r <= '9' || 'a' <= r && r <= 'f') }) {
		return "", &domain.ValidationError{Field: "base_hash", Reason: "must be the 64 character hash that the record page gave"}
	}
	return s, nil
}

func (s *Service) Edit(ctx context.Context, in EditInput) (Edited, error) {
	id, err := domain.ParseRecordID(in.ID)
	if err != nil {
		return Edited{}, err
	}
	baseHash, err := parseBaseHash(in.BaseHash)
	if err != nil {
		return Edited{}, err
	}
	select {
	case <-s.ready:
	case <-ctx.Done():
		return Edited{}, ctx.Err()
	}
	s.syncIfDue(ctx)
	idx, _, _ := s.view()
	e, ok := idx.byID[id]
	if !ok {
		return Edited{}, domain.NotFound("record", id)
	}
	found, err := s.vault.Read(ctx, e.path)
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, ErrNotListed):
		return Edited{}, domain.NotFound("record", id)
	case err != nil:
		return Edited{}, err
	}
	if reason := found.ReadOnlyReason(); reason != "" {
		return Edited{}, &ReadOnlyError{Reason: reason}
	}
	at := s.env.Now()
	if _, err := found.Record.WithEdit(in.Title, in.Body, at); err != nil {
		return Edited{}, err
	}
	replaced, err := s.vault.Replace(ctx, e.pathID, baseHash, Replacement{Title: in.Title, Body: in.Body, Updated: at})
	if err != nil {
		return Edited{}, err
	}
	front := replaced.Record.Front()
	defer s.put(Found{ID: e.pathID, Path: e.path, Record: replaced.Record, Hash: replaced.Hash})
	edited := Edited{ID: id.String(), BaseHash: replaced.Hash, Updated: front.Updated}
	if err := s.history.Commit(ctx, Commit{
		ID: e.pathID, Author: ownerAuthor, Subject: ownerAuthor + ": edited " + front.Title, Item: cmp.Or(front.Item, domain.RecordUnset), Run: cmp.Or(front.Run.String(), domain.RecordUnset),
	}); err != nil {
		edited.Uncommitted, edited.CommitErr = "the commit failed", err
		if failure, ok := errors.AsType[*CommitFailure](err); ok {
			edited.Uncommitted = failure.Reason
		}
		return edited, nil
	}
	if revisions, err := s.history.Log(ctx, e.path, 1); err == nil && len(revisions) > 0 {
		edited.Revision = &revisions[0]
	}
	return edited, nil
}
