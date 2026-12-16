package skillfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type Owner struct {
	dir string
}

func NewOwner(dir string) *Owner { return &Owner{dir: dir} }

func (o *Owner) Dir() string { return o.dir }

func (o *Owner) Names(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(o.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("skillfs: list the owner's skills: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if info, err := os.Stat(filepath.Join(o.dir, e.Name())); err == nil && info.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}
