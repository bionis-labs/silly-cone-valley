package sharefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
)

const (
	fileMode   = 0o444
	folderMode = 0o755
)

type Store struct{ dir string }

func New(dir string) *Store { return &Store{dir: dir} }

func (s *Store) open() (*os.Root, error) {
	if err := os.MkdirAll(s.dir, folderMode); err != nil {
		return nil, fmt.Errorf("sharefs: make the shared folder: %w", err)
	}
	return os.OpenRoot(s.dir)
}

func (s *Store) Put(ctx context.Context, id domain.ShareID, files []shares.Stored) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := s.open()
	if err != nil {
		return fmt.Errorf("sharefs: open the shared folder: %w", err)
	}
	defer root.Close()
	if err := root.Mkdir(id.String(), folderMode); err != nil {
		return fmt.Errorf("sharefs: make the folder of share %s: %w", id, err)
	}
	for _, f := range files {
		if err := root.WriteFile(id.String()+"/"+f.Name, f.Data, fileMode); err != nil {
			return errors.Join(fmt.Errorf("sharefs: write %s: %w", f.Name, err), root.RemoveAll(id.String()))
		}
	}
	return nil
}

func (s *Store) Open(ctx context.Context, id domain.ShareID, name string) (io.ReadSeekCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !fs.ValidPath(name) {
		return nil, domain.NotFound("share file", id)
	}
	root, err := s.open()
	if err != nil {
		return nil, fmt.Errorf("sharefs: open the shared folder: %w", err)
	}
	defer root.Close()
	full := id.String() + "/" + name
	info, err := root.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, domain.NotFound("share file", id)
	case err != nil:
		return nil, fmt.Errorf("sharefs: look at %s: %w", name, err)
	case !info.Mode().IsRegular():
		return nil, domain.NotFound("share file", id)
	}
	return root.Open(full)
}

func (s *Store) Remove(ctx context.Context, id domain.ShareID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := s.open()
	if err != nil {
		return fmt.Errorf("sharefs: open the shared folder: %w", err)
	}
	defer root.Close()
	if err := root.RemoveAll(id.String()); err != nil {
		return fmt.Errorf("sharefs: remove the folder of share %s: %w", id, err)
	}
	return nil
}
