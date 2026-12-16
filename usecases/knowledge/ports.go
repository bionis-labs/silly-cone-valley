package knowledge

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

type Vault interface {
	Scan(ctx context.Context, folder string, each func(records.Found) error) error
	Read(ctx context.Context, path string) (records.Found, error)
	Create(ctx context.Context, r domain.Record) (domain.RecordID, error)
	Rewrite(ctx context.Context, from domain.RecordID, baseHash string, next domain.Record) (string, error)
	Remove(ctx context.Context, id domain.RecordID, baseHash string) error
	Recover(ctx context.Context, id domain.RecordID) (records.Found, error)
}

type History interface {
	Commit(ctx context.Context, c records.Commit) error
	Log(ctx context.Context, path string, limit int) ([]records.Revision, error)
	Diff(ctx context.Context, path, commit string) (records.RevisionDiff, error)
}

type Project struct {
	ID    domain.ProjectID
	Name  string
	Roots []domain.RootID
}

type Places interface {
	Projects(ctx context.Context) ([]Project, error)
	Name(ctx context.Context, persona domain.PersonaID) string
	Researched(ctx context.Context, task string) bool
}

type Copies interface {
	Place(ctx context.Context, dir string, files map[string][]byte) error
	Put(ctx context.Context, dir, name string, data []byte) error
	Drop(ctx context.Context, dir, name string) error
	Discard(ctx context.Context, dir string) error
	DiscardAll(ctx context.Context, runsDir string) error
}

type Environment interface {
	Now() time.Time
}
