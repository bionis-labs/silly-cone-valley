package vaultfs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const otherGoalUUID = "6b2d4f8c-3e5a-4b71-8c9d-2f3a4b5c6d7e"

type approvals []records.DecisionInput

func (a approvals) Approved(context.Context) ([]records.DecisionInput, error) { return a, nil }

func approval(goal, brief string) records.DecisionInput {
	return records.DecisionInput{
		Goal: goal, Project: "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", Host: "erlich", ApprovedAt: time.Date(2026, 11, 27, 12, 4, 31, 0, time.UTC),
		Brief: brief, Rationale: "why",
		Items: []records.DecisionItem{{Key: "a", Title: "Do it", Size: "S", Role: "builder", Task: "11111111-1111-4111-8111-111111111111"}},
	}
}

func startService(t *testing.T, v *vaultfs.Vault) *records.Service {
	t.Helper()
	svc := records.New(v, v, testEnv{})
	svc.Start()
	<-svc.Ready()
	t.Cleanup(svc.Close)
	return svc
}

func reopen(t *testing.T, r rig, change func(dir string)) *vaultfs.Vault {
	t.Helper()
	require.NoError(t, r.vault.Close())
	change(r.dir)
	return openAt(t, r.dir, gitFor(t))
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	require.NoError(t, filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, p)
		}
		return err
	}))
	return names
}

func catchUpEveryStart(t *testing.T, r rig, v *vaultfs.Vault, starts int) {
	t.Helper()
	before := r.commitCount(t)
	for start := range starts {
		svc := startService(t, v)
		written, err := svc.CatchUpDecisions(t.Context(), approvals{approval(goalUUID, "Add a rate limit")})
		require.Error(t, err, "start %d", start)
		require.Equal(t, 0, written, "start %d", start)
		svc.Close()
	}
	require.Equal(t, before, r.commitCount(t), "no commit for a record that was refused")
	require.Zero(t, v.State().Waiting)
}

func TestBlocked_ACapitalisedDecisionsFolderOnACaseInsensitiveDiskRefusesEveryDecisionAtEveryStartAndWritesNothingInIt(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("this disk tells Decisions and decisions apart, so one cannot hide the other")
	}
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "Decisions"), 0o700))
	v := openAt(t, dir, gitFor(t))
	r := rig{dir: dir, vault: v}

	catchUpEveryStart(t, r, v, 3)

	require.Empty(t, filesIn(t, filepath.Join(dir, "Decisions")))
	require.Contains(t, v.State().Problem, "Rename it to decisions")
}

func TestBlocked_ADecisionsFolderThatIsALinkInsideTheVaultRefusesEveryDecisionAtEveryStartAndTheTargetDoesNotGrow(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, "archive"), 0o700))
	v := reopen(t, r, func(dir string) {
		require.NoError(t, os.Remove(filepath.Join(dir, "decisions")))
		require.NoError(t, os.Symlink("archive", filepath.Join(dir, "decisions")))
	})

	catchUpEveryStart(t, r, v, 3)

	require.Empty(t, filesIn(t, filepath.Join(r.dir, "archive")))
	require.Contains(t, v.State().Problem, "the folder decisions is a link or a file")
}

func TestBlocked_ADecisionsFolderThatIsAFileOrALinkOutsideTheVaultRefusesDecisionsAndWritesNothingAnywhere(t *testing.T) {
	outside := t.TempDir()
	for name, plant := range map[string]func(dir string){
		"file": func(dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "decisions"), []byte("x"), 0o600))
		},
		"outside link": func(dir string) { require.NoError(t, os.Symlink(outside, filepath.Join(dir, "decisions"))) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			v := reopen(t, r, func(dir string) {
				require.NoError(t, os.Remove(filepath.Join(dir, "decisions")))
				plant(dir)
			})

			catchUpEveryStart(t, r, v, 2)

			require.Empty(t, filesIn(t, outside))
			require.Contains(t, v.State().Problem, "the folder decisions")
		})
	}
}

func TestBlocked_ABlockedPersonasFolderMakesASavedNoteFailLoudlyWithTheShortReasonAndWritesNothing(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, "archive"), 0o700))
	v := reopen(t, r, func(dir string) {
		require.NoError(t, os.Remove(filepath.Join(dir, "personas")))
		require.NoError(t, os.Symlink("archive", filepath.Join(dir, "personas")))
	})
	svc := startService(t, v)

	_, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Cache keys", Body: "One per line.", At: morning})

	require.ErrorIs(t, err, domain.ErrConflict)
	conflict, typed := errors.AsType[*domain.ConflictError](err)
	require.True(t, typed, "the reason travels as a typed error, not as text to be cut out of a message")
	require.Contains(t, conflict.Reason, "the folder personas is a link or a file")
	require.NotContains(t, conflict.Reason, "conflict")
	require.Empty(t, filesIn(t, filepath.Join(r.dir, "archive")))
	require.Zero(t, v.State().Waiting)
}

func TestBlocked_ACapitalisedPersonasFolderOnACaseInsensitiveDiskMakesASavedNoteFailAndWritesNothingInIt(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("this disk tells Personas and personas apart, so one cannot hide the other")
	}
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "Personas"), 0o700))
	v := openAt(t, dir, gitFor(t))
	svc := startService(t, v)

	_, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Cache keys", Body: "One per line.", At: morning})

	require.ErrorContains(t, err, "Rename it to personas")
	require.Empty(t, filesIn(t, filepath.Join(dir, "Personas")))
}

func TestBlocked_AFolderThatCannotBeMadeIsAProblemWithTheOSErrorInItsDetailAndTheRecordsForItAreRefused(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write into a folder that is read-only for everyone else")
	}
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.Remove(filepath.Join(r.dir, "standups")))
	require.NoError(t, os.Chmod(r.dir, 0o500))
	t.Cleanup(func() { require.NoError(t, os.Chmod(r.dir, 0o700)) })

	v := openAt(t, r.dir, gitFor(t))
	svc := startService(t, v)

	require.Equal(t, "the folder standups could not be made", v.State().Problem)
	require.Contains(t, v.State().Detail, "permission denied")
	standup := domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup", Status: "accepted", Author: "engine", Item: "none", Run: "none",
		Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Body: "Nothing.",
	}
	record, err := domain.ParseRecord(standup)
	require.NoError(t, err)
	_, err = v.Create(t.Context(), record)
	require.ErrorContains(t, err, "the folder standups could not be made")
	_, err = svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Still works", Body: "Other folders are fine.", At: morning})
	require.NoError(t, err)
}

func decisionRig(t *testing.T) (rig, *records.Service) {
	t.Helper()
	r := newRig(t)
	svc := startService(t, r.vault)
	_, written, err := svc.WriteDecision(t.Context(), approval(goalUUID, "Add a rate limit"))
	require.NoError(t, err)
	require.True(t, written)
	return r, svc
}

func TestDecidedItems_ListsTheGoalOfADecisionThatWasCommittedAndKeepsListingItAfterTheOwnerDeletedOrMovedTheFile(t *testing.T) {
	r, _ := decisionRig(t)
	items, err := r.vault.DecidedItems(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{goalUUID}, items)

	matches, err := filepath.Glob(filepath.Join(r.dir, "decisions", "*.md"))
	require.NoError(t, err)
	require.Len(t, matches, 1)
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, "archive"), 0o700))
	require.NoError(t, os.Rename(matches[0], filepath.Join(r.dir, "archive", filepath.Base(matches[0]))))
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	moved, err := r.vault.DecidedItems(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{goalUUID}, moved)

	require.NoError(t, os.Remove(filepath.Join(r.dir, "archive", filepath.Base(matches[0]))))
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	gone, err := r.vault.DecidedItems(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{goalUUID}, gone)
}

func TestDecidedItems_IgnoresNotesOwnerCommitsAndTheFirstCommitAndListsEachGoalOnce(t *testing.T) {
	r := newRig(t)
	svc := startService(t, r.vault)
	_, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Cache keys", Body: "One per line.", At: morning})
	require.NoError(t, err)
	r.write(t, "decisions/2026-11-27-by-hand.md", "an owner's own file")
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	empty, err := r.vault.DecidedItems(t.Context())
	require.NoError(t, err)
	require.Empty(t, empty)

	for _, in := range []records.DecisionInput{approval(goalUUID, "Add a rate limit"), approval(otherGoalUUID, "Add a cache")} {
		_, _, err := svc.WriteDecision(t.Context(), in)
		require.NoError(t, err)
	}
	later := approval(goalUUID, "Add a rate limit")
	later.ApprovedAt = later.ApprovedAt.Add(time.Hour)
	_, _, err = svc.WriteDecision(t.Context(), later)
	require.NoError(t, err)

	items, err := r.vault.DecidedItems(t.Context())

	require.NoError(t, err)
	require.ElementsMatch(t, []string{goalUUID, otherGoalUUID}, items)
}

func TestDecidedItems_RefusesATamperedGitFolderInsteadOfAnsweringFromIt(t *testing.T) {
	r, _ := decisionRig(t)
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git", "commondir"), []byte("../x"), 0o600))

	_, err := r.vault.DecidedItems(t.Context())

	require.ErrorIs(t, err, vaultfs.ErrTampered)
}

func TestDecidedItems_AVaultWithoutAnyCommitHasNoDecisionsAndIsNotAnError(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.RemoveAll(filepath.Join(r.dir, ".git", "refs", "heads")))
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, ".git", "refs", "heads"), 0o700))

	items, err := r.vault.DecidedItems(t.Context())

	require.NoError(t, err)
	require.Empty(t, items)
}

func TestDecidedItems_ADetachedHeadStopsTheCatchUpSoNoDuplicateIsWrittenAndTheOwnerCanGoBackToTheirBranch(t *testing.T) {
	r, svc := decisionRig(t)
	svc.Close()
	v := reopen(t, r, func(string) { r.git(t, "checkout", "--quiet", "--detach", "HEAD~1") })
	later := startService(t, v)

	written, err := later.CatchUpDecisions(t.Context(), approvals{approval(goalUUID, "Add a rate limit")})

	require.ErrorContains(t, err, "detached")
	require.Equal(t, 0, written)
	require.Empty(t, filesIn(t, filepath.Join(r.dir, "decisions")))
	require.NoError(t, v.Close())
	r.git(t, "checkout", "--quiet", "main")
	require.Equal(t, 2, r.commitCount(t))
}

func TestDecidedItems_ARebaseThatStoppedMidWayStopsTheCatchUpToo(t *testing.T) {
	r, svc := decisionRig(t)
	svc.Close()
	v := reopen(t, r, func(dir string) { require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o700)) })
	later := startService(t, v)

	written, err := later.CatchUpDecisions(t.Context(), approvals{approval(otherGoalUUID, "Add a cache")})

	require.ErrorContains(t, err, "rebase")
	require.Equal(t, 0, written)
	require.Len(t, filesIn(t, filepath.Join(r.dir, "decisions")), 1)
}

func TestDecidedItems_AMergeThatDroppedTheDecisionStillShowsItsAddCommit(t *testing.T) {
	r, svc := decisionRig(t)
	svc.Close()
	require.NoError(t, r.vault.Close())
	r.git(t, "checkout", "--quiet", "-b", "side", "HEAD~1")
	r.git(t, "commit", "--quiet", "--allow-empty", "-m", "side work")
	r.git(t, "merge", "--quiet", "--no-edit", "-s", "ours", "main")
	v := openAt(t, r.dir, gitFor(t))

	items, err := v.DecidedItems(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{goalUUID}, items)
	require.Empty(t, filesIn(t, filepath.Join(r.dir, "decisions")))
}

func TestDecidedItems_ACommitWithTwoItemTrailersListsBothGoals(t *testing.T) {
	r := newRig(t)
	r.write(t, "decisions/2026-11-27-both.md", "text")
	r.git(t, "add", "decisions/2026-11-27-both.md")
	r.git(t, "commit", "--quiet", "-m", "both\n\nSilly-Cone-Valley-Item: "+goalUUID+"\nSilly-Cone-Valley-Item: "+otherGoalUUID)

	items, err := r.vault.DecidedItems(t.Context())

	require.NoError(t, err)
	require.ElementsMatch(t, []string{goalUUID, otherGoalUUID}, items)
}

func TestDecidedItems_AnOldTreeThatCannotBeReadLeavesAVisibleProblemInTheListingAndWritesNoDecision(t *testing.T) {
	r, svc := decisionRig(t)
	_, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Later", Body: "x", At: morning})
	require.NoError(t, err)
	tree := strings.TrimSpace(r.git(t, "rev-parse", "HEAD~1^{tree}"))
	object := filepath.Join(r.dir, ".git", "objects", tree[:2], tree[2:])
	require.NoError(t, os.Chmod(object, 0o600))
	require.NoError(t, os.Remove(object))
	svc.Close()
	v := reopen(t, r, func(string) {})
	later := startService(t, v)

	written, err := later.CatchUpDecisions(t.Context(), approvals{approval(otherGoalUUID, "Add a cache")})
	require.Error(t, err)
	listing, listErr := later.List(t.Context(), records.ListInput{})

	require.NoError(t, listErr)
	require.Equal(t, 0, written)
	require.NotEmpty(t, listing.State.Problem)
	require.Len(t, filesIn(t, filepath.Join(r.dir, "decisions")), 1, "only the first decision is on disk")
}

func TestCreate_TheHundredAndFirstRecordOfOneNameIsRefusedWithATypedErrorThatTheStandupCanSayInAShortSentence(t *testing.T) {
	r := newRig(t)
	v := reopen(t, r, func(string) {})
	stamp := morning.Format(time.RFC3339)
	record, err := domain.ParseRecord(domain.RecordInput{ID: "standups/2026-11-27", Type: "standup", Title: "Standup 2026-11-27 09:30", Status: "accepted", Author: "engine", Created: stamp, Updated: stamp, Body: "x"})
	require.NoError(t, err)
	for range 100 {
		_, err := v.Create(t.Context(), record)
		require.NoError(t, err)
	}

	_, err = v.Create(t.Context(), record)

	require.ErrorIs(t, err, records.ErrNamesTaken)
	require.Len(t, filesIn(t, filepath.Join(r.dir, "standups")), 100)
}
