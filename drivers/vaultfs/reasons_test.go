package vaultfs_test

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

var update = flag.Bool("update", false, "rewrite testdata/problem_reasons.txt")

func reasonLines() string {
	var b strings.Builder
	for _, reason := range vaultfs.Reasons() {
		b.WriteString("vault " + reason + "\n")
	}
	for _, pattern := range vaultfs.ReasonPatterns() {
		b.WriteString("vault-pattern " + pattern + "\n")
	}
	b.WriteString("vault " + records.ProblemScan + "\n")
	b.WriteString("vault " + records.ProblemDecisions + "\n")
	b.WriteString("history " + records.HistoryBusy + "\n")
	b.WriteString("history " + records.HistoryUnreadable + "\n")
	return b.String()
}

func TestReasons_TheWordsTheWireCarriesArePinnedForTheClient(t *testing.T) {
	const golden = "testdata/problem_reasons.txt"
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(reasonLines()), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err, "run: go test ./drivers/vaultfs -run Reasons -update")

	require.Equal(t, string(want), reasonLines())
}

func TestReasons_EveryFailureOfTheRepositoryIsOneOfTheListedReasons(t *testing.T) {
	failures := map[string]error{
		"tampered": vaultfs.ErrTampered,
		"locked":   vaultfs.LockedError(),
		"too long": context.DeadlineExceeded,
		"anything": errors.New("boom"),
		"detached": vaultfs.UnfinishedError("git is on a detached HEAD"),
		"merge":    vaultfs.UnfinishedError("merge in progress"),
		"cherry":   vaultfs.UnfinishedError("cherry-pick in progress"),
		"revert":   vaultfs.UnfinishedError("revert in progress"),
		"rebase":   vaultfs.UnfinishedError("rebase in progress"),
	}
	for name, err := range failures {
		require.True(t, slices.Contains(vaultfs.Reasons(), vaultfs.FailureReason(err)), name)
	}
	require.Equal(t, "git is busy", vaultfs.FailureReason(vaultfs.LockedError()))
	require.Equal(t, "git folder is not trusted", vaultfs.FailureReason(vaultfs.ErrTampered))
}

func matchesPattern(pattern, text string) bool {
	parts := strings.Split(pattern, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile("^" + strings.Join(parts, ".+") + "$").MatchString(text)
}

func TestReasons_ABlockedFolderGivesAMessageThatOneOfTheListedPatternsMatches(t *testing.T) {
	cases := map[string][]string{
		"one":      {"decisions"},
		"two":      {"decisions", "personas"},
		"three":    {"decisions", "personas", "standups"},
		"four":     {"decisions", "personas", "standups", "research"},
		"research": {"research"},
	}
	for name, blocked := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			v := reopen(t, r, func(dir string) {
				for _, folder := range blocked {
					require.NoError(t, os.Remove(filepath.Join(dir, folder)))
					require.NoError(t, os.WriteFile(filepath.Join(dir, folder), []byte("x"), 0o600))
				}
			})

			problem := v.State().Problem

			require.NotEmpty(t, problem)
			require.True(t, slices.ContainsFunc(vaultfs.ReasonPatterns(), func(pattern string) bool { return matchesPattern(pattern, problem) }), problem)
		})
	}
}

func TestReasons_ACapitalisedFolderGivesAMessageThatOneOfTheListedPatternsMatches(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("this disk tells cases apart, so a capitalised folder blocks nothing")
	}
	r := newRig(t)
	v := reopen(t, r, func(dir string) {
		require.NoError(t, os.Rename(filepath.Join(dir, "decisions"), filepath.Join(dir, "decisions-moved")))
		require.NoError(t, os.Rename(filepath.Join(dir, "decisions-moved"), filepath.Join(dir, "Decisions")))
	})

	problem := v.State().Problem

	require.NotEmpty(t, problem)
	require.True(t, slices.ContainsFunc(vaultfs.ReasonPatterns(), func(pattern string) bool { return matchesPattern(pattern, problem) }), problem)
}
