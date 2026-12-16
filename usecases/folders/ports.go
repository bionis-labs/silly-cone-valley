package folders

import (
	"context"
	"errors"
)

var (
	ErrNoFolder  = errors.New("no folder at that path")
	ErrNotFolder = errors.New("not a folder")
	ErrNoAccess  = errors.New("the folder cannot be listed")
)

type Disk interface {
	Folders(ctx context.Context, path string) ([]string, error)
	IsRepository(ctx context.Context, path string) bool
}

type Branches interface {
	CurrentBranch(ctx context.Context, path string) (string, error)
}
