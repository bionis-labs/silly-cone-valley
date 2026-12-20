package folderfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
)

type Disk struct{}

func New() Disk { return Disk{} }

func (Disk) Folders(_ context.Context, path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, translate(path, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("folderfs: %w: %s", folders.ErrNotFolder, path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, translate(path, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func (Disk) Files(_ context.Context, path string) ([]folders.File, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, translate(path, err)
	}
	files := make([]folders.File, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && entry.Type()&fs.ModeSymlink != 0 {
			info, err = os.Stat(filepath.Join(path, entry.Name()))
		}
		if err == nil && info.Mode().IsRegular() {
			files = append(files, folders.File{Name: entry.Name(), Size: info.Size()})
		}
	}
	return files, nil
}

func (Disk) IsRepository(_ context.Context, path string) bool {
	_, err := os.Lstat(filepath.Join(path, ".git"))
	return err == nil
}

func translate(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return fmt.Errorf("folderfs: %w: %s", folders.ErrNoFolder, path)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("folderfs: %w: %s", folders.ErrNoAccess, path)
	}
	return fmt.Errorf("folderfs: %s: %w", path, err)
}
