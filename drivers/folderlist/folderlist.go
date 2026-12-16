package folderlist

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var errTooMany = errors.New("too many files")

func Walk(ctx context.Context, folder domain.Repository) (domain.Manifest, error) {
	return walk(ctx, os.DirFS(folder.String()), folder.String())
}

func walk(ctx context.Context, fsys fs.FS, top string) (domain.Manifest, error) {
	entries := make([]domain.ManifestEntry, 0, 1024)
	err := fs.WalkDir(fsys, ".", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil && rel == ".":
			return err
		case err != nil:
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		case rel == ".":
			return nil
		}
		if !utf8.ValidString(d.Name()) {
			return fmt.Errorf("%w: %s holds a name that is not valid UTF-8 text, %q. The engine keeps the list of a folder root's files as text, so rename it or move it out of the folder", domain.ErrInvalid, top, rel)
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == domain.WorkFolder {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if len(entries) == domain.MaxManifestEntries {
			return errTooMany
		}
		entries = append(entries, domain.ManifestEntry{Path: rel, Size: info.Size(), ModTime: info.ModTime().UnixNano(), Mode: info.Mode()})
		return nil
	})
	if errors.Is(err, errTooMany) {
		return domain.Manifest{}, fmt.Errorf("%w: %s holds more than %d files. The engine lists every file of a folder root when a task starts and when it hands in, so a folder that big cannot be a root", domain.ErrInvalid, top, domain.MaxManifestEntries)
	}
	if errors.Is(err, domain.ErrInvalid) {
		return domain.Manifest{}, err
	}
	if err != nil {
		return domain.Manifest{}, fmt.Errorf("folderlist: list %s: %w", top, err)
	}
	return domain.NewManifest(entries)
}

type entryDTO struct {
	Path    string      `json:"p"`
	Size    int64       `json:"s"`
	ModTime int64       `json:"t"`
	Mode    fs.FileMode `json:"m"`
}

type Lists struct{ dir string }

func New(dir string) Lists { return Lists{dir: dir} }

func fileOf(task domain.TaskID, root domain.RootID) string {
	return path.Join(task.String(), root.String()+".json")
}

func (l Lists) open() (*os.Root, error) {
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return nil, fmt.Errorf("folderlist: make %s: %w", l.dir, err)
	}
	return os.OpenRoot(l.dir)
}

func (l Lists) Keep(task domain.TaskID, root domain.RootID, m domain.Manifest) error {
	entries := m.Entries()
	dtos := make([]entryDTO, len(entries))
	for i, e := range entries {
		dtos[i] = entryDTO(e)
	}
	data, err := json.Marshal(dtos)
	if err != nil {
		return err
	}
	dir, err := l.open()
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.MkdirAll(task.String(), 0o700); err != nil {
		return fmt.Errorf("folderlist: make the list folder of %s: %w", task, err)
	}
	name := fileOf(task, root)
	temporary := name + ".tmp-" + rand.Text()
	defer dir.Remove(temporary)
	if err := dir.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("folderlist: write %s: %w", name, err)
	}
	return dir.Rename(temporary, name)
}

func (l Lists) Kept(task domain.TaskID, root domain.RootID) (domain.Manifest, error) {
	dir, err := l.open()
	if err != nil {
		return domain.Manifest{}, err
	}
	defer dir.Close()
	data, err := dir.ReadFile(fileOf(task, root))
	if err != nil {
		return domain.Manifest{}, fmt.Errorf("folderlist: read the list of the root %s: %w", root, err)
	}
	var dtos []entryDTO
	if err := json.Unmarshal(data, &dtos); err != nil {
		return domain.Manifest{}, fmt.Errorf("folderlist: read the list of the root %s: %w", root, err)
	}
	entries := make([]domain.ManifestEntry, len(dtos))
	for i, e := range dtos {
		entries[i] = domain.ManifestEntry(e)
	}
	return domain.NewManifest(entries)
}

func (l Lists) Prune(keep func(domain.TaskID) bool) error {
	dir, err := l.open()
	if err != nil {
		return err
	}
	defer dir.Close()
	names, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range names {
		id, err := domain.ParseTaskID(n.Name())
		if err != nil || keep(id) {
			continue
		}
		errs = append(errs, dir.RemoveAll(n.Name()))
	}
	return errors.Join(errs...)
}
