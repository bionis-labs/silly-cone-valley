package vaultfs

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	defaultLogLimit = 50
	maxLogLimit     = 200
	sinceTrailer    = "Silly-Cone-Valley-Since: "
)

var _ records.History = (*Vault)(nil)

type write struct {
	paths   []string
	author  identity
	message string
}

func messageOf(subject, persona, item, run string) (string, error) {
	for _, value := range []string{subject, persona, item, run} {
		if value == "" || strings.ContainsFunc(value, isControl) {
			return "", fmt.Errorf("%w: a commit field is empty or holds a line break", domain.ErrInvalid)
		}
	}
	return subject + "\n\nSilly-Cone-Valley-Persona: " + persona + "\nSilly-Cone-Valley-Item: " + item + "\nSilly-Cone-Valley-Run: " + run + "\n", nil
}

func isControl(r rune) bool { return r < ' ' || r == 0x7f }

func newWrite(c records.Commit) (write, error) {
	if _, err := domain.ParseRecordID(c.ID.String()); err != nil {
		return write{}, err
	}
	author, err := domain.ParseRecordAuthor(c.Author)
	if err != nil {
		return write{}, err
	}
	message, err := messageOf(c.Subject, author.String(), c.Item, c.Run)
	if err != nil {
		return write{}, err
	}
	if !c.Since.IsZero() {
		message += sinceTrailer + strconv.FormatInt(c.Since.Unix(), 10) + "\n"
	}
	paths := []string{c.ID.Path()}
	if c.Moved != "" {
		if _, err := domain.ParseRecordID(c.Moved.String()); err != nil {
			return write{}, err
		}
		paths = append(paths, c.Moved.Path())
	}
	return write{paths: paths, author: personOf(author.String()), message: message}, nil
}

func (v *Vault) State() State {
	state := v.git.state()
	if state.Problem != "" {
		return state
	}
	state.Problem, state.Detail = v.blockedState()
	return state
}

func (v *Vault) Commit(ctx context.Context, c records.Commit) error {
	r := v.git
	defer r.claims.drop(c.ID.Path())
	if c.Moved != "" {
		defer r.claims.drop(c.Moved.Path())
	}
	w, err := newWrite(c)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err = r.check(); err == nil {
		err = r.commitPaths(ctx, w)
	}
	if err != nil {
		r.setProblem(err)
		r.pending = append(r.pending, w)
		r.waiting.Store(int32(len(r.pending)))
		return failureOf(err)
	}
	return nil
}

func (v *Vault) commitDirty(ctx context.Context, p string) error {
	r := v.git
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(); err != nil {
		return err
	}
	r.claims.mu.Lock()
	held := r.claims.held[p] > 0
	r.claims.mu.Unlock()
	if held {
		return nil
	}
	out, err := r.run(ctx, call{args: []string{"status", "--porcelain=v1", "-z", "--untracked-files=all", "--", p}})
	if err != nil || len(out) == 0 {
		return err
	}
	message, err := messageOf("owner: 1 file edited", "owner", domain.RecordUnset, domain.RecordUnset)
	if err != nil {
		return err
	}
	return r.commitPaths(ctx, write{paths: []string{p}, author: personOf("owner"), message: message})
}

func (r *repo) commitPaths(ctx context.Context, w write) error {
	list := nulList(w.paths)
	return r.retryingOnLock(ctx, func() error {
		if _, err := r.run(ctx, call{args: []string{"add", "--all", "--pathspec-from-file=-", "--pathspec-file-nul"}, stdin: list, author: w.author}); err != nil {
			return err
		}
		staged, err := r.run(ctx, call{args: append([]string{"diff", "--cached", "--name-only", "-z", "--"}, w.paths...)})
		if err != nil || len(staged) == 0 {
			return err
		}
		_, err = r.run(ctx, call{
			args:  []string{"commit", "--quiet", "--only", "-m", w.message, "--pathspec-from-file=-", "--pathspec-file-nul"},
			stdin: list, author: w.author,
		})
		return err
	})
}

func nulList(paths []string) []byte { return []byte(strings.Join(paths, "\x00") + "\x00") }

func changedPaths(out []byte) []string {
	var paths []string
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		if len(entry) < 4 {
			continue
		}
		if entry[0] != 'D' {
			paths = append(paths, entry[3:])
		}
		if strings.ContainsAny(entry[:2], "RC") {
			i++
		}
	}
	return paths
}

func (v *Vault) Sync(ctx context.Context, knownHead string) (records.Changes, error) {
	if knownHead != "" {
		if _, err := domain.ParseGitHash(knownHead); err != nil {
			return records.Changes{}, err
		}
	}
	r := v.git
	r.mu.Lock()
	defer r.mu.Unlock()
	changes, err := r.sync(ctx, knownHead)
	if err != nil {
		r.setProblem(err)
	}
	return changes, err
}

func (r *repo) sync(ctx context.Context, knownHead string) (records.Changes, error) {
	if err := r.check(); err != nil {
		return records.Changes{}, err
	}
	if err := r.commitEverything(ctx); err != nil {
		return records.Changes{}, err
	}
	head, err := r.head(ctx)
	if err != nil {
		return records.Changes{}, err
	}
	changes := records.Changes{Head: head}
	if knownHead == "" || knownHead == head {
		return changes, nil
	}
	known, err := r.hasCommit(ctx, knownHead)
	if err != nil || !known {
		changes.Rescan = err == nil
		return changes, err
	}
	changes.Paths, err = r.changedBetween(ctx, knownHead, head)
	return changes, err
}

func (r *repo) commitEverything(ctx context.Context) error {
	r.claims.mu.Lock()
	defer r.claims.mu.Unlock()
	out, err := r.run(ctx, call{args: []string{"status", "--porcelain=v1", "-z", "--untracked-files=all"}})
	if err != nil || len(out) == 0 && len(r.pending) == 0 {
		return err
	}
	if err := r.flushPending(ctx, changedPaths(out)); err != nil {
		return err
	}
	return r.commitOwner(ctx, slices.Collect(maps.Keys(r.claims.held)))
}

func (r *repo) flushPending(ctx context.Context, changed []string) error {
	var failed error
	var waiting []write
	for _, w := range r.pending {
		switch {
		case !slices.ContainsFunc(w.paths, func(p string) bool { return slices.Contains(changed, p) }):
		case failed != nil:
			waiting = append(waiting, w)
		default:
			if failed = r.commitPaths(ctx, w); failed != nil {
				waiting = append(waiting, w)
			}
		}
	}
	r.pending = waiting
	r.waiting.Store(int32(len(waiting)))
	return failed
}

func (r *repo) commitOwner(ctx context.Context, excluded []string) error {
	return r.retryingOnLock(ctx, func() error {
		if err := r.unfinished(); err != nil {
			return err
		}
		owner := personOf("owner")
		if _, err := r.run(ctx, call{args: []string{"add", "--all"}, author: owner}); err != nil {
			return err
		}
		if len(excluded) > 0 {
			if _, err := r.run(ctx, call{args: []string{"reset", "--quiet", "--pathspec-from-file=-", "--pathspec-file-nul"}, stdin: nulList(excluded), author: owner}); err != nil {
				return err
			}
		}
		staged, err := r.run(ctx, call{args: []string{"diff", "--cached", "--name-only", "--no-renames", "-z"}})
		if err != nil {
			return err
		}
		count := strings.Count(string(staged), "\x00")
		if count == 0 {
			return nil
		}
		noun := "files"
		if count == 1 {
			noun = "file"
		}
		message, err := messageOf("owner: "+strconv.Itoa(count)+" "+noun+" edited", "owner", domain.RecordUnset, domain.RecordUnset)
		if err != nil {
			return err
		}
		_, err = r.run(ctx, call{args: []string{"commit", "--quiet", "-m", message}, author: owner})
		return err
	})
}

func (r *repo) head(ctx context.Context) (string, error) {
	out, err := r.run(ctx, call{args: []string{"rev-parse", "--verify", "--end-of-options", "HEAD"}})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *repo) hasCommit(ctx context.Context, hash string) (bool, error) {
	_, err := r.run(ctx, call{args: []string{"rev-parse", "--verify", "--quiet", "--end-of-options", hash + "^{commit}"}})
	if failed, ok := errors.AsType[*gitError](err); ok && failed.exitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

func (r *repo) changedBetween(ctx context.Context, from, to string) ([]string, error) {
	out, err := r.run(ctx, call{args: []string{"diff", "--name-only", "--no-renames", "-z", from, to, "--"}})
	if err != nil {
		return nil, err
	}
	var paths []string
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func (v *Vault) Log(ctx context.Context, p string, limit int) ([]records.Revision, error) {
	if _, err := recordIDOf(p); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultLogLimit
	}
	limit = min(limit, maxLogLimit)
	r := v.git
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.inspect(); err != nil {
		return nil, err
	}
	out, err := r.run(ctx, call{args: followArgs(p, limit)})
	if err != nil {
		return nil, err
	}
	return revisionsOf(followed(out, p), limit), nil
}

func (v *Vault) DecidedItems(ctx context.Context) ([]string, error) {
	r := v.git
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.inspect(); err != nil {
		return nil, err
	}
	if err := r.unfinished(); err != nil {
		return nil, err
	}
	unborn, err := r.unborn(ctx)
	if err != nil || unborn {
		return nil, err
	}
	format := "--format=%(trailers:key=Silly-Cone-Valley-Item,valueonly,unfold)%x00"
	out, err := r.run(ctx, call{args: []string{"log", "--no-color", "--no-renames", "--full-history", "--diff-filter=A", format, "--", "decisions/"}})
	if err != nil {
		return nil, err
	}
	var items []string
	for field := range strings.SplitSeq(string(out), "\x00") {
		for item := range strings.FieldsSeq(field) {
			if item != domain.RecordUnset && !slices.Contains(items, item) {
				items = append(items, item)
			}
		}
	}
	return items, nil
}

func (v *Vault) DecidedAt(ctx context.Context) ([]records.DecidedAt, error) {
	r := v.git
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.inspect(); err != nil {
		return nil, err
	}
	if err := r.unfinished(); err != nil {
		return nil, err
	}
	unborn, err := r.unborn(ctx)
	if err != nil || unborn {
		return nil, err
	}
	format := "--format=%(trailers:key=Silly-Cone-Valley-Item,valueonly,unfold)%x00%(trailers:key=Silly-Cone-Valley-Since,valueonly,unfold)%x00"
	out, err := r.run(ctx, call{args: []string{"log", "--no-color", "--no-renames", "--full-history", "--diff-filter=A", format, "--", "decisions/"}})
	if err != nil {
		return nil, err
	}
	var decided []records.DecidedAt
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		seconds, err := strconv.ParseInt(strings.TrimSpace(fields[i+1]), 10, 64)
		if err != nil {
			continue
		}
		for item := range strings.FieldsSeq(fields[i]) {
			entry := records.DecidedAt{Item: item, Since: time.Unix(seconds, 0).UTC()}
			if item != domain.RecordUnset && !slices.Contains(decided, entry) {
				decided = append(decided, entry)
			}
		}
	}
	return decided, nil
}
