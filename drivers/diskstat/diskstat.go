package diskstat

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
)

// shortcut: stops counting after 200000 entries, raise it if a transcript folder ever grows past that
const maxEntries = 200_000

type Disk struct{}

func New() Disk { return Disk{} }

func (d Disk) Inspect(ctx context.Context, path string) (footprint.Stat, error) {
	if !strings.ContainsRune(path, '*') {
		return d.inspectOne(ctx, path)
	}
	matches, err := filepath.Glob(path)
	if err != nil {
		return footprint.Stat{}, err
	}
	var total footprint.Stat
	for _, match := range matches {
		stat, err := d.inspectOne(ctx, match)
		if err != nil {
			return footprint.Stat{}, err
		}
		total.Exists = total.Exists || stat.Exists
		total.Bytes += stat.Bytes
		if stat.LastWrite.After(total.LastWrite) {
			total.LastWrite = stat.LastWrite
		}
	}
	return total, nil
}

func (Disk) inspectOne(ctx context.Context, path string) (footprint.Stat, error) {
	root, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return footprint.Stat{}, nil
	}
	if err != nil {
		return footprint.Stat{}, err
	}
	stat := footprint.Stat{Exists: true, LastWrite: root.ModTime()}
	seen := 0
	walkErr := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return ctx.Err()
		}
		if seen++; seen > maxEntries {
			return filepath.SkipAll
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if info.Mode().IsRegular() {
			stat.Bytes += info.Size()
		}
		if info.ModTime().After(stat.LastWrite) {
			stat.LastWrite = info.ModTime()
		}
		return nil
	})
	return stat, walkErr
}
