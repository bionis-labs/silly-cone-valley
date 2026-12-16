package folderfs

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
)

func (Disk) Walk(ctx context.Context, root string, since time.Duration, limit int) (city.Scan, error) {
	scan := city.Scan{Files: []city.File{}}
	cutoff := time.Now().Add(-since)
	err := filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil && full == root:
			return err
		case err != nil:
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		case entry.IsDir():
			if full != root && city.SkipFolder(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		case !entry.Type().IsRegular():
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if len(scan.Files) == limit {
			scan.Truncated = true
			return fs.SkipAll
		}
		rel, err := filepath.Rel(root, full)
		if err != nil {
			return nil
		}
		file := city.File{Path: filepath.ToSlash(rel), Size: info.Size()}
		if info.ModTime().After(cutoff) {
			file.Churn = 1
		}
		scan.Files = append(scan.Files, file)
		return nil
	})
	return scan, err
}

func (Disk) Read(_ context.Context, root, file string, limit int) (city.FileData, error) {
	opened, err := os.OpenRoot(root)
	if err != nil {
		return city.FileData{}, err
	}
	defer opened.Close()
	f, err := opened.Open(file)
	if err != nil {
		return city.FileData{}, fmt.Errorf("%w: %v", fs.ErrNotExist, err)
	}
	defer f.Close()
	info, err := f.Stat()
	switch {
	case err != nil:
		return city.FileData{}, err
	case !info.Mode().IsRegular():
		return city.FileData{}, fmt.Errorf("%s is not a plain file: %w", file, fs.ErrNotExist)
	case info.Size() > int64(limit):
		return city.FileData{}, fmt.Errorf("%w: files: %s is over %d MB, the most the app shows", domain.ErrInvalid, path.Base(file), limit>>20)
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	return city.FileData{Data: data, ModTime: info.ModTime()}, err
}
