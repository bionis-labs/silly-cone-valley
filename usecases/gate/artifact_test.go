package gate_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

func documentRig(t *testing.T) *rig {
	t.Helper()
	r := newRigOn(t, domain.ProfileFor(domain.KindDocument, []domain.Root{rootAt(t, "repo")}, domain.ReviewChoice{}), nil)
	r.tree.files = map[string]fakeFile{"README.md": {content: "# Demo\n"}}
	return r
}

func (r *rig) changed(paths ...string) {
	r.tree.changes = nil
	for _, p := range paths {
		r.tree.changes = append(r.tree.changes, domain.FileChange{Path: p, Kind: domain.ChangeAdded})
	}
}

func artifactOf(t *testing.T, receipts []domain.Receipt) domain.Receipt {
	t.Helper()
	for _, receipt := range receipts {
		if receipt.Gate().String() == "artifact" {
			return receipt
		}
	}
	require.FailNow(t, "no artifact receipt", gateIDs(receipts))
	return domain.Receipt{}
}

func runArtifact(t *testing.T, r *rig) domain.Receipt {
	t.Helper()
	got, err := r.svc.Run(t.Context(), r.job())
	require.NoError(t, err)
	return artifactOf(t, got)
}

func TestRun_ADocumentProfileRunsTheGuardTheChecklistAndTheArtifactCheckInOrderAndStopsAtTheReview(t *testing.T) {
	r := documentRig(t)
	r.tree.files["docs/api.md"] = fakeFile{content: "# API\n\nSee [the readme](../README.md) and [anchor](#top).\n"}
	r.changed("docs/api.md")

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, gateIDs(got))
	evidence := artifactOf(t, got).Evidence()
	require.Equal(t, domain.EvidenceArtifact, evidence[0].Kind)
	require.Equal(t, "1 documents and 1 links checked", evidence[0].Summary)
	require.Equal(t, domain.JudgementPending, r.profile.Judge(r.task.Delivery(), got).Outcome)
	require.Equal(t, "review", r.profile.Judge(r.task.Delivery(), got).Gate.String())
}

func TestRun_TheArtifactCheckListsTheSubmittedCommitOnceAndReadsOnlyTheMarkdownItNeeds(t *testing.T) {
	r := documentRig(t)
	r.tree.files["docs/api.md"] = fakeFile{content: "[r](../README.md) [i](img/a.png)"}
	r.tree.files["docs/img/a.png"] = fakeFile{content: "\x89PNG\x00"}
	r.changed("docs/api.md", "docs/img/a.png")

	_ = runArtifact(t, r)

	require.Equal(t, []string{r.root + "@" + commitB}, r.tree.listed)
	require.Equal(t, []string{"docs/api.md"}, r.tree.read, "an image is never read, and a link target is looked up in the listing")
}

func TestRun_ADocumentTaskWithNoDocumentChangeListsNothing(t *testing.T) {
	r := documentRig(t)
	r.tree.changes = nil

	receipt := runArtifact(t, r)

	require.Equal(t, "0 documents and 0 links checked", receipt.Evidence()[0].Summary)
	require.Empty(t, r.tree.listed)
}

func TestRun_ABrokenRelativeLinkFailsTheArtifactCheckAndNamesTheFileAndTheLink(t *testing.T) {
	r := documentRig(t)
	r.tree.files["docs/api.md"] = fakeFile{content: "See [the guide](guide.md).\n"}
	r.changed("docs/api.md")

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	receipt := artifactOf(t, got)
	require.Equal(t, domain.VerdictFail, receipt.Verdict())
	require.Equal(t, `docs/api.md: the link "guide.md" names no file or folder at this commit (docs/guide.md)`, receipt.Evidence()[0].Summary)
	require.Equal(t, domain.JudgementFailed, r.profile.Judge(r.task.Delivery(), got).Outcome)
}

func TestRun_ABrokenLinkInAMarkdownExtensionFileIsFoundToo(t *testing.T) {
	for _, name := range []string{"docs/a.markdown", "docs/A.MARKDOWN", "docs/a.MD"} {
		r := documentRig(t)
		r.tree.files[name] = fakeFile{content: "[x](gone.md)"}
		r.changed(name)

		receipt := runArtifact(t, r)

		require.Equal(t, domain.VerdictFail, receipt.Verdict(), name)
		require.Contains(t, receipt.Evidence()[0].Summary, `names no file or folder at this commit (docs/gone.md)`, name)
	}
}

func TestRun_ALinkToAFileAddedInTheSameCommitPassesAndAnImageTargetIsCheckedLikeALink(t *testing.T) {
	r := documentRig(t)
	r.tree.files["docs/api.md"] = fakeFile{content: "[new](new.md) ![flow](img/flow.png \"Flow\")"}
	r.tree.files["docs/new.md"] = fakeFile{content: "# New\n"}
	r.tree.files["docs/img/flow.png"] = fakeFile{content: "\x89PNG\x00"}
	r.changed("docs/api.md", "docs/new.md", "docs/img/flow.png")
	require.Equal(t, domain.VerdictPass, runArtifact(t, r).Verdict())

	delete(r.tree.files, "docs/img/flow.png")
	r.changed("docs/api.md", "docs/new.md")
	failed := runArtifact(t, documentRigWith(t, r))

	require.Contains(t, failed.Evidence()[0].Summary, `the link "img/flow.png" names no file or folder`)
}

func documentRigWith(t *testing.T, from *rig) *rig {
	t.Helper()
	fresh := documentRig(t)
	fresh.tree.files, fresh.tree.changes = from.tree.files, from.tree.changes
	return fresh
}

func TestRun_AnAbsolutePathAClimbingPathAndAnEncodedClimbEachFailTheArtifactCheckWithoutALookup(t *testing.T) {
	for link, want := range map[string]string{
		"/etc/passwd":      "is an absolute path",
		"../../outside.md": "climbs out of the repository",
		"%2e%2e/%2e%2e/x":  "climbs out of the repository",
		"..%2f..%2fx.md":   "climbs out of the repository",
	} {
		r := documentRig(t)
		r.tree.files["a.md"] = fakeFile{content: "[x](" + link + ")"}
		r.changed("a.md")

		receipt := runArtifact(t, r)

		require.Equal(t, domain.VerdictFail, receipt.Verdict(), link)
		require.Contains(t, receipt.Evidence()[0].Summary, want, link)
	}
}

func TestRun_AnchorsWebAddressesAndProtocolRelativeLinksAreNotChecked(t *testing.T) {
	r := documentRig(t)
	r.tree.files["a.md"] = fakeFile{content: "[a](#x) [b](https://example.org/missing.md) [c](mailto:z@example.org) [d](README.md#nowhere) [e](//cdn.example.org/x.js)"}
	r.changed("a.md")

	require.Equal(t, domain.VerdictPass, runArtifact(t, r).Verdict())
}

func TestRun_ALinkToAFolderOrTheRootPassesAndALinkToAMissingFolderFails(t *testing.T) {
	r := documentRig(t)
	r.tree.files["docs/a.md"] = fakeFile{content: "[docs](../docs/) [here](.) [root](..) [src](../src) [sub](sub/..)"}
	r.tree.files["src/main.go"] = fakeFile{content: "package main"}
	r.changed("docs/a.md")
	require.Equal(t, domain.VerdictPass, runArtifact(t, r).Verdict())

	missing := documentRig(t)
	missing.tree.files["docs/a.md"] = fakeFile{content: "[x](nowhere/)"}
	missing.changed("docs/a.md")
	receipt := runArtifact(t, missing)
	require.Equal(t, domain.VerdictFail, receipt.Verdict())
	require.Contains(t, receipt.Evidence()[0].Summary, "names no file or folder at this commit (docs/nowhere)")
}

func TestRun_ALinkToASymlinkOrASubmoduleFailsEvenThoughALinkToAFolderPasses(t *testing.T) {
	for name, kind := range map[string]gate.EntryKind{"a symlink": gate.EntrySymlink, "a submodule": gate.EntrySubmodule, "something else": gate.EntryOther} {
		r := documentRig(t)
		r.tree.files["a.md"] = fakeFile{content: "[x](target)"}
		r.tree.files["target"] = fakeFile{kind: kind}
		r.changed("a.md")

		receipt := runArtifact(t, r)

		require.Equal(t, domain.VerdictFail, receipt.Verdict(), name)
		require.Equal(t, "a.md: the link \"target\" names a symlink or a submodule, which is neither a file nor a folder (target)", receipt.Evidence()[0].Summary, name)
	}
}

func TestRun_ADocumentThatIsASymlinkOrAnotherNonRegularEntryFailsEvenWhenItsNameIsADocumentName(t *testing.T) {
	for _, name := range []string{"notes.md", "NOTES.MD", "img/logo.png", "guide.rst"} {
		for _, kind := range []gate.EntryKind{gate.EntrySymlink, gate.EntrySubmodule, gate.EntryFolder, gate.EntryOther} {
			r := documentRig(t)
			r.tree.files[name] = fakeFile{kind: kind}
			r.changed(name)

			receipt := runArtifact(t, r)

			require.Equal(t, domain.VerdictFail, receipt.Verdict(), name)
			require.Equal(t, name+" is not a regular file: a symlink, a submodule or a folder cannot be a document", receipt.Evidence()[0].Summary, name)
		}
	}
}

func TestRun_ADocumentThatIsNotInTheListingIsAProblemNotAnError(t *testing.T) {
	r := documentRig(t)
	r.changed("ghost.md")

	receipt := runArtifact(t, r)

	require.Equal(t, "ghost.md is not in the commit", receipt.Evidence()[0].Summary)
}

func TestRun_AMarkdownFileThatIsNotUTF8OrIsOverAMebibyteFailsInPathOrder(t *testing.T) {
	r := documentRig(t)
	r.tree.files["bad.md"] = fakeFile{content: "ok \xff\xfe"}
	r.tree.files["big.md"] = fakeFile{content: strings.Repeat("a", domain.MaxMarkdownBytes+1)}
	r.tree.files["later.md"] = fakeFile{content: "\xff"}
	r.changed("bad.md", "big.md", "later.md")

	receipt := runArtifact(t, r)

	require.Equal(t, domain.VerdictFail, receipt.Verdict())
	require.Equal(t, "bad.md is not valid UTF-8\nbig.md is larger than 10 MiB\nlater.md is not valid UTF-8", receipt.Evidence()[0].Summary)
	require.Equal(t, []string{"bad.md", "later.md"}, r.tree.read, "a file over the limit is never read")
}

func TestRun_AMarkdownFileOfExactlyAMebibyteIsAccepted(t *testing.T) {
	r := documentRig(t)
	r.tree.files["exact.md"] = fakeFile{content: strings.Repeat("a", domain.MaxMarkdownBytes)}
	r.changed("exact.md")

	require.Equal(t, domain.VerdictPass, runArtifact(t, r).Verdict())
}

func TestRun_OnlyAddedAndChangedDocumentsAreReadADeletedDocumentIsNotAndACodeFileIsANoteThatIsNeverRead(t *testing.T) {
	r := documentRig(t)
	r.tree.files["docs/new.md"] = fakeFile{content: "# New\n"}
	r.tree.changes = []domain.FileChange{
		{Path: "docs/new.md", Kind: domain.ChangeModified},
		{Path: "docs/old.md", Kind: domain.ChangeDeleted},
	}

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, gateIDs(got))
	require.Equal(t, []string{"docs/new.md"}, r.tree.read)

	r = documentRig(t)
	r.tree.changes = []domain.FileChange{{Path: "main.go", Kind: domain.ChangeModified}}
	got, err = r.svc.Run(t.Context(), r.job())
	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, gateIDs(got))
	require.Equal(t, []string{"This document task changed 1 file that is not a document: \"main.go\"."}, got[0].Evidence()[0].Notes)
	require.Empty(t, r.tree.read)
	require.Empty(t, r.tree.listed)
}

func TestRun_ADocumentThatOnlyDeletesAFileStillLetsTheDocumentsThatLinkToItBeChecked(t *testing.T) {
	r := documentRig(t)
	r.tree.files["docs/a.md"] = fakeFile{content: "[old](old.md)"}
	r.tree.changes = []domain.FileChange{{Path: "docs/a.md", Kind: domain.ChangeModified}, {Path: "docs/old.md", Kind: domain.ChangeDeleted}}

	receipt := runArtifact(t, r)

	require.Equal(t, domain.VerdictFail, receipt.Verdict())
}

func TestRun_ManyDocumentsAreReadInBatchesAndTheirTargetsAreSharedFromOneListing(t *testing.T) {
	r := documentRig(t)
	var paths []string
	for i := range 150 {
		path := fmt.Sprintf("docs/d%d.md", i)
		r.tree.files[path] = fakeFile{content: "[r](../README.md) [n](d0.md)"}
		paths = append(paths, path)
	}
	r.changed(paths...)

	receipt := runArtifact(t, r)

	require.Equal(t, domain.VerdictPass, receipt.Verdict())
	require.Equal(t, "150 documents and 300 links checked", receipt.Evidence()[0].Summary)
	require.Equal(t, []int{64, 64, 22}, r.tree.batches)
	require.Len(t, r.tree.listed, 1)
}

func TestRun_AThousandLinksInOneDocumentAreAllCheckedWithNoCapAndNoLookupPerLink(t *testing.T) {
	r := documentRig(t)
	var text strings.Builder
	for i := range 1500 {
		fmt.Fprintf(&text, "[l](t%d.md)\n", i)
		r.tree.files[fmt.Sprintf("docs/t%d.md", i)] = fakeFile{content: "x"}
	}
	r.tree.files["docs/many.md"] = fakeFile{content: text.String()}
	r.changed("docs/many.md")
	require.Equal(t, "1 documents and 1500 links checked", runArtifact(t, r).Evidence()[0].Summary)

	delete(r.tree.files, "docs/t1499.md")
	receipt := runArtifact(t, documentRigWith(t, r))
	require.Equal(t, domain.VerdictFail, receipt.Verdict())
	require.Contains(t, receipt.Evidence()[0].Summary, "t1499.md")
}

func TestRun_ATreeTooLargeToListIsAFailureWithAClearMessageNotAnErrorOrAHang(t *testing.T) {
	r := documentRig(t)
	r.tree.files["a.md"] = fakeFile{content: "x"}
	r.tree.listErr = gate.ErrTreeTooLarge
	r.changed("a.md")

	receipt := runArtifact(t, r)

	require.Equal(t, domain.VerdictFail, receipt.Verdict())
	require.Equal(t, "the tree of this commit is too large to list, so the links of the documents cannot be checked", receipt.Evidence()[0].Summary)
}

func TestRun_ALinkTargetWithControlOrBidirectionalCharactersGivesAVerdictNeverAnError(t *testing.T) {
	for name, link := range map[string]string{"a raw NUL": "a\x00b.md", "an escape": "a\x1bb.md", "a bidi override": "a‮b.md", "invalid UTF-8": "a\xffb.md", "a missing target with a NUL after decoding": "a%00b.md"} {
		r := documentRig(t)
		r.tree.files["a.md"] = fakeFile{content: "[x](" + link + ")"}
		r.changed("a.md")

		got, err := r.svc.Run(t.Context(), r.job())

		require.NoError(t, err, name)
		receipt := artifactOf(t, got)
		require.Equal(t, domain.VerdictFail, receipt.Verdict(), name)
		require.NotContains(t, receipt.Evidence()[0].Summary, "\x00", name)
	}
}

func TestRun_ALinkInsideACodeFenceOrASpanIsNotChecked(t *testing.T) {
	r := documentRig(t)
	r.tree.files["a.md"] = fakeFile{content: "```go\nhandlers[name](w)\n```\n\nCall `fns[0](x)`.\n[real](README.md)\n"}
	r.changed("a.md")

	receipt := runArtifact(t, r)

	require.Equal(t, domain.VerdictPass, receipt.Verdict())
	require.Equal(t, "1 documents and 1 links checked", receipt.Evidence()[0].Summary)
}

func TestRun_TheEvidenceKeepsTheFirstProblemsAndCountsTheRest(t *testing.T) {
	r := documentRig(t)
	var text strings.Builder
	for i := range 9 {
		fmt.Fprintf(&text, "[l](gone%d.md)\n", i)
	}
	r.tree.files["a.md"] = fakeFile{content: text.String()}
	r.changed("a.md")

	lines := strings.Split(runArtifact(t, r).Evidence()[0].Summary, "\n")

	require.Len(t, lines, 6)
	require.Equal(t, "and 4 more", lines[5])
}

func TestRun_AListingOrReadThatBreaksForAnotherReasonIsAnErrorNotAFailedDocument(t *testing.T) {
	for name, tune := range map[string]func(*fakeTree){
		"listing":  func(f *fakeTree) { f.listErr = errors.New("git is gone") },
		"contents": func(f *fakeTree) { f.contentsErr = errors.New("git is gone") },
	} {
		r := documentRig(t)
		r.tree.files["a.md"] = fakeFile{content: "x"}
		tune(r.tree)
		r.changed("a.md")

		got, err := r.svc.Run(t.Context(), r.job())

		require.ErrorContains(t, err, "git is gone", name)
		require.Equal(t, []string{"guard:pass", "checklist:pass"}, gateIDs(got), name)
	}
}
