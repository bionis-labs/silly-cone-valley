package skillfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	copiedFileMode   = 0o444
	copiedFolderMode = 0o755
)

func (l *Library) Place(ctx context.Context, dir string, packages []domain.SkillPackage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, copiedFolderMode); err != nil {
		return fmt.Errorf("skillfs: make the run's folder: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("skillfs: open the run's folder: %w", err)
	}
	defer root.Close()
	if err := discardIn(root); err != nil {
		return err
	}
	for _, pkg := range packages {
		for _, f := range pkg.Contents() {
			name := path.Join(domain.RunSkillsFolderName, pkg.ID().String(), f.Path)
			if err := root.MkdirAll(path.Dir(name), copiedFolderMode); err != nil {
				return errors.Join(fmt.Errorf("skillfs: make a folder for %s: %w", name, err), discardIn(root))
			}
			if err := root.WriteFile(name, f.Data, copiedFileMode); err != nil {
				return errors.Join(fmt.Errorf("skillfs: copy %s: %w", name, err), discardIn(root))
			}
		}
	}
	return nil
}

func (l *Library) Discard(ctx context.Context, dir string) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("skillfs: open the run's folder: %w", err)
	}
	defer root.Close()
	return discardIn(root)
}

func (l *Library) DiscardAll(ctx context.Context, runsDir string) error {
	entries, err := os.ReadDir(runsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("skillfs: list the run folders: %w", err)
	}
	var failures []error
	for _, e := range entries {
		if e.IsDir() {
			failures = append(failures, l.Discard(ctx, filepath.Join(runsDir, e.Name())))
		}
	}
	return errors.Join(failures...)
}

func discardIn(root *os.Root) error {
	if err := root.RemoveAll(domain.RunSkillsFolderName); err != nil {
		return fmt.Errorf("skillfs: remove the skill copies: %w", err)
	}
	return nil
}
