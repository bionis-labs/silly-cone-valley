package sharefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	downloadMode    = 0o644
	maxSameNames    = 999
	downloadsFolder = "Downloads"
)

type Downloads struct{ Dir string }

func (d Downloads) folder() (string, error) {
	if d.Dir != "" {
		return d.Dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("sharefs: find the home folder: %w", err)
	}
	return filepath.Join(home, downloadsFolder), nil
}

func (d Downloads) Save(ctx context.Context, name string, body io.Reader) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	base := filepath.Base(name)
	if base == "." || base == ".." || base == string(filepath.Separator) {
		return "", fmt.Errorf("sharefs: %q is not a file name", name)
	}
	dir, err := d.folder()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, folderMode); err != nil {
		return "", fmt.Errorf("sharefs: make the Downloads folder: %w", err)
	}
	f, saved, err := createFresh(dir, base)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, body); err != nil {
		return "", errors.Join(fmt.Errorf("sharefs: write %s: %w", saved, err), f.Close(), os.Remove(f.Name()))
	}
	if err := f.Close(); err != nil {
		return "", errors.Join(fmt.Errorf("sharefs: write %s: %w", saved, err), os.Remove(f.Name()))
	}
	return saved, nil
}

func createFresh(dir, base string) (*os.File, string, error) {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem, ext = base, ""
	}
	for n := 0; n <= maxSameNames; n++ {
		candidate := base
		if n > 0 {
			candidate = stem + " (" + strconv.Itoa(n) + ")" + ext
		}
		f, err := os.OpenFile(filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, downloadMode)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", fmt.Errorf("sharefs: create %s: %w", candidate, err)
		}
		return f, candidate, nil
	}
	return nil, "", fmt.Errorf("sharefs: %d files named like %s already sit in the Downloads folder", maxSameNames+1, base)
}

type Uploads struct{ Dir string }

func (u Uploads) Save(ctx context.Context, name string, body io.Reader) (string, error) {
	saved, err := Downloads(u).Save(ctx, name, body)
	if err != nil {
		return "", err
	}
	return filepath.Join(u.Dir, saved), nil
}
