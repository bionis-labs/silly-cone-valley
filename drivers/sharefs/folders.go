package sharefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Folders struct{}

func (Folders) OpenIn(ctx context.Context, folders []string, path string) (io.ReadSeekCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path == "" || strings.ContainsRune(path, 0) {
		return nil, fmt.Errorf("%w: files: a path is empty", domain.ErrInvalid)
	}
	if len(folders) == 0 {
		return nil, fmt.Errorf("%w: this run has no folder to read from", domain.ErrNotFound)
	}
	target := path
	if !filepath.IsAbs(target) {
		target = filepath.Join(folders[0], target)
	}
	target = filepath.Clean(target)
	for _, folder := range folders {
		rel, err := filepath.Rel(folder, target)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		return openPlain(folder, rel, path)
	}
	return nil, fmt.Errorf("%w: files: %s is not inside this run's folders", domain.ErrInvalid, path)
}

func openPlain(folder, rel, shown string) (_ io.ReadSeekCloser, err error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("%w: the folder of %s cannot be opened", domain.ErrNotFound, shown)
	}
	defer root.Close()
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i := range parts {
		info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("%w: %s does not exist", domain.ErrNotFound, shown)
		case err != nil:
			return nil, fmt.Errorf("%w: files: %s cannot be read: %v", domain.ErrInvalid, shown, err)
		case info.Mode()&fs.ModeSymlink != 0:
			return nil, fmt.Errorf("%w: files: %s goes through a link, and links are never followed", domain.ErrInvalid, shown)
		case i == len(parts)-1 && !info.Mode().IsRegular():
			return nil, fmt.Errorf("%w: files: %s is not a plain file", domain.ErrInvalid, shown)
		}
	}
	file, err := root.OpenFile(filepath.ToSlash(rel), os.O_RDONLY|nonBlocking, 0)
	if err != nil {
		return nil, fmt.Errorf("%w: files: %s cannot be opened: %v", domain.ErrInvalid, shown, err)
	}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: files: %s is not a plain file", domain.ErrInvalid, shown)
	}
	if info.Size() > domain.MaxShareBytes {
		return nil, fmt.Errorf("%w: files: %s is %s and at most %s a share are allowed", domain.ErrInvalid, shown, domain.ShareSizeText(int(info.Size())), domain.ShareSizeText(domain.MaxShareBytes))
	}
	return file, nil
}
