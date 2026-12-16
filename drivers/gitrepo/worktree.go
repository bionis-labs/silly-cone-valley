package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	excludeLine       = "/" + domain.WorkFolder + "/"
	localSettingsLine = "**/.claude/settings.local.json"
	asideFolder       = "aside"
)

type WorktreeRequest struct {
	Repository domain.Repository
	Path       string
	Branch     domain.Branch
	Base       domain.GitHash
}

type worktreeEntry struct {
	path     string
	branch   string
	prunable bool
}

func (g *Git) commonDir(ctx context.Context, repository domain.Repository) (string, error) {
	out, _, err := g.run(ctx, invocation{dir: repository.String()}, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", fmt.Errorf("gitrepo: find the git folder of %s: %w", repository, err)
	}
	return realPath(strings.TrimSpace(string(out))), nil
}

func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	if parent, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(parent, filepath.Base(path))
	}
	return filepath.Clean(path)
}

func ownWorktree(repository domain.Repository, path string) error {
	if !domain.IsEngineWorktree(path) || repository.Look(filepath.Base(path)) != path {
		return fmt.Errorf("gitrepo: %s is not a worktree folder of %s", path, repository)
	}
	return nil
}

func (g *Git) lock(ctx context.Context, repository domain.Repository) (common string, unlock func(), err error) {
	common, err = g.commonDir(ctx, repository)
	if err != nil {
		return "", nil, err
	}
	held := g.locks.of(common)
	held.Lock()
	return common, held.Unlock, nil
}

func (g *Git) excludeLineOf(ctx context.Context, repository domain.Repository) (string, error) {
	out, _, err := g.run(ctx, invocation{dir: repository.String()}, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("gitrepo: find the top of the working folder of %s: %w", repository, err)
	}
	inside, err := filepath.Rel(realPath(strings.TrimSpace(string(out))), realPath(repository.String()))
	switch {
	case err != nil || !filepath.IsLocal(inside):
		return "", fmt.Errorf("gitrepo: %s is not inside the working folder git reports for it", repository)
	case strings.ContainsFunc(inside, func(r rune) bool { return r < ' ' || r == 0x7f }):
		return "", fmt.Errorf("gitrepo: the folder of %s has a control character in its name", repository)
	case inside == ".":
		return excludeLine, nil
	}
	escaped := strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(filepath.ToSlash(inside))
	return "/" + escaped + excludeLine, nil
}

func (g *Git) HideWorkFolder(ctx context.Context, folder domain.Repository) error {
	if _, _, err := g.run(ctx, invocation{dir: folder.String()}, "rev-parse", "--is-inside-work-tree"); err != nil {
		return nil
	}
	common, unlock, err := g.lock(ctx, folder)
	if err != nil {
		return err
	}
	defer unlock()
	line, err := g.excludeLineOf(ctx, folder)
	if err != nil {
		return err
	}
	return excludeWork(common, line)
}

func excludeWork(common, line string) error {
	file := filepath.Join(common, "info", "exclude")
	known, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("gitrepo: read %s: %w", file, err)
	}
	if slices.Contains(strings.Split(string(known), "\n"), line) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("gitrepo: make %s: %w", filepath.Dir(file), err)
	}
	added := line + "\n"
	if len(known) > 0 && !bytes.HasSuffix(known, []byte("\n")) {
		added = "\n" + added
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("gitrepo: open %s: %w", file, err)
	}
	_, err = f.WriteString(added)
	return errors.Join(err, f.Close())
}

func (g *Git) worktrees(ctx context.Context, repository domain.Repository) ([]worktreeEntry, error) {
	out, _, err := g.run(ctx, invocation{dir: repository.String()}, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var entries []worktreeEntry
	for record := range strings.SplitSeq(string(out), "\x00\x00") {
		var e worktreeEntry
		for field := range strings.SplitSeq(record, "\x00") {
			key, value, _ := strings.Cut(field, " ")
			switch key {
			case "worktree":
				e.path = realPath(value)
			case "branch":
				e.branch = strings.TrimPrefix(value, "refs/heads/")
			case "prunable":
				e.prunable = true
			}
		}
		if e.path != "" {
			entries = append(entries, e)
		}
	}
	return entries, nil
}

func listed(entries []worktreeEntry, path string) (worktreeEntry, bool) {
	i := slices.IndexFunc(entries, func(e worktreeEntry) bool { return e.path == realPath(path) })
	if i < 0 {
		return worktreeEntry{}, false
	}
	return entries[i], true
}

func (g *Git) OpenWorktree(ctx context.Context, req WorktreeRequest) error {
	if err := ownWorktree(req.Repository, req.Path); err != nil {
		return err
	}
	common, unlock, err := g.lock(ctx, req.Repository)
	if err != nil {
		return err
	}
	defer unlock()
	line, err := g.excludeLineOf(ctx, req.Repository)
	if err != nil {
		return err
	}
	for _, line := range []string{line, localSettingsLine} {
		if err := excludeWork(common, line); err != nil {
			return err
		}
	}
	entries, err := g.worktrees(ctx, req.Repository)
	if err != nil {
		return err
	}
	if e, ok := listed(entries, req.Path); ok {
		switch {
		case e.prunable:
			if err := forget(common, req.Path); err != nil {
				return err
			}
		case req.Branch == domain.Branch{}:
			return g.reposition(ctx, req.Path, req.Base)
		case e.branch == req.Branch.String():
			return nil
		default:
			return fmt.Errorf("gitrepo: the worktree %s is on %q, not on %s", req.Path, e.branch, req.Branch)
		}
	}
	if err := moveAside(req.Path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(req.Path), 0o755); err != nil {
		return fmt.Errorf("gitrepo: make the worktrees folder: %w", err)
	}
	args := []string{"-c", "advice.detachedHead=false", "worktree", "add", "--quiet"}
	switch {
	case req.Branch == domain.Branch{}:
		args = append(args, "--detach", "--", req.Path, req.Base.String())
	case g.branchExists(ctx, req.Repository, req.Branch):
		args = append(args, "--", req.Path, req.Branch.String())
	default:
		args = append(args, "-b", req.Branch.String(), "--", req.Path, req.Base.String())
	}
	_, _, err = g.run(ctx, invocation{dir: req.Repository.String(), checkout: true, retryOnLock: true}, args...)
	return err
}

func (g *Git) reposition(ctx context.Context, path string, commit domain.GitHash) error {
	if _, _, err := g.run(ctx, invocation{dir: path, checkout: true}, "-c", "advice.detachedHead=false", "checkout", "--quiet", "--detach", "--force", commit.String()); err != nil {
		return err
	}
	_, _, err := g.run(ctx, invocation{dir: path, checkout: true}, "clean", "-fdq")
	return err
}

func (g *Git) branchExists(ctx context.Context, repository domain.Repository, branch domain.Branch) bool {
	_, _, err := g.run(ctx, invocation{dir: repository.String()}, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch.String())
	return err == nil
}

func moveAside(path string) error {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	aside := filepath.Join(filepath.Dir(filepath.Dir(path)), asideFolder, fmt.Sprintf("%s-%d", filepath.Base(path), time.Now().UnixNano()))
	if err := os.MkdirAll(filepath.Dir(aside), 0o755); err != nil {
		return fmt.Errorf("gitrepo: make the folder for folders moved aside: %w", err)
	}
	if err := os.Rename(path, aside); err != nil {
		return fmt.Errorf("gitrepo: move the folder %s aside: %w", path, err)
	}
	return nil
}

func forget(common, path string) error {
	admin := filepath.Join(common, "worktrees")
	names, err := os.ReadDir(admin)
	if err != nil {
		return nil
	}
	want := filepath.Join(realPath(path), ".git")
	for _, name := range names {
		gitdir, err := os.ReadFile(filepath.Join(admin, name.Name(), "gitdir"))
		if err == nil && realPath(strings.TrimSpace(string(gitdir))) == want {
			return os.RemoveAll(filepath.Join(admin, name.Name()))
		}
	}
	return nil
}

type KeepRule struct {
	Ref    string
	Always bool
}

func (g *Git) CloseWorktree(ctx context.Context, repository domain.Repository, path string, keep KeepRule) (kept bool, err error) {
	if err := ownWorktree(repository, path); err != nil {
		return false, err
	}
	common, unlock, err := g.lock(ctx, repository)
	if err != nil {
		return false, err
	}
	defer unlock()
	entries, err := g.worktrees(ctx, repository)
	if err != nil {
		return false, err
	}
	e, ok := listed(entries, path)
	switch {
	case !ok:
		return false, moveAside(path)
	case e.prunable:
		return false, forget(common, path)
	}
	if keep.Ref != "" {
		if kept, err = g.keep(ctx, path, keep); err != nil {
			return false, err
		}
	}
	if _, _, err := g.run(ctx, invocation{dir: repository.String()}, "worktree", "remove", "--force", "--force", "--", path); err != nil {
		return kept, err
	}
	return kept, nil
}

func (g *Git) keep(ctx context.Context, path string, rule KeepRule) (bool, error) {
	head, err := g.headOf(ctx, path)
	if err != nil {
		return false, err
	}
	changed, err := g.changed(ctx, path)
	if err != nil {
		return false, err
	}
	var commit domain.GitHash
	switch {
	case len(changed) > 0:
		commit, err = g.snapshot(ctx, path, head, "scv: uncommitted work kept when the worktree was removed")
	case rule.Always:
		commit, err = g.stamp(ctx, path, rule.Ref, head)
	default:
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = g.createRef(ctx, path, rule.Ref, commit)
	return err == nil, err
}

func (g *Git) stamp(ctx context.Context, dir, ref string, head domain.GitHash) (domain.GitHash, error) {
	out, _, err := g.run(ctx, invocation{dir: dir}, "rev-parse", "--verify", head.String()+"^{tree}")
	if err != nil {
		return domain.GitHash{}, err
	}
	tree := strings.TrimSpace(string(out))
	listed, _, err := g.run(ctx, invocation{dir: dir}, "for-each-ref", "--format=%(symref)%00%(objectname)%00%(parent)%00%(tree)", ref, ref+"-*")
	if err != nil {
		return domain.GitHash{}, err
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(listed), "\n"), "\n") {
		if f := strings.Split(line, "\x00"); len(f) == 4 && f[0] == "" && f[2] == head.String() && f[3] == tree {
			return domain.ParseGitHash(f[1])
		}
	}
	commit, _, err := g.run(ctx, invocation{dir: dir, env: engineIdentity()}, "commit-tree", "--no-gpg-sign", tree, "-p", head.String(), "-m", "scv: kept, with the same files as its parent")
	if err != nil {
		return domain.GitHash{}, err
	}
	return domain.ParseGitHash(strings.TrimSpace(string(commit)))
}

func (g *Git) createRef(ctx context.Context, dir, ref string, commit domain.GitHash) (string, error) {
	if !strings.HasPrefix(ref, "refs/scv/") {
		return "", fmt.Errorf("gitrepo: %s is not a ref the app keeps", ref)
	}
	var last error
	for n := 1; n <= snapshotTries; n++ {
		name := ref
		if n > 1 {
			name = ref + "-" + strconv.Itoa(n)
		}
		_, _, last = g.run(ctx, invocation{dir: dir, retryOnLock: true}, "update-ref", "--no-deref", "-m", "scv: kept", name, commit.String(), zeroOID)
		if last == nil {
			return name, nil
		}
		if at, _, err := g.run(ctx, invocation{dir: dir}, "rev-parse", "--verify", "--quiet", name+"^{commit}"); err == nil && strings.TrimSpace(string(at)) == commit.String() {
			return name, nil
		}
	}
	return "", fmt.Errorf("gitrepo: no free name to keep %s: %w", ref, last)
}

type KeptRef struct {
	Name      string
	Commit    domain.GitHash
	Committed time.Time
}

func (g *Git) KeptRefs(ctx context.Context, repository domain.Repository) ([]KeptRef, error) {
	out, _, err := g.run(ctx, invocation{dir: repository.String()}, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(committerdate:unix)", domain.KeptRefPrefix)
	if err != nil {
		return nil, err
	}
	var refs []KeptRef
	for line := range strings.SplitSeq(strings.TrimSuffix(string(out), "\n"), "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 3 {
			continue
		}
		commit, err := domain.ParseGitHash(fields[1])
		seconds, parseErr := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || parseErr != nil {
			continue
		}
		refs = append(refs, KeptRef{Name: fields[0], Commit: commit, Committed: time.Unix(seconds, 0).UTC()})
	}
	return refs, nil
}

func (g *Git) DropKept(ctx context.Context, repository domain.Repository, ref string, commit domain.GitHash) error {
	if !strings.HasPrefix(ref, domain.KeptRefPrefix) {
		return fmt.Errorf("gitrepo: %s is not a ref the app keeps", ref)
	}
	_, _, err := g.run(ctx, invocation{dir: repository.String(), retryOnLock: true}, "update-ref", "--no-deref", "-d", ref, commit.String())
	return err
}

func ClearAside(repository domain.Repository, before time.Time) error {
	dir := filepath.Join(repository.Work(), asideFolder)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		_, stamp, ok := strings.CutLast(entry.Name(), "-")
		nanos, err := strconv.ParseInt(stamp, 10, 64)
		if ok && err == nil && time.Unix(0, nanos).Before(before) {
			errs = append(errs, os.RemoveAll(filepath.Join(dir, entry.Name())))
		}
	}
	return errors.Join(errs...)
}

func (g *Git) DeleteBranch(ctx context.Context, repository domain.Repository, branch domain.Branch) error {
	if !g.branchExists(ctx, repository, branch) {
		return nil
	}
	_, _, err := g.run(ctx, invocation{dir: repository.String(), retryOnLock: true}, "branch", "--quiet", "-D", "--", branch.String())
	return err
}

func (g *Git) KeepBranch(ctx context.Context, repository domain.Repository, branch domain.Branch, ref string) error {
	if !g.branchExists(ctx, repository, branch) {
		return nil
	}
	tip, err := g.Head(ctx, repository.String(), branch)
	if err != nil {
		return err
	}
	commit := tip.Commit()
	if strings.HasPrefix(ref, domain.KeptRefPrefix) {
		if commit, err = g.stamp(ctx, repository.String(), ref, commit); err != nil {
			return err
		}
	}
	_, err = g.createRef(ctx, repository.String(), ref, commit)
	return err
}

func (g *Git) EngineWorktrees(ctx context.Context, repository domain.Repository) ([]string, error) {
	entries, err := g.worktrees(ctx, repository)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, e := range entries {
		if filepath.Dir(e.path) == realPath(repository.Worktrees()) {
			found = append(found, repository.Look(filepath.Base(e.path)))
		}
	}
	folders, err := os.ReadDir(repository.Worktrees())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, f := range folders {
		path := repository.Look(f.Name())
		if f.IsDir() && domain.IsEngineWorktree(path) && !slices.Contains(found, path) {
			found = append(found, path)
		}
	}
	return found, nil
}

func (g *Git) headOf(ctx context.Context, dir string) (domain.GitHash, error) {
	out, _, err := g.run(ctx, invocation{dir: dir}, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return domain.GitHash{}, err
	}
	return domain.ParseGitHash(strings.TrimSpace(string(out)))
}

func (g *Git) changed(ctx context.Context, dir string) ([]string, error) {
	out, _, err := g.run(ctx, invocation{dir: dir, checkout: true}, slices.Concat(noSubmodules, []string{"status", "--porcelain=v1", "-z", "--untracked-files=all"})...)
	if err != nil {
		return nil, err
	}
	var paths []string
	records := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		paths = append(paths, record[3:])
		if strings.ContainsAny(record[:2], "RC") {
			i++
		}
	}
	return paths, nil
}

func (g *Git) Look(ctx context.Context, repository domain.Repository, name string, commit domain.GitHash) (string, error) {
	dir := repository.Look(name)
	return dir, g.OpenWorktree(ctx, WorktreeRequest{Repository: repository, Path: dir, Base: commit})
}

func (g *Git) Unlook(ctx context.Context, repository domain.Repository, dir string) error {
	_, err := g.CloseWorktree(ctx, repository, dir, KeepRule{})
	return err
}

func (g *Git) Branches(ctx context.Context, repository domain.Repository) ([]domain.Branch, error) {
	out, _, err := g.run(ctx, invocation{dir: repository.String()}, "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads/scv/")
	if err != nil {
		return nil, err
	}
	var branches []domain.Branch
	for name := range strings.FieldsSeq(string(out)) {
		if branch, err := domain.ParseBranch(name); err == nil {
			branches = append(branches, branch)
		}
	}
	return branches, nil
}
