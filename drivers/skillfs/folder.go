package skillfs

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

const maxFolderEntries = 4 * domain.MaxSkillFiles

func (l *Library) ReadFolder(ctx context.Context, folder string) (skills.Folder, error) {
	return readFolder(ctx, folder)
}

func readFolder(ctx context.Context, folder string) (skills.Folder, error) {
	info, err := os.Lstat(folder)
	switch {
	case err != nil:
		return skills.Folder{}, fmt.Errorf("%w: that folder cannot be opened: %v", domain.ErrInvalid, err)
	case info.Mode()&fs.ModeSymlink != 0:
		return skills.Folder{}, fmt.Errorf("%w: that path is a link, and links are not followed. Name the folder itself", domain.ErrInvalid)
	case !info.IsDir():
		return skills.Folder{}, fmt.Errorf("%w: that is not a folder", domain.ErrInvalid)
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return skills.Folder{}, fmt.Errorf("%w: that folder cannot be opened: %v", domain.ErrInvalid, err)
	}
	defer root.Close()
	var out skills.Folder
	var files, entries int
	walk := func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entries++; entries > maxFolderEntries {
			return fmt.Errorf("%w: the folder holds more than %d entries, which is not a skill", domain.ErrTooLarge, maxFolderEntries)
		}
		if strings.HasPrefix(d.Name(), ".") {
			out.Skipped = append(out.Skipped, name)
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			return fmt.Errorf("%w: %s is a link, and a skill folder has none. Links are never followed", domain.ErrInvalid, name)
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%w: %s is not a plain file", domain.ErrInvalid, name)
		}
		fileInfo, err := d.Info()
		if err != nil {
			return err
		}
		if linkCount(fileInfo) > 1 {
			return fmt.Errorf("%w: %s has more than one name on disk (a hard link), and a skill folder has none", domain.ErrInvalid, name)
		}
		if files++; files > domain.MaxSkillFiles {
			return fmt.Errorf("%w: the folder holds more than %d files, the most a skill has", domain.ErrTooLarge, domain.MaxSkillFiles)
		}
		data, err := readPlainFile(root, name, fileInfo)
		if err != nil {
			return err
		}
		out.Files = append(out.Files, domain.SkillFileData{Path: filepath.ToSlash(name), Data: data})
		return nil
	}
	if err := fs.WalkDir(root.FS(), ".", walk); err != nil {
		return skills.Folder{}, err
	}
	return out, nil
}

func readPlainFile(root *os.Root, name string, listed fs.FileInfo) ([]byte, error) {
	file, err := root.OpenFile(filepath.ToSlash(name), os.O_RDONLY|nonBlocking, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(listed, opened) {
		return nil, fmt.Errorf("%w: %s changed while it was read, so nothing was read", domain.ErrInvalid, name)
	}
	return io.ReadAll(io.LimitReader(file, domain.MaxSkillBytes+1))
}
