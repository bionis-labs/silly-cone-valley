package sharefs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
		if err := write(root, id.String()+"/"+f.File.StoredName(), f); err != nil {
			return errors.Join(fmt.Errorf("sharefs: write %s: %w", f.File.Name, err), root.RemoveAll(id.String()))
		}
	}
	return nil
}

func write(root *os.Root, name string, f shares.Stored) error {
	if _, err := f.Body.Seek(0, io.SeekStart); err != nil {
		return err
	}
	out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	sum := sha256.New()
	_, err = io.CopyN(io.MultiWriter(out, sum), f.Body, int64(f.File.Size))
	if err := errors.Join(ignoreEnd(err), out.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != f.File.Hash {
		return fmt.Errorf("%w: files: %s changed while it was shared", domain.ErrInvalid, f.File.Name)
	}
	return nil
}

func ignoreEnd(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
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
