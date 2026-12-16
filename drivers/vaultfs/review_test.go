package vaultfs_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }

type heldStatus struct{ hold, started string }

func (h heldStatus) arm(t *testing.T) {
	t.Helper()
	require.NoError(t, os.WriteFile(h.hold, nil, 0o644))
}

func (h heldStatus) release(t *testing.T) {
	t.Helper()
	require.NoError(t, os.Remove(h.hold))
}

func (h heldStatus) awaitStarted(t *testing.T) {
	t.Helper()
	eventually.Until(t, func() bool {
		_, err := os.Stat(h.started)
		return err == nil
	}, 30*time.Second, 5*time.Millisecond, "git status never started")
}

func holdStatusGit(t *testing.T) heldStatus {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	wrap := t.TempDir()
	held := heldStatus{hold: filepath.Join(wrap, "hold"), started: filepath.Join(wrap, "started")}
	script := fmt.Sprintf("#!/bin/sh\nfor a in \"$@\"; do if [ \"$a\" = status ] && [ -f %[1]s ]; then\n"+
		"  : > %[2]s\n  n=0\n  while [ -f %[1]s ] && [ $n -lt 1200 ]; do sleep 0.05; n=$((n+1)); done\nfi; done\nexec %[3]s \"$@\"\n",
		held.hold, held.started, realGit)
	require.NoError(t, os.WriteFile(filepath.Join(wrap, "git"), []byte(script), 0o755))
	t.Setenv("PATH", wrap+":"+os.Getenv("PATH"))
	return held
}

func TestGet_AnswersAtOnceWhileAnotherReadsSlowSyncRunsAndSaysTheHistoryIsBusy(t *testing.T) {
	status := holdStatusGit(t)
	r := newRig(t)
	svc, clock := startedService(t, r)
	view, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Kept", Body: "the body", At: morning})
	require.NoError(t, err)
	status.arm(t)
	clock.Advance(5 * time.Second)
	listed := make(chan struct{})
	go func() {
		defer close(listed)
		_, _ = svc.List(t.Context(), records.ListInput{})
	}()
	status.awaitStarted(t)

	detail, err := svc.Get(t.Context(), view.ID)

	require.NoError(t, err)
	select {
	case <-listed:
		require.Fail(t, "the list finished before Get answered, so Get did not wait behind git status")
	default:
	}
	require.Equal(t, "the body", detail.Body)
	require.Equal(t, "git is busy", detail.HistoryProblem)
	status.release(t)
	<-listed
}

func TestCatalogue_AClosedTabDoesNotCancelTheOwnersSweepOrLeaveAFalseProblem(t *testing.T) {
	status := holdStatusGit(t)
	r := newRig(t)
	svc, clock := startedService(t, r)
	r.write(t, "Projects/owner.md", "an owner file")
	status.arm(t)
	clock.Advance(5 * time.Second)
	ctx, closeTab := context.WithCancel(t.Context())
	defer closeTab()
	answered := make(chan error, 1)
	go func() {
		_, err := svc.List(ctx, records.ListInput{})
		answered <- err
	}()
	status.awaitStarted(t)
	closeTab()

	err := <-answered
	status.release(t)

	require.NoError(t, err, "the request stopped waiting, that is all")
	eventually.Until(t, func() bool {
		listing, err := svc.List(t.Context(), records.ListInput{})
		require.NoError(t, err)
		require.Empty(t, listing.State.Problem, "a cancelled request is no problem of the vault")
		return listing.NotRecords == 1
	}, 20*time.Second, 100*time.Millisecond, "the sweep went on and the owner's file is in the catalogue")
	require.Equal(t, "owner", strings.TrimSpace(r.git(t, "log", "-1", "--format=%an")), "the owner's file was committed")
}

func TestCatalogue_AFolderTheOwnerReplacedWithAFileLeavesNoGhostRecordAndTheDeletedNoteLeaves(t *testing.T) {
	r := newRig(t)
	svc, clock := startedService(t, r)
	view, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Doomed", Body: "x", At: morning})
	require.NoError(t, err)
	r.write(t, "attachments/img/photo.png", "png")
	clock.Advance(5 * time.Second)
	_, err = svc.List(t.Context(), records.ListInput{})
	require.NoError(t, err)

	require.NoError(t, os.RemoveAll(filepath.Join(r.dir, "personas", "dinesh", "notes")))
	r.write(t, "personas/dinesh/notes", "now a file")
	require.NoError(t, os.RemoveAll(filepath.Join(r.dir, "attachments", "img")))
	r.write(t, "attachments/img", "now a file")
	clock.Advance(5 * time.Second)
	listing, err := svc.List(t.Context(), records.ListInput{})

	require.NoError(t, err)
	require.Empty(t, listing.Records, "no ghost record for the photo or the folder that became a file")
	require.Equal(t, records.Counts{}, listing.Counts)
	require.Zero(t, listing.NotRecords)
	_, err = svc.Get(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestSearch_AnAdversarialBodyEndsAtTheTwoSecondBudgetAndSaysPartial(t *testing.T) {
	r := newRig(t)
	body := strings.Repeat("a", 500*1024)
	for i := range 12 {
		at := morning.Add(time.Duration(i) * time.Second)
		id := domain.NewRecordID(domain.RecordNote, "dinesh", at, fmt.Sprintf("big %d", i))
		stamp := at.UTC().Format(time.RFC3339)
		r.write(t, id.Path(), fmt.Sprintf("---\nid: %q\ntype: \"note\"\ntitle: \"Big %d\"\nstatus: \"accepted\"\nauthor: \"dinesh\"\nitem: \"none\"\nrun: \"none\"\ncreated: %q\nupdated: %q\n---\n\n%s\n", id, i, stamp, stamp, body))
	}
	svc := records.New(r.vault, r.vault, wallClock{})
	t.Cleanup(svc.Close)
	svc.Start()
	<-svc.Ready()
	started := time.Now()

	got, err := svc.List(t.Context(), records.ListInput{Query: strings.Repeat("a", 199) + "b"})

	require.NoError(t, err)
	require.True(t, got.Partial, "twelve records of this kind cannot be searched in 2 s")
	require.Empty(t, got.Records)
	require.Less(t, time.Since(started), 10*time.Second, "the budget is checked for every record, not every batch")
}

func TestState_AGitProblemOnTheWireIsAShortReasonAndTheFullTextIsOnlyLoggedOnce(t *testing.T) {
	var logged bytes.Buffer
	dir := filepath.Join(t.TempDir(), "vault")
	git := gitFor(t)
	git.Logger = slog.New(slog.NewTextHandler(&logged, nil))
	vault, err := vaultfs.Open(dir, git)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "commondir"), []byte("../elsewhere\n"), 0o644))

	for range 3 {
		_, err = vault.Sync(t.Context(), "")
		require.ErrorIs(t, err, vaultfs.ErrTampered)
	}

	state := vault.State()
	require.Equal(t, "git folder is not trusted", state.Problem)
	require.NotContains(t, state.Problem, dir, "no path of this machine on the wire")
	require.Contains(t, state.Detail, "commondir", "the full text stays for the log")
	require.Equal(t, 1, strings.Count(logged.String(), "level=WARN"), "a problem that does not change is logged once")
	require.Contains(t, logged.String(), "commondir")
	require.NoError(t, vault.Close())
}
