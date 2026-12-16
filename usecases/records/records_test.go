package records_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const runUUID = "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61"

var morning = time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)

type vault struct {
	mu         sync.Mutex
	files      map[string]domain.Record
	raw        map[string]string
	broken     map[string]bool
	notRecords map[string]bool
	scanned    []string
	reads      []string
	created    []domain.RecordID
	scanGate   chan struct{}
	scanTaken  chan struct{}
	scanErr    error
	onRead     func()
	readErr    map[string]error
	createErr  error
	replaced   []records.Replacement
	replaceErr error
}

func newVault() *vault {
	return &vault{files: map[string]domain.Record{}, raw: map[string]string{}, broken: map[string]bool{}, notRecords: map[string]bool{}, readErr: map[string]error{}}
}

func (v *vault) Dir() string { return "/vaults/test" }

func (v *vault) Create(_ context.Context, r domain.Record) (domain.RecordID, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.createErr != nil {
		return "", v.createErr
	}
	id := r.ID()
	for n := 2; ; n++ {
		if _, taken := v.files[id.Path()]; !taken {
			break
		}
		id = domain.RecordID(fmt.Sprintf("%s-%d", r.ID(), n))
	}
	record, err := r.WithID(id)
	if err != nil {
		return "", err
	}
	v.files[id.Path()] = record
	v.created = append(v.created, id)
	return id, nil
}

func (v *vault) paths() []string {
	var all []string
	for _, group := range []func(yield func(string) bool){
		func(yield func(string) bool) {
			for p := range v.files {
				if !yield(p) {
					return
				}
			}
		},
		func(yield func(string) bool) {
			for p := range v.broken {
				if !yield(p) {
					return
				}
			}
		},
		func(yield func(string) bool) {
			for p := range v.notRecords {
				if !yield(p) {
					return
				}
			}
		},
	} {
		all = slices.AppendSeq(all, group)
	}
	slices.Sort(all)
	return all
}

func (v *vault) found(path string) records.Found {
	id := domain.RecordID(strings.TrimSuffix(path, ".md"))
	switch {
	case v.notRecords[path]:
		return records.Found{Path: path, NotRecord: true}
	case v.broken[path]:
		return records.Found{ID: id, Path: path, Problem: "title: must be 1 to 200 characters on one line", Raw: v.raw[path]}
	}
	return records.Found{ID: id, Path: path, Record: v.files[path], Hash: hashOf(v.files[path])}
}

func hashOf(r domain.Record) string {
	sum := sha256.Sum256([]byte(r.Front().Title + "\x00" + r.Body() + "\x00" + r.Front().Updated.String()))
	return hex.EncodeToString(sum[:])
}

func (v *vault) Replace(_ context.Context, id domain.RecordID, baseHash string, edit records.Replacement) (records.Replaced, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.replaceErr != nil {
		return records.Replaced{}, v.replaceErr
	}
	current, ok := v.files[id.Path()]
	if !ok {
		return records.Replaced{}, fs.ErrNotExist
	}
	if hash := hashOf(current); hash != baseHash {
		return records.Replaced{}, &records.EditConflict{Hash: hash, Record: current, Readable: true}
	}
	next, err := current.WithEdit(edit.Title, edit.Body, edit.Updated)
	if err != nil {
		return records.Replaced{}, err
	}
	v.files[id.Path()] = next
	v.replaced = append(v.replaced, edit)
	return records.Replaced{Record: next, Hash: hashOf(next)}, nil
}

func (v *vault) Scan(_ context.Context, folder string, each func(records.Found) error) error {
	v.mu.Lock()
	v.scanned = append(v.scanned, folder)
	gate, taken, scanErr := v.scanGate, v.scanTaken, v.scanErr
	var found []records.Found
	for _, path := range v.paths() {
		if folder == "" || strings.HasPrefix(path, folder+"/") {
			found = append(found, v.found(path))
		}
	}
	v.mu.Unlock()
	if taken != nil {
		taken <- struct{}{}
	}
	if gate != nil {
		<-gate
	}
	if scanErr != nil {
		found = found[:len(found)/2]
	}
	for _, f := range found {
		if err := each(f); err != nil {
			return err
		}
	}
	return scanErr
}

func (v *vault) plant(t *testing.T, in domain.RecordInput) {
	t.Helper()
	v.plantAt(t, domain.RecordID(in.ID).Path(), in)
}

func (v *vault) plantAt(t *testing.T, path string, in domain.RecordInput) {
	t.Helper()
	record, err := domain.ParseRecord(in)
	require.NoError(t, err)
	v.mu.Lock()
	defer v.mu.Unlock()
	v.files[path] = record
}

func (v *vault) remove(path string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.files, path)
	delete(v.broken, path)
	delete(v.notRecords, path)
}

func (v *vault) Read(_ context.Context, path string) (records.Found, error) {
	v.mu.Lock()
	hook := v.onRead
	v.reads = append(v.reads, path)
	exists := slices.Contains(v.paths(), path)
	found := v.found(path)
	failure := v.readErr[path]
	v.mu.Unlock()
	if hook != nil {
		hook()
	}
	if failure != nil {
		return records.Found{}, failure
	}
	if !exists {
		return records.Found{}, fs.ErrNotExist
	}
	return found, nil
}

func (v *vault) ReadMany(ctx context.Context, paths []string) []records.Read {
	reads := make([]records.Read, len(paths))
	for i, p := range paths {
		reads[i].Found, reads[i].Err = v.Read(ctx, p)
	}
	return reads
}

func (v *vault) readPaths() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.reads)
}

type history struct {
	mu             sync.Mutex
	commits        []records.Commit
	fail           error
	syncs          []string
	changes        records.Changes
	syncErr        error
	inSync         chan struct{}
	release        chan struct{}
	state          records.State
	revs           []records.Revision
	logErr         error
	logPaths       []string
	running        int
	peak           int
	ended          int
	ctxErrs        []error
	decided        []string
	decidedErr     error
	decidedAsked   int
	decidedAt      []records.DecidedAt
	decidedAtErr   error
	decidedAtAsked int
	diff           records.RevisionDiff
	diffErr        error
	diffAsked      [][2]string
}

func (h *history) Commit(_ context.Context, c records.Commit) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.commits = append(h.commits, c)
	return h.fail
}

func (h *history) Sync(ctx context.Context, known string) (records.Changes, error) {
	h.mu.Lock()
	h.syncs = append(h.syncs, known)
	h.running++
	h.peak = max(h.peak, h.running)
	changes, err, entered, release := h.changes, h.syncErr, h.inSync, h.release
	h.inSync = nil
	h.mu.Unlock()
	if entered != nil {
		entered <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.running--
	h.ended++
	h.ctxErrs = append(h.ctxErrs, ctx.Err())
	return changes, err
}

func (h *history) DecidedItems(context.Context) ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.decidedAsked++
	return h.decided, h.decidedErr
}

func (h *history) DecidedAt(context.Context) ([]records.DecidedAt, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.decidedAtAsked++
	return h.decidedAt, h.decidedAtErr
}

func (h *history) Diff(_ context.Context, path, commit string) (records.RevisionDiff, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.diffAsked = append(h.diffAsked, [2]string{path, commit})
	return h.diff, h.diffErr
}

func (h *history) diffsAsked() [][2]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.diffAsked)
}

func (h *history) blockNextSync() (entered, release chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inSync, h.release = make(chan struct{}), make(chan struct{})
	return h.inSync, h.release
}

func (h *history) endedCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ended
}

func (h *history) peakRunning() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.peak
}

func (h *history) ctxError(i int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ctxErrs[i]
}

func (h *history) logPathsCopy() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.logPaths)
}

func (h *history) syncCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.syncs)
}

func (h *history) set(c records.Changes, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.changes, h.syncErr = c, err
}

func (h *history) Log(_ context.Context, path string, _ int) ([]records.Revision, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.logPaths = append(h.logPaths, path)
	return h.revs, h.logErr
}

func (h *history) State() records.State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

func clock() *fakeclock.Clock { return fakeclock.New(morning) }

func draft() records.Draft {
	return records.Draft{Type: "note", Author: "dinesh", Title: "Cache keys", Body: "Keep one key per line.", Run: runUUID, At: morning}
}

func TestWrite_ANoteBecomesARecordWithTheFullHeaderAndAPathShapedID(t *testing.T) {
	v := newVault()
	svc := records.New(v, &history{}, clock())

	view, err := svc.Write(t.Context(), draft())

	require.NoError(t, err)
	require.Equal(t, "personas/dinesh/notes/20261127-093000-cache-keys", view.ID)
	require.Equal(t, records.View{
		ID: view.ID, Type: "note", Title: "Cache keys", Status: "accepted", Author: "dinesh", Run: runUUID,
		Created: morning, Updated: morning, Body: "Keep one key per line.",
	}, view)
	require.Equal(t, []domain.RecordID{"personas/dinesh/notes/20261127-093000-cache-keys"}, v.created)
}

func TestWrite_TheNoteIsCommittedAfterItIsOnDiskWithItsAuthorItemAndRun(t *testing.T) {
	v, h := newVault(), &history{}

	view, err := records.New(v, h, clock()).Write(t.Context(), draft())

	require.NoError(t, err)
	require.Empty(t, view.Uncommitted)
	require.Equal(t, []records.Commit{{
		ID: domain.RecordID(view.ID), Author: "dinesh", Subject: "note: Cache keys", Item: "none", Run: runUUID,
	}}, h.commits)
}

func TestWrite_ACommitThatFailsDoesNotFailTheSaveAndTheViewSaysSo(t *testing.T) {
	cause := errors.New("the index is locked")
	v, h := newVault(), &history{fail: &records.CommitFailure{Reason: "git is busy", Cause: cause}}

	view, err := records.New(v, h, clock()).Write(t.Context(), draft())

	require.NoError(t, err)
	require.Equal(t, []domain.RecordID{"personas/dinesh/notes/20261127-093000-cache-keys"}, v.created, "the file is there")
	require.Equal(t, "git is busy", view.Uncommitted)
	require.ErrorIs(t, view.CommitErr, cause, "the bridge can log the full error")
}

func TestWrite_AnErrorThatIsNotACommitFailureStillLeavesTheSaveAndAGenericReason(t *testing.T) {
	v, h := newVault(), &history{fail: errors.New("boom")}

	view, err := records.New(v, h, clock()).Write(t.Context(), draft())

	require.NoError(t, err)
	require.Equal(t, "the commit failed", view.Uncommitted)
	require.EqualError(t, view.CommitErr, "boom")
}

func TestWrite_TheCommitNamesTheIDTheVaultGaveWhenTheNameWasTaken(t *testing.T) {
	v, h := newVault(), &history{}
	svc := records.New(v, h, clock())

	_, err := svc.Write(t.Context(), draft())
	require.NoError(t, err)
	second, err := svc.Write(t.Context(), draft())

	require.NoError(t, err)
	require.Equal(t, domain.RecordID(second.ID), h.commits[1].ID)
}

func TestWrite_TheViewCarriesTheIDTheVaultGaveWhenTheNameWasTaken(t *testing.T) {
	svc := records.New(newVault(), &history{}, clock())

	first, err := svc.Write(t.Context(), draft())
	require.NoError(t, err)
	second, err := svc.Write(t.Context(), draft())

	require.NoError(t, err)
	require.Equal(t, first.ID+"-2", second.ID)
}

func TestWrite_RefusesWhatTheDomainRefusesBeforeTheVaultIsTouched(t *testing.T) {
	cases := map[string]func(*records.Draft){
		"an author that climbs out": func(d *records.Draft) { d.Author = "../../x" },
		"a capital in the author":   func(d *records.Draft) { d.Author = "Dinesh" },
		"an author with a slash":    func(d *records.Draft) { d.Author = "a/b" },
		"the owner as a note":       func(d *records.Draft) { d.Author = "owner" },
		"no title":                  func(d *records.Draft) { d.Title = "" },
		"an unknown type":           func(d *records.Draft) { d.Type = "memo" },
		"a run that is not a run":   func(d *records.Draft) { d.Run = "../x" },
		"no time":                   func(d *records.Draft) { d.At = time.Time{} },
	}
	for name, mutate := range cases {
		v, h := newVault(), &history{}
		d := draft()
		mutate(&d)

		_, err := records.New(v, h, clock()).Write(t.Context(), d)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Empty(t, v.created, name)
		require.Empty(t, h.commits, name)
	}
}

func TestCollect_ReturnsTheReadableRecordsOfOneTypeAndAuthorFromTheirOwnFolder(t *testing.T) {
	v := newVault()
	svc := records.New(v, &history{}, clock())
	for _, d := range []records.Draft{draft(), {Type: "note", Author: "dinesh", Title: "Second", Body: "two", At: morning.Add(time.Minute)}, {Type: "note", Author: "gilfoyle", Title: "Theirs", Body: "x", At: morning}} {
		_, err := svc.Write(t.Context(), d)
		require.NoError(t, err)
	}
	v.broken["personas/dinesh/notes/stray.md"] = true
	v.plant(t, domain.RecordInput{
		ID: "personas/dinesh/notes/20261127-093000-planted-by-gilfoyle", Type: "note", Title: "Planted", Status: "accepted", Author: "gilfoyle",
		Item: "none", Run: "none", Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Body: "x",
	})
	v.plant(t, domain.RecordInput{
		ID: "personas/dinesh/notes/20261127-093000-a-decision", Type: "decision", Title: "A decision in a notes folder", Status: "accepted", Author: "dinesh",
		DecidedBy: "owner", Item: "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d", Run: "none", Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Body: "x",
	})

	before := len(v.scanned)
	got, err := svc.Collect(t.Context(), records.CollectInput{Type: "note", Author: "dinesh"})

	require.NoError(t, err)
	var titles []string
	for _, view := range got {
		titles = append(titles, view.Title)
	}
	require.Equal(t, []string{"Cache keys", "Second"}, titles, "one persona's notes: the unreadable file, another author's file and a record of another type are left out")
	require.Equal(t, []string{"personas/dinesh/notes"}, v.scanned[before:], "a collect scans its own folder and starts no sync")
}

func TestCollect_RefusesAnAuthorOrTypeThatIsNotOneBeforeTheVaultIsTouched(t *testing.T) {
	for name, in := range map[string]records.CollectInput{
		"an author that climbs out": {Type: "note", Author: "../../x"},
		"a capital letter":          {Type: "note", Author: "Dinesh"},
		"a slash":                   {Type: "note", Author: "a/b"},
		"no author":                 {Type: "note", Author: ""},
		"an unknown type":           {Type: "../x", Author: "dinesh"},
	} {
		v := newVault()

		_, err := records.New(v, &history{}, clock()).Collect(t.Context(), in)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Empty(t, v.scanned, name)
	}
}
