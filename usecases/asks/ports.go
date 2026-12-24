package asks

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type Repository interface {
	AddAsk(ctx context.Context, a domain.Ask, events ...domain.Event) error
	UpdateAsk(ctx context.Context, id domain.AskID, change func(domain.Ask) (domain.Ask, []domain.Event, error)) (domain.Ask, error)
	GetAsk(ctx context.Context, id domain.AskID) (domain.Ask, error)
	Asks(ctx context.Context, closed int) (Snapshot, error)
	Undelivered(ctx context.Context) ([]domain.Ask, error)
	AskedBy(ctx context.Context, persona domain.PersonaID) ([]Asked, error)
	HandedTo(ctx context.Context, persona domain.PersonaID) ([]Asked, error)
}

type Asked struct {
	Seq uint64
	Ask domain.Ask
}

type Snapshot struct {
	AsOf   uint64
	Open   []domain.Ask
	Closed []domain.Ask
}

type Environment interface {
	Now() time.Time
	NewID() string
	After(d time.Duration) <-chan time.Time
}

type Events interface {
	Stream(ctx context.Context, after uint64, send func(feed.Entry) error) error
}

type Standing struct {
	Title   string
	Open    bool
	Project domain.ProjectID
}

type Places interface {
	OriginOf(ctx context.Context, run domain.RunID) (domain.AskOrigin, error)
	Standing(ctx context.Context, origin domain.AskOrigin) (Standing, error)
}

type Recipients interface {
	OnFloor(ctx context.Context, persona domain.PersonaID) (bool, error)
	LiveOf(ctx context.Context, persona domain.PersonaID) (run.LiveRun, bool, error)
	SendToRun(ctx context.Context, persona domain.PersonaID, run domain.RunID, text string, byOwner bool) error
	SendToConversation(ctx context.Context, persona domain.PersonaID, text string, byOwner bool) (domain.RunID, error)
	Colleague(ctx context.Context, persona domain.PersonaID) (Colleague, error)
	Colleagues(ctx context.Context, role domain.Role) ([]Colleague, error)
	HandTo(ctx context.Context, persona domain.PersonaID, text string) (domain.RunID, bool, error)
	Board(ctx context.Context, marker string) (string, error)
}

type Colleague struct {
	ID   domain.PersonaID
	Name string
	Role domain.Role
	Free bool

	Projects  []domain.ProjectID
	IdleSince time.Time

	Doing   string
	Project string
}

type Observer interface {
	AsksChanged()
}
