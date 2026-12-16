package records_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

var someCommit = strings.Repeat("ab", 20)

func TestDiff_AsksTheVaultWithThePathTheCatalogueHoldsAndAnswersWhatItGives(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.h.diff = records.RevisionDiff{Commit: someCommit, Text: "diff --git a/x b/x\n", Truncated: true}
	r.start(t)

	got, err := r.svc.Diff(t.Context(), id, someCommit)

	require.NoError(t, err)
	require.Equal(t, r.h.diff, got)
	require.Equal(t, [][2]string{{id + ".md", someCommit}}, r.h.diffsAsked())
}

func TestDiff_ARecordTheCatalogueDoesNotHoldIsNotFoundAndTheVaultIsNotAsked(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.start(t)

	for _, id := range []string{"personas/dinesh/notes/20261127-093000-missing", "decisions/2026-11-27-nope", "standups/2099-01-01"} {
		_, err := r.svc.Diff(t.Context(), id, someCommit)

		require.ErrorIs(t, err, domain.ErrNotFound, id)
	}
	require.Empty(t, r.h.diffsAsked())
}

func TestDiff_AnIDOrAHashThatIsNotValidIsInvalidAndNothingIsAsked(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.start(t)
	cases := map[string][2]string{
		"id with a path":     {"../etc/passwd", someCommit},
		"id with the suffix": {id + ".md", someCommit},
		"empty id":           {"", someCommit},
		"id in capitals":     {"Decisions/x", someCommit},
		"empty hash":         {id, ""},
		"a branch name":      {id, "main"},
		"an option":          {id, "--output=/tmp/x"},
		"a short hash":       {id, someCommit[:12]},
		"upper case":         {id, strings.ToUpper(someCommit)},
	}

	for name, in := range cases {
		_, err := r.svc.Diff(t.Context(), in[0], in[1])

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	require.Empty(t, r.h.diffsAsked())
	_, err := r.svc.Diff(t.Context(), id, "nope")
	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, "commit", invalid.Field)
}

func TestDiff_WhileASyncRunsItSaysTheVaultIsBusyAndDoesNotWaitForIt(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	entered, release := r.h.blockNextSync()
	r.clock.Advance(5 * time.Second)
	go func() { _, _ = r.svc.List(t.Context(), records.ListInput{}) }()
	<-entered

	_, during := r.svc.Diff(t.Context(), id, someCommit)
	release <- struct{}{}

	require.ErrorIs(t, during, records.ErrBusy)
	require.ErrorIs(t, during, domain.ErrConflict)
	require.Empty(t, r.h.diffsAsked())
	eventually.Until(t, func() bool {
		_, err := r.svc.Diff(t.Context(), id, someCommit)
		return err == nil
	}, 10*time.Second, time.Millisecond, "the sync finished")
}

func TestDiff_WhatTheVaultRefusesComesBackAsItWas(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.start(t)
	for _, want := range []error{domain.NotFound("revision", domain.GitHash{}), errors.New("the vault failed")} {
		r.h.diffErr = want

		_, err := r.svc.Diff(t.Context(), id, someCommit)

		require.ErrorIs(t, err, want)
	}
}
