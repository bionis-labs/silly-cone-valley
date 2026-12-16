package vaultfs

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	maxSameNames = 100
	maxFileBytes = 1 << 20
)

type Vault struct {
	root    *os.Root
	git     *repo
	blocked map[string]blockedFolder
	edits   sync.Mutex
}

var _ records.Vault = (*Vault)(nil)

func Open(dir string, git Git) (*Vault, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("vaultfs: locate the vault folder: %w", err)
	}
	if err := os.MkdirAll(absolute, 0o700); err != nil {
		return nil, fmt.Errorf("vaultfs: make the vault folder: %w", err)
	}
	root, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, fmt.Errorf("vaultfs: open the vault folder: %w", err)
	}
	blocked := makeRecordFolders(root)
	repository, err := newRepo(root, absolute, git)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	if err := repository.start(context.Background()); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	vault := &Vault{root: root, git: repository, blocked: blocked}
	vault.logBlocked()
	return vault, nil
}

func (v *Vault) Close() error { return v.root.Close() }

func (v *Vault) Dir() string { return v.root.Name() }

func (v *Vault) Create(ctx context.Context, r domain.Record) (domain.RecordID, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if first, _, _ := strings.Cut(r.ID().Path(), "/"); v.blocked[first].problem != "" {
		return "", &domain.ConflictError{Reason: v.blocked[first].problem}
	}
	if err := v.root.MkdirAll(filepath.FromSlash(path.Dir(r.ID().Path())), 0o700); err != nil {
		return "", fmt.Errorf("vaultfs: make the folder of %s: %w", r.ID(), err)
	}
	for attempt := 1; attempt <= maxSameNames; attempt++ {
		candidate := r
		if attempt > 1 {
			var err error
			if candidate, err = r.WithID(domain.RecordID(fmt.Sprintf("%s-%d", r.ID(), attempt))); err != nil {
				return "", err
			}
		}
		if _, err := v.root.Lstat(filepath.FromSlash(candidate.ID().Path())); err == nil {
			continue
		}
		v.git.claims.take(candidate.ID().Path())
		switch err := v.linkNew(candidate); {
		case err == nil:
			return candidate.ID(), nil
		case !errors.Is(err, fs.ErrExist):
			v.git.claims.drop(candidate.ID().Path())
			return "", fmt.Errorf("vaultfs: write %s: %w", candidate.ID(), err)
		}
		v.git.claims.drop(candidate.ID().Path())
	}
	return "", fmt.Errorf("%w: %d records already share the name %s", records.ErrNamesTaken, maxSameNames, r.ID())
}

func (v *Vault) linkNew(r domain.Record) error {
	final := filepath.FromSlash(r.ID().Path())
	temporary := filepath.Join(filepath.Dir(final), ".tmp-"+rand.Text())
	file, err := v.root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer v.root.Remove(temporary)
	_, writeErr := file.Write(encode(r))
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return v.root.Link(temporary, final)
}

func (v *Vault) Scan(ctx context.Context, folder string, each func(records.Found) error) error {
	start := "."
	if folder != "" {
		if !fs.ValidPath(folder) {
			return fmt.Errorf("%w: folder %q", domain.ErrInvalid, folder)
		}
		start = folder
	}
	return fs.WalkDir(v.root.FS(), start, func(p string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil && p == start && errors.Is(err, fs.ErrNotExist):
			return fs.SkipAll
		case err != nil && p == start:
			return err
		case err != nil, p != start && strings.HasPrefix(d.Name(), "."):
			return skipEntry(d)
		case d.IsDir(), !d.Type().IsRegular():
			return nil
		}
		if !listable(p) {
			return nil
		}
		id, err := recordIDOf(p)
		if err != nil {
			return each(records.Found{Path: p, NotRecord: true})
		}
		return v.scanned(id, p, d, each)
	})
}

func (v *Vault) scanned(id domain.RecordID, p string, d fs.DirEntry, each func(records.Found) error) error {
	info, err := d.Info()
	var found records.Found
	if err == nil {
		found, err = v.read(v.root, filepath.FromSlash(p), id, p, info)
	}
	switch {
	case errors.Is(err, errTooLarge), errors.Is(err, fs.ErrNotExist):
		return nil
	case errors.Is(err, errSwapped):
		found = records.Found{ID: id, Path: p, Problem: errSwapped.Error()}
	case err != nil:
		found = records.Found{ID: id, Path: p, Problem: problemUnreadable}
	}
	return each(found)
}

func skipEntry(d fs.DirEntry) error {
	if d.IsDir() {
		return fs.SkipDir
	}
	return nil
}

func recordIDOf(p string) (domain.RecordID, error) {
	id, isMarkdown := strings.CutSuffix(p, ".md")
	if !isMarkdown {
		return "", fmt.Errorf("%w: path %q is not a record file", domain.ErrInvalid, p)
	}
	return domain.ParseRecordID(id)
}

const problemUnreadable = "the file could not be read"

func listable(p string) bool {
	return p != "README.md" && fs.ValidPath(p) && strings.HasSuffix(p, ".md") && utf8.ValidString(p) && !slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool { return strings.HasPrefix(part, ".") })
}

type opener interface {
	Lstat(name string) (fs.FileInfo, error)
	Open(name string) (*os.File, error)
}

func (v *Vault) Read(ctx context.Context, p string) (records.Found, error) {
	read := v.ReadMany(ctx, []string{p})[0]
	return read.Found, read.Err
}

func missing(err error) error {
	if errors.Is(err, syscall.ENOTDIR) {
		return fmt.Errorf("%w: %v", fs.ErrNotExist, err)
	}
	return err
}

func (v *Vault) readFrom(from opener, p, name string) (records.Found, error) {
	if !listable(p) {
		return records.Found{}, fmt.Errorf("%w: %q", records.ErrNotListed, p)
	}
	info, err := from.Lstat(name)
	if err != nil {
		return records.Found{}, missing(err)
	}
	if !info.Mode().IsRegular() {
		return records.Found{}, fmt.Errorf("%w: %s is not a regular file", records.ErrNotListed, p)
	}
	id, err := recordIDOf(p)
	if err != nil {
		return records.Found{Path: p, NotRecord: true}, nil
	}
	found, err := v.read(from, name, id, p, info)
	if errors.Is(err, errTooLarge) {
		return records.Found{}, fmt.Errorf("%w: %s is too large", records.ErrNotListed, p)
	}
	return found, err
}

func (v *Vault) ReadMany(ctx context.Context, paths []string) []records.Read {
	folders := map[string]*os.Root{}
	defer func() {
		for _, folder := range folders {
			if folder != nil {
				folder.Close()
			}
		}
	}()
	reads := make([]records.Read, len(paths))
	for i, p := range paths {
		if err := ctx.Err(); err != nil {
			reads[i].Err = err
			continue
		}
		if !listable(p) {
			reads[i].Err = fmt.Errorf("%w: %q", records.ErrNotListed, p)
			continue
		}
		dir, name := path.Split(p)
		folder, err := v.folderOf(folders, strings.TrimSuffix(dir, "/"))
		if err != nil {
			reads[i].Err = err
			continue
		}
		reads[i].Found, reads[i].Err = v.readFrom(folder, p, name)
	}
	return reads
}

func (v *Vault) folderOf(opened map[string]*os.Root, dir string) (opener, error) {
	if dir == "" {
		return v.root, nil
	}
	if folder, known := opened[dir]; known {
		if folder == nil {
			return nil, fs.ErrNotExist
		}
		return folder, nil
	}
	if !fs.ValidPath(dir) {
		return nil, fmt.Errorf("%w: %q", records.ErrNotListed, dir)
	}
	folder, err := v.root.OpenRoot(filepath.FromSlash(dir))
	if err != nil {
		opened[dir] = nil
		if info, statErr := v.root.Lstat(filepath.FromSlash(dir)); statErr == nil && !info.IsDir() {
			return nil, fmt.Errorf("%w: %s is not a folder", fs.ErrNotExist, dir)
		}
		return nil, missing(err)
	}
	opened[dir] = folder
	return folder, nil
}

var (
	errTooLarge = errors.New("the file is larger than a record may be")
	errSwapped  = errors.New("the file was replaced while it was being opened")
)

func (v *Vault) read(from opener, name string, id domain.RecordID, p string, listed fs.FileInfo) (records.Found, error) {
	data, _, err := readRegular(from, name, listed)
	if err != nil {
		return records.Found{}, err
	}
	found := records.Found{ID: id, Path: p, Hash: contentHash(data)}
	if found.Record, found.Legacy, err = decode(id, data); err != nil {
		found.Problem, found.Raw = err.Error(), string(data)
	}
	return found, nil
}

func readRegular(from opener, name string, listed fs.FileInfo) ([]byte, fs.FileInfo, error) {
	file, err := from.Open(name)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !os.SameFile(listed, opened) {
		return nil, nil, errSwapped
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxFileBytes {
		return nil, nil, errTooLarge
	}
	return data, opened, nil
}
