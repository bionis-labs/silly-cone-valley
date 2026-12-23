package skillfs

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

const (
	shippedDir    = "shipped"
	installedDir  = "installed"
	originFile    = ".origin.json"
	tempPrefix    = ".tmp-"
	oldPrefix     = ".old-"
	originVersion = 1
)

type originDTO struct {
	Version int       `json:"version"`
	Kind    string    `json:"kind"`
	Detail  string    `json:"detail"`
	At      time.Time `json:"at"`
	Hash    string    `json:"hash"`
	Source  string    `json:"source,omitempty"`
	Path    string    `json:"path,omitempty"`
	Commit  string    `json:"commit,omitempty"`
	Ref     string    `json:"ref,omitempty"`
	Reader  int       `json:"reader,omitempty"`
}

type Library struct {
	dir     string
	shipped fs.FS
	now     func() time.Time
	log     *slog.Logger
}

var (
	_ skills.Library = (*Library)(nil)
	_ skills.Choices = (*Choices)(nil)
)

func New(dir string, shipped fs.FS, now func() time.Time, log *slog.Logger) *Library {
	return &Library{dir: dir, shipped: shipped, now: now, log: log}
}

func (l *Library) open() (*os.Root, error) {
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return nil, fmt.Errorf("skillfs: make the skills folder: %w", err)
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, fmt.Errorf("skillfs: open the skills folder: %w", err)
	}
	for _, name := range []string{shippedDir, installedDir} {
		if err := root.MkdirAll(name, 0o700); err != nil {
			root.Close()
			return nil, fmt.Errorf("skillfs: make %s: %w", name, err)
		}
	}
	return root, nil
}

func (l *Library) Sync(ctx context.Context) error {
	root, err := l.open()
	if err != nil {
		return err
	}
	defer root.Close()
	for _, parent := range []string{shippedDir, installedDir} {
		sweepLeftovers(root, parent)
	}
	embedded, err := packagesOfFS(l.shipped)
	if err != nil {
		return err
	}
	for _, pkg := range embedded {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := root.Lstat(path.Join(installedDir, pkg.ID().String())); err == nil {
			l.log.WarnContext(ctx, "skillfs: an installed skill has the name of a shipped one, the installed one is kept and the shipped one is not written", "skill", pkg.ID().String())
			if err := root.RemoveAll(path.Join(shippedDir, pkg.ID().String())); err != nil {
				return fmt.Errorf("skillfs: remove the shipped %s: %w", pkg.ID(), err)
			}
			continue
		}
		if err := l.writeShipped(root, pkg); err != nil {
			return err
		}
	}
	return removeUnlisted(root, shippedDir, embedded)
}

func (l *Library) writeShipped(root *os.Root, pkg domain.SkillPackage) error {
	target := path.Join(shippedDir, pkg.ID().String())
	if current, err := readPackage(root, target); err == nil && current.Hash() == pkg.Hash() {
		return nil
	}
	temp := path.Join(shippedDir, tempPrefix+rand.Text())
	if err := writePackage(root, temp, pkg, 0o600); err != nil {
		_ = root.RemoveAll(temp)
		return err
	}
	if _, err := root.Lstat(target); err == nil {
		retired := path.Join(shippedDir, oldPrefix+rand.Text())
		if err := root.Rename(target, retired); err != nil {
			_ = root.RemoveAll(temp)
			return fmt.Errorf("skillfs: set aside the old %s: %w", pkg.ID(), err)
		}
		defer root.RemoveAll(retired)
	}
	if err := root.Rename(temp, target); err != nil {
		_ = root.RemoveAll(temp)
		return fmt.Errorf("skillfs: put the new %s in place: %w", pkg.ID(), err)
	}
	return nil
}

func removeUnlisted(root *os.Root, parent string, keep []domain.SkillPackage) error {
	names, err := dirNames(root, parent)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !slices.ContainsFunc(keep, func(p domain.SkillPackage) bool { return p.ID().String() == name }) {
			if err := root.RemoveAll(path.Join(parent, name)); err != nil {
				return fmt.Errorf("skillfs: remove %s: %w", name, err)
			}
		}
	}
	return nil
}

func sweepLeftovers(root *os.Root, parent string) {
	names, err := dirNamesWith(root, parent, func(name string) bool {
		return strings.HasPrefix(name, tempPrefix) || strings.HasPrefix(name, oldPrefix)
	})
	if err != nil {
		return
	}
	for _, name := range names {
		_ = root.RemoveAll(path.Join(parent, name))
	}
}

func dirNames(root *os.Root, parent string) ([]string, error) {
	return dirNamesWith(root, parent, func(name string) bool { return !strings.HasPrefix(name, ".") })
}

func dirNamesWith(root *os.Root, parent string, keep func(string) bool) ([]string, error) {
	entries, err := fs.ReadDir(root.FS(), parent)
	if err != nil {
		return nil, fmt.Errorf("skillfs: list %s: %w", parent, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && keep(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func (l *Library) Entries(ctx context.Context) ([]skills.Entry, error) {
	root, err := l.open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	installed, err := l.installedEntries(ctx, root)
	if err != nil {
		return nil, err
	}
	shippedNames, err := dirNames(root, shippedDir)
	if err != nil {
		return nil, err
	}
	table := domain.ShippedSkillIDs()
	rank := func(name string) int {
		if i := slices.Index(table, domain.SkillID(name)); i >= 0 {
			return i
		}
		return len(table)
	}
	slices.SortFunc(shippedNames, func(a, b string) int { return cmp.Or(rank(a)-rank(b), strings.Compare(a, b)) })
	var out []skills.Entry
	for _, name := range shippedNames {
		if slices.ContainsFunc(installed, func(e skills.Entry) bool { return e.Skill.ID().String() == name }) {
			continue
		}
		pkg, err := readPackage(root, path.Join(shippedDir, name))
		if err != nil {
			l.log.WarnContext(ctx, "skillfs: a shipped skill cannot be read and is left out", "skill", name, "error", err)
			continue
		}
		out = append(out, skills.Entry{Skill: pkg.Skill, Source: domain.SkillShipped, Origin: domain.SkillOrigin{Kind: domain.OriginShipped}})
	}
	return append(out, installed...), nil
}

func (l *Library) installedEntries(ctx context.Context, root *os.Root) ([]skills.Entry, error) {
	names, err := dirNames(root, installedDir)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var out []skills.Entry
	for _, name := range names {
		id, err := domain.ParseSkillID(name)
		if err != nil {
			l.log.WarnContext(ctx, "skillfs: a folder of the installed skills is not named like a skill and is left out", "folder", name)
			continue
		}
		dir := path.Join(installedDir, name)
		pkg, err := readPackage(root, dir)
		origin, recorded, originErr := readOrigin(root, dir)
		switch {
		case err != nil:
			out = append(out, damaged(id, "its files no longer make a skill: "+err.Error()))
		case originErr != nil:
			out = append(out, damaged(id, "the record of where it came from is not usable"))
		case pkg.ID() != id:
			out = append(out, damaged(id, "the name in its SKILL.md is "+pkg.ID().String()))
		default:
			out = append(out, skills.Entry{Skill: pkg.Skill, Source: domain.SkillInstalled, Origin: origin, Modified: recorded != pkg.Hash()})
		}
	}
	return out, nil
}

func damaged(id domain.SkillID, reason string) skills.Entry {
	return skills.Entry{Source: domain.SkillInstalled, Damaged: reason, DamagedID: id}
}

func readOrigin(root *os.Root, dir string) (domain.SkillOrigin, string, error) {
	data, err := fs.ReadFile(root.FS(), path.Join(dir, originFile))
	if err != nil {
		return domain.SkillOrigin{}, "", err
	}
	var dto originDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != originVersion {
		return domain.SkillOrigin{}, "", errors.New("the record is not of this version")
	}
	return domain.SkillOrigin{Kind: dto.Kind, Detail: dto.Detail, At: dto.At, Source: dto.Source, Path: dto.Path, Commit: dto.Commit, Ref: dto.Ref, Reader: dto.Reader}, dto.Hash, nil
}

func (l *Library) Package(ctx context.Context, id domain.SkillID) (domain.SkillPackage, error) {
	root, err := l.open()
	if err != nil {
		return domain.SkillPackage{}, err
	}
	defer root.Close()
	for _, parent := range []string{installedDir, shippedDir} {
		dir := path.Join(parent, id.String())
		if _, err := root.Lstat(dir); err != nil {
			continue
		}
		pkg, err := readPackage(root, dir)
		if err != nil {
			return domain.SkillPackage{}, err
		}
		if parent == installedDir {
			if _, recorded, err := readOrigin(root, dir); err != nil || recorded != pkg.Hash() {
				return domain.SkillPackage{}, skills.Refused("%s was changed outside the app since it was installed", id)
			}
		}
		return pkg, nil
	}
	return domain.SkillPackage{}, domain.NotFound("skill", id)
}

func (l *Library) Install(ctx context.Context, pkg domain.SkillPackage, origin domain.SkillOrigin) error {
	root, err := l.open()
	if err != nil {
		return err
	}
	defer root.Close()
	target := path.Join(installedDir, pkg.ID().String())
	if _, err := root.Lstat(target); err == nil {
		return skills.Refused("a skill called %s is already installed", pkg.ID())
	}
	temp, err := stage(root, pkg, origin)
	if err == nil {
		err = root.Rename(temp, target)
	}
	if err != nil {
		_ = root.RemoveAll(temp)
		return fmt.Errorf("skillfs: store %s: %w", pkg.ID(), err)
	}
	return nil
}

func (l *Library) Replace(ctx context.Context, pkg domain.SkillPackage, origin domain.SkillOrigin) error {
	root, err := l.open()
	if err != nil {
		return err
	}
	defer root.Close()
	target := path.Join(installedDir, pkg.ID().String())
	if _, err := root.Lstat(target); err != nil {
		return domain.NotFound("skill", pkg.ID())
	}
	temp, err := stage(root, pkg, origin)
	if err != nil {
		_ = root.RemoveAll(temp)
		return fmt.Errorf("skillfs: store %s: %w", pkg.ID(), err)
	}
	retired := path.Join(installedDir, oldPrefix+rand.Text())
	if err := root.Rename(target, retired); err != nil {
		_ = root.RemoveAll(temp)
		return fmt.Errorf("skillfs: replace %s: %w", pkg.ID(), err)
	}
	if err := root.Rename(temp, target); err != nil {
		_ = root.Rename(retired, target)
		_ = root.RemoveAll(temp)
		return fmt.Errorf("skillfs: replace %s: %w", pkg.ID(), err)
	}
	return root.RemoveAll(retired)
}

func stage(root *os.Root, pkg domain.SkillPackage, origin domain.SkillOrigin) (string, error) {
	temp := path.Join(installedDir, tempPrefix+rand.Text())
	if err := writePackage(root, temp, pkg, 0o600); err != nil {
		return temp, err
	}
	record, err := json.Marshal(originDTO{Version: originVersion, Kind: origin.Kind, Detail: origin.Detail, At: origin.At, Hash: pkg.Hash(), Source: origin.Source, Path: origin.Path, Commit: origin.Commit, Ref: origin.Ref, Reader: domain.SkillReaderGeneration})
	if err != nil {
		return temp, err
	}
	return temp, root.WriteFile(path.Join(temp, originFile), record, 0o600)
}

func (l *Library) Remove(ctx context.Context, id domain.SkillID) error {
	root, err := l.open()
	if err != nil {
		return err
	}
	defer root.Close()
	target := path.Join(installedDir, id.String())
	if _, err := root.Lstat(target); err != nil {
		return domain.NotFound("skill", id)
	}
	retired := path.Join(installedDir, oldPrefix+rand.Text())
	if err := root.Rename(target, retired); err != nil {
		return fmt.Errorf("skillfs: remove %s: %w", id, err)
	}
	return root.RemoveAll(retired)
}

func packagesOfFS(fsys fs.FS) ([]domain.SkillPackage, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("skillfs: list the shipped skills: %w", err)
	}
	var out []domain.SkillPackage
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub, err := fs.Sub(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		files, err := filesOfFS(sub)
		if err != nil {
			return nil, fmt.Errorf("skillfs: read the shipped skill %s: %w", e.Name(), err)
		}
		pkg, err := domain.ParseSkillIn(e.Name(), files)
		if err != nil {
			return nil, fmt.Errorf("skillfs: the shipped skill %s is not valid: %w", e.Name(), err)
		}
		if pkg.ID().String() != e.Name() {
			return nil, fmt.Errorf("skillfs: the shipped skill in %s is named %s", e.Name(), pkg.ID())
		}
		out = append(out, pkg)
	}
	return out, nil
}

func filesOfFS(fsys fs.FS) ([]domain.SkillFileData, error) {
	var files []domain.SkillFileData
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a plain file", name)
		}
		if strings.HasPrefix(path.Base(name), ".") {
			return nil
		}
		data, err := fs.ReadFile(fsys, name)
		files = append(files, domain.SkillFileData{Path: name, Data: data})
		return err
	})
	return files, err
}

func readPackage(root *os.Root, dir string) (domain.SkillPackage, error) {
	sub, err := fs.Sub(root.FS(), dir)
	if err != nil {
		return domain.SkillPackage{}, err
	}
	files, err := filesOfFS(sub)
	if err != nil {
		return domain.SkillPackage{}, err
	}
	return domain.ParseSkillIn(path.Base(dir), files)
}

func writePackage(root *os.Root, dir string, pkg domain.SkillPackage, mode os.FileMode) error {
	for _, f := range pkg.Contents() {
		name := path.Join(dir, f.Path)
		if err := root.MkdirAll(path.Dir(name), 0o700); err != nil {
			return fmt.Errorf("skillfs: make a folder for %s: %w", f.Path, err)
		}
		if err := root.WriteFile(name, f.Data, mode); err != nil {
			return fmt.Errorf("skillfs: write %s: %w", f.Path, err)
		}
	}
	return nil
}
