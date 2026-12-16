package gate

import (
	"context"
	"errors"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var ErrTreeTooLarge = errors.New("gate: the tree of the commit is too large to list")

type EntryKind int

const (
	EntryFile EntryKind = iota + 1
	EntryFolder
	EntrySymlink
	EntrySubmodule
	EntryOther
)

type Entry struct {
	Kind EntryKind
	Size int64
	ID   domain.GitHash
}

type Listing map[string]Entry

type Tree interface {
	Changes(ctx context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error)
	Listing(ctx context.Context, root string, commit domain.GitHash) (Listing, error)
	Contents(ctx context.Context, root string, files []Entry) ([][]byte, error)
}

type Facts interface {
	Evidence(ctx context.Context, task domain.Task) (domain.ResearchEvidence, error)
}

type Clock interface {
	Now() time.Time
}
