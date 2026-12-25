package records

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var ErrNamesTaken = errors.New("every name the vault would try is taken")

const (
	ReasonUnreadable = "This record could not be read, so it cannot be edited here. Fix its front matter in the vault folder."
	ReasonLegacy     = "This note was saved in an older format and cannot be edited here. Open it in the vault folder."
	ReasonKnowledge  = "This is a knowledge entry. Change it on the Knowledge page."
)

var ErrScanFailed = errors.New(ProblemScan)

var ErrReadOnly = errors.New("the record is read-only here")

type ReadOnlyError struct{ Reason string }

func (e *ReadOnlyError) Error() string { return e.Reason }

func (e *ReadOnlyError) Is(target error) bool { return target == ErrReadOnly }

type EditConflict struct {
	Hash     string
	Record   domain.Record
	Readable bool
}

func (e *EditConflict) Error() string { return "the record changed since it was opened" }

func (e *EditConflict) Is(target error) bool { return target == domain.ErrConflict }

var ErrNotListed = fmt.Errorf("%w: the vault does not list this file", domain.ErrInvalid)

type Found struct {
	ID        domain.RecordID
	Path      string
	Record    domain.Record
	Problem   string
	Raw       string
	NotRecord bool
	Legacy    bool
	Hash      string
}

func (f Found) Readable() bool { return f.Problem == "" && !f.NotRecord }

func (f Found) ReadOnlyReason() string {
	switch {
	case !f.Readable():
		return ReasonUnreadable
	case f.Legacy:
		return ReasonLegacy
	case f.Record.Front().Type == domain.RecordKnowledge:
		return ReasonKnowledge
	}
	return ""
}

type Read struct {
	Found Found
	Err   error
}

type Vault interface {
	Create(ctx context.Context, r domain.Record) (domain.RecordID, error)
	Scan(ctx context.Context, folder string, each func(Found) error) error
	Read(ctx context.Context, path string) (Found, error)
	ReadMany(ctx context.Context, paths []string) []Read
	Replace(ctx context.Context, id domain.RecordID, baseHash string, edit Replacement) (Replaced, error)
	Dir() string
}

type Replacement struct {
	Title   string
	Body    string
	Updated time.Time
}

type Replaced struct {
	Record domain.Record
	Hash   string
}

type Commit struct {
	ID      domain.RecordID
	Moved   domain.RecordID
	Author  string
	Subject string
	Item    string
	Run     string
	Since   time.Time
}

type Changes struct {
	Head   string
	Paths  []string
	Rescan bool
}

type CommitFailure struct {
	Reason string
	Cause  error
}

func (f *CommitFailure) Error() string { return f.Reason + ": " + f.Cause.Error() }

func (f *CommitFailure) Unwrap() error { return f.Cause }

type Revision struct {
	Commit  string
	At      time.Time
	Author  string
	Subject string
}

type RevisionDiff struct {
	Commit    string
	Text      string
	Truncated bool
}

type State struct {
	Problem string
	Detail  string
	Waiting int
}

type DecidedAt struct {
	Item  string
	Since time.Time
}

type History interface {
	Commit(ctx context.Context, c Commit) error
	Sync(ctx context.Context, knownHead string) (Changes, error)
	Log(ctx context.Context, path string, limit int) ([]Revision, error)
	Diff(ctx context.Context, path, commit string) (RevisionDiff, error)
	DecidedItems(ctx context.Context) ([]string, error)
	DecidedAt(ctx context.Context) ([]DecidedAt, error)
	State() State
}

type Environment interface {
	Now() time.Time
}
