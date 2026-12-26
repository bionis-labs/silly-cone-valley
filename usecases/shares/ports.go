package shares

import (
	"context"
	"io"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Repository interface {
	AddShare(ctx context.Context, s domain.Share, events ...domain.Event) error
	UpdateShare(ctx context.Context, id domain.ShareID, change func(domain.Share) (domain.Share, []domain.Event, error)) (domain.Share, error)
	GetShare(ctx context.Context, id domain.ShareID) (domain.Share, error)
	Shares(ctx context.Context, filter Filter) (Listing, error)
}

type Filter struct {
	Persona domain.PersonaID
	Task    domain.TaskID
}

type Shared struct {
	Seq   uint64
	Share domain.Share
}

type Listing struct {
	AsOf   uint64
	Shares []Shared
}

type Stored struct {
	File domain.SharedFile
	Body io.ReadSeeker
}

type Files interface {
	Put(ctx context.Context, id domain.ShareID, files []Stored) error
	Open(ctx context.Context, id domain.ShareID, name string) (io.ReadSeekCloser, error)
	Remove(ctx context.Context, id domain.ShareID) error
}

type RunFolders interface {
	OpenIn(ctx context.Context, folders []string, path string) (io.ReadSeekCloser, error)
}

type Disk interface {
	Files
	RunFolders
}

type Downloads interface {
	Save(ctx context.Context, name string, body io.Reader) (string, error)
}

type Places interface {
	OriginOf(ctx context.Context, run domain.RunID) (domain.AskOrigin, error)
	FoldersOf(ctx context.Context, run domain.RunID) ([]string, error)
}

type Environment interface {
	Now() time.Time
	NewID() string
}
