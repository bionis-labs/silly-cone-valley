package offerfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

const (
	copiedFileMode   = 0o444
	copiedFolderMode = 0o755
)

type Copies struct {
	folder string
}

func New(folder string) *Copies { return &Copies{folder: folder} }

func (c *Copies) open(dir string, create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(dir, copiedFolderMode); err != nil {
			return nil, fmt.Errorf("offerfs: make the run's folder: %w", err)
		}
	}
	return os.OpenRoot(dir)
}

func (c *Copies) Place(ctx context.Context, dir string, files map[string][]byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := c.open(dir, true)
	if err != nil {
		return fmt.Errorf("offerfs: open the run's folder: %w", err)
	}
	defer root.Close()
	if err := root.RemoveAll(c.folder); err != nil {
		return fmt.Errorf("offerfs: remove the old copies: %w", err)
	}
	for name, data := range files {
		if err := c.write(root, name, data); err != nil {
			return errors.Join(err, root.RemoveAll(c.folder))
		}
	}
	return nil
}

func (c *Copies) write(root *os.Root, name string, data []byte) error {
	if !fs.ValidPath(name) || name == "." {
		return fmt.Errorf("offerfs: %q is not a plain relative name", name)
	}
	full := path.Join(c.folder, name)
	if err := root.MkdirAll(path.Dir(full), copiedFolderMode); err != nil {
		return fmt.Errorf("offerfs: make a folder for %s: %w", name, err)
	}
	if err := root.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("offerfs: replace %s: %w", name, err)
	}
	if err := root.WriteFile(full, data, copiedFileMode); err != nil {
		return fmt.Errorf("offerfs: copy %s: %w", name, err)
	}
	return nil
}

func (c *Copies) Put(ctx context.Context, dir, name string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := c.open(dir, true)
	if err != nil {
		return fmt.Errorf("offerfs: open the run's folder: %w", err)
	}
	defer root.Close()
	return c.write(root, name, data)
}

func (c *Copies) Drop(ctx context.Context, dir, name string) error {
	if !fs.ValidPath(name) {
		return fmt.Errorf("offerfs: %q is not a plain relative name", name)
	}
	root, err := c.open(dir, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("offerfs: open the run's folder: %w", err)
	}
	defer root.Close()
	if err := root.Remove(path.Join(c.folder, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("offerfs: remove %s: %w", name, err)
	}
	return nil
}

func (c *Copies) Discard(ctx context.Context, dir string) error {
	root, err := c.open(dir, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("offerfs: open the run's folder: %w", err)
	}
	defer root.Close()
	if err := root.RemoveAll(c.folder); err != nil {
		return fmt.Errorf("offerfs: remove the copies: %w", err)
	}
	_ = os.Remove(dir)
	return nil
}

func (c *Copies) DiscardAll(ctx context.Context, runsDir string) error {
	entries, err := os.ReadDir(runsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("offerfs: list the run folders: %w", err)
	}
	var failures []error
	for _, e := range entries {
		if e.IsDir() {
			failures = append(failures, c.Discard(ctx, filepath.Join(runsDir, e.Name())))
		}
	}
	return errors.Join(failures...)
}
