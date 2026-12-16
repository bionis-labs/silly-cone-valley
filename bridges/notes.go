package bridges

import (
	"context"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

type recordNotes struct {
	records *records.Service
	log     *slog.Logger
}

var (
	_ memory.Notes    = recordNotes{}
	_ proposals.Notes = recordNotes{}
)

func (n recordNotes) Save(ctx context.Context, persona domain.PersonaID, run domain.RunID, note memory.Note) error {
	view, err := n.records.Write(ctx, records.Draft{
		Type: string(domain.RecordNote), Author: persona.String(), Title: note.Title, Body: note.Text, Run: run.String(), At: note.At,
	})
	if err == nil && view.Uncommitted != "" && n.log != nil {
		n.log.WarnContext(ctx, "bridges: a saved note is not committed yet", "note", view.ID, "reason", view.Uncommitted, "error", view.CommitErr)
	}
	return err
}

func (n recordNotes) List(ctx context.Context, persona domain.PersonaID) ([]memory.Note, error) {
	views, err := n.records.Collect(ctx, records.CollectInput{Type: string(domain.RecordNote), Author: persona.String()})
	notes := make([]memory.Note, 0, len(views))
	for _, v := range views {
		notes = append(notes, memory.Note{ID: v.ID, Title: v.Title, Text: v.Body, At: v.Created})
	}
	return notes, err
}

func (n recordNotes) Find(ctx context.Context, persona domain.PersonaID, note domain.Note, at time.Time) (domain.RecordID, bool, error) {
	views, err := n.records.Collect(ctx, records.CollectInput{Type: string(domain.RecordNote), Author: persona.String()})
	if err != nil {
		return "", false, err
	}
	for _, v := range views {
		if v.Title == note.Title() && v.Body == note.Text() && v.DecidedBy == domain.RecordAuthorOwner.String() && v.Created.Equal(at.UTC().Truncate(time.Second)) {
			return domain.RecordID(v.ID), true, nil
		}
	}
	return "", false, nil
}

func (n recordNotes) SaveAccepted(ctx context.Context, persona domain.PersonaID, run domain.RunID, note domain.Note, at time.Time) (domain.RecordID, error) {
	view, err := n.records.Write(ctx, records.Draft{
		Type: string(domain.RecordNote), Author: persona.String(), DecidedBy: domain.RecordAuthorOwner.String(), Title: note.Title(), Body: note.Text(), Run: run.String(), At: at,
	})
	if err == nil && view.Uncommitted != "" && n.log != nil {
		n.log.WarnContext(ctx, "bridges: an accepted note is not committed yet", "note", view.ID, "reason", view.Uncommitted, "error", view.CommitErr)
	}
	return domain.RecordID(view.ID), err
}
