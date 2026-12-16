package gate_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

func manyDocuments(t *testing.T, broken ...int) *rig {
	t.Helper()
	r := documentRig(t)
	var paths []string
	for i := range 150 {
		path := fmt.Sprintf("docs/d%03d.md", i)
		content := "[r](../README.md)"
		for _, b := range broken {
			if i == b {
				content = fmt.Sprintf("[x](gone%d.md)", i)
			}
		}
		r.tree.files[path] = fakeFile{content: content}
		paths = append(paths, path)
	}
	r.changed(paths...)
	return r
}

func TestRun_AProblemInTheThirdBatchOfDocumentsIsReportedNotLostToAnEarlierBatch(t *testing.T) {
	r := manyDocuments(t, 130)

	receipt := runArtifact(t, r)

	require.Equal(t, domain.VerdictFail, receipt.Verdict())
	require.Equal(t, `docs/d130.md: the link "gone130.md" names no file or folder at this commit (docs/gone130.md)`, receipt.Evidence()[0].Summary)
	require.Equal(t, []int{64, 64, 22}, r.tree.batches)
}

func TestRun_ProblemsInEveryBatchAreAllKeptInDocumentOrder(t *testing.T) {
	r := manyDocuments(t, 3, 70, 140)

	lines := strings.Split(runArtifact(t, r).Evidence()[0].Summary, "\n")

	require.Len(t, lines, 3)
	require.Contains(t, lines[0], "d003.md")
	require.Contains(t, lines[1], "d070.md")
	require.Contains(t, lines[2], "d140.md")
}

func TestRun_AFileNameWithALineBreakOrBidirectionalCharactersIsEchoedOnOneLineInPlainASCII(t *testing.T) {
	for name, file := range map[string]string{"a line break": "a\nfake: pass.md", "a bidi override": "a‮b.md", "invalid UTF-8": "a\xffb.md"} {
		r := documentRig(t)
		r.tree.files[file] = fakeFile{content: "[x](gone‮.md)"}
		r.changed(file)

		summary := runArtifact(t, r).Evidence()[0].Summary

		require.NotContains(t, summary, "\n", name)
		for _, c := range summary {
			require.True(t, c >= ' ' && c < 0x7f, "%s: %q in %q", name, c, summary)
		}
		require.Contains(t, summary, "the link", name)
	}
}

func TestRun_ANonRegularOrMissingDocumentWithAnOddNameIsEchoedInPlainASCIIToo(t *testing.T) {
	r := documentRig(t)
	r.tree.files["a\nb.md"] = fakeFile{kind: gate.EntrySymlink}
	r.changed("a\nb.md", "ghost\nc.md")

	summary := runArtifact(t, r).Evidence()[0].Summary

	require.Equal(t, "a\\nb.md is not a regular file: a symlink, a submodule or a folder cannot be a document\nghost\\nc.md is not in the commit", summary)
}

func TestRun_AGuardViolationOnAPathWithALineBreakIsEchoedOnOneLine(t *testing.T) {
	r := documentRig(t)
	r.tree.changes = []domain.FileChange{{Path: "x\ny.go", Kind: domain.ChangeAdded}}

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	guard := got[0]
	require.Equal(t, "guard", guard.Gate().String())
	require.Equal(t, []string{"This document task changed 1 file that is not a document: \"x\\ny.go\"."}, guard.Evidence()[0].Notes)
}
