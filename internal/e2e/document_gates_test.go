package e2e_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const onePixelPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82"

func newDocumentGateWorld(t *testing.T, scope ...string) *gateWorld {
	t.Helper()
	w := newGateWorld(t)
	branch, _ := domain.ParseBranch("main")
	w.profile = domain.ProfileFor(domain.KindDocument, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(w.source), w.source, branch)}, domain.ReviewChoice{})
	project, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	goalID, err := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Write the contract", Objective: "Document it", Criteria: []string{"It is documented"}, Scope: scope})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(w.task.ID(), project, goalID, nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, contract, at())
	require.NoError(t, err)
	started, _, err := created.Start("richard", "11111111-1111-4111-8111-111111111111", domain.NewPin(w.task.Pin().Bases()), at())
	require.NoError(t, err)
	w.task = started
	return w
}

func TestDocumentGates_AGoodDocumentWithLinksToFilesOldAndNewPassesEveryGate(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t, "docs/**")
	writeFile(t, w.clone.Root, "docs/contract.md", "# Contract\n\nSee [the limit](../limit.go), [more](more.md#top), ![flow](img/flow.png) and [web](https://example.org/x.md).\n")
	writeFile(t, w.clone.Root, "docs/more.md", "More.\n")
	writeFile(t, w.clone.Root, "docs/img/flow.png", onePixelPNG)
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, verdicts(receipts))
	require.Equal(t, "3 documents and 3 links checked", receipts[2].Evidence()[0].Summary)
}

func TestDocumentGates_ADocumentTaskThatChangesCodePassesTheGuardWithANoteWhateverElseItDoes(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T, root string){
		"a go file edited": func(t *testing.T, root string) {
			writeFile(t, root, "limit.go", "package demo\n\nfunc Limit() int { return 1 }\n")
		},
		"a go file next to a document": func(t *testing.T, root string) {
			writeFile(t, root, "notes.md", "ok\n")
			writeFile(t, root, "extra.go", "package demo\n")
		},
		"a go file renamed to a document": func(t *testing.T, root string) {
			shell(t, root, "git", "mv", "limit.go", "limit.md")
		},
		"a go file made executable": func(t *testing.T, root string) {
			require.NoError(t, os.Chmod(filepath.Join(root, "limit.go"), 0o755))
		},
		"a go file with the case of its extension changed": func(t *testing.T, root string) {
			shell(t, root, "git", "mv", "limit.go", "limit.GO")
		},
		"a requirements file": func(t *testing.T, root string) {
			writeFile(t, root, "requirements.txt", "evil==1.0\n")
		},
		"a build file in a text extension": func(t *testing.T, root string) {
			writeFile(t, root, "CMakeLists.txt", "add_custom_target(x)\n")
		},
		"a script bearing image": func(t *testing.T, root string) {
			writeFile(t, root, "public/logo.svg", "<svg><script>alert(1)</script></svg>\n")
		},
		"a plain text file": func(t *testing.T, root string) {
			writeFile(t, root, "notes.txt", "x\n")
		},
		"a markdown extension that is not one": func(t *testing.T, root string) {
			writeFile(t, root, "page.mdx", "# x\n")
		},
		"a protected test file deleted": func(t *testing.T, root string) {
			shell(t, root, "git", "rm", "--quiet", "limit_test.go")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDocumentGateWorld(t)
			change(t, w.clone.Root)
			submitted, subject := w.submit(t, true)

			receipts := w.run(t, submitted, subject)

			require.Equal(t, "guard:pass", verdicts(receipts)[0])
			require.True(t, slices.ContainsFunc(receipts[0].Evidence()[0].Notes, func(n string) bool {
				return strings.HasPrefix(n, "This document task changed ")
			}), "%v", receipts[0].Evidence()[0].Notes)
		})
	}
}

func TestDocumentGates_AnExecutableDocumentAReadmeInAnOddPlaceAndAnUpperCaseExtensionAllPass(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	writeFile(t, w.clone.Root, "GUIDE.MD", "guide\n")
	require.NoError(t, os.Chmod(filepath.Join(w.clone.Root, "GUIDE.MD"), 0o755))
	writeFile(t, w.clone.Root, "docs/readme/README.md", "A README in an odd place.\n")
	writeFile(t, w.clone.Root, "node_modules/pkg/README.md", "vendored\n")
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, verdicts(receipts))
}

func TestDocumentGates_ASymlinkWithADocumentNameFailsTheArtifactCheckWhereverItPoints(t *testing.T) {
	t.Parallel()
	for name, link := range map[string]struct{ file, target string }{
		"markdown to a file outside": {"notes.md", "/etc/passwd"},
		"markdown to a sibling":      {"notes.md", "limit.go"},
		"upper case extension":       {"NOTES.MD", "limit.go"},
		"an image":                   {"img/logo.png", "../limit.go"},
		"a reStructuredText file":    {"guide.rst", "../../.."},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDocumentGateWorld(t)
			require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(w.clone.Root, link.file)), 0o755))
			require.NoError(t, os.Symlink(link.target, filepath.Join(w.clone.Root, link.file)))
			submitted, subject := w.submit(t, true)

			receipts := w.run(t, submitted, subject)

			require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:fail"}, verdicts(receipts))
			require.Equal(t, link.file+" is not a regular file: a symlink, a submodule or a folder cannot be a document", receipts[2].Evidence()[0].Summary)
		})
	}
}

func TestDocumentGates_ARegularDocumentReplacedByASymlinkKeepsItsNameButFailsTheCheck(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	writeFile(t, w.clone.Root, "README.md", "real\n")
	shell(t, w.clone.Root, "git", "add", "-A")
	shell(t, w.clone.Root, "git", "commit", "--quiet", "-m", "seed")
	require.NoError(t, os.Remove(filepath.Join(w.clone.Root, "README.md")))
	require.NoError(t, os.Symlink("limit.go", filepath.Join(w.clone.Root, "README.md")))
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, "artifact:fail", verdicts(receipts)[len(receipts)-1])
}

func TestDocumentGates_AnArtifactProblemIsFoundInTheCommitAndNotTheFolder(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		file, text, want string
	}{
		"a missing target":              {"docs/a.md", "[x](gone.md)", `docs/a.md: the link "gone.md" names no file or folder at this commit (docs/gone.md)`},
		"the wrong case of a file":      {"docs/a.md", "[x](../readme.md)", `names no file or folder at this commit (readme.md)`},
		"an absolute path":              {"docs/a.md", "[x](/etc/passwd)", `is an absolute path`},
		"a climb out":                   {"docs/a.md", "[x](../../outside.md)", `climbs out of the repository`},
		"a climb written with escapes":  {"docs/a.md", "[x](%2e%2e/%2e%2e/outside.md)", `climbs out of the repository`},
		"a link to a symlink":           {"docs/a.md", "[x](../link.md)", `names a symlink or a submodule, which is neither a file nor a folder (link.md)`},
		"bytes that are not text":       {"docs/a.md", "ok \xff\xfe", `docs/a.md is not valid UTF-8`},
		"a file over ten mebibytes":     {"docs/a.md", strings.Repeat("a", 10<<20+1), `docs/a.md is larger than 10 MiB`},
		"an image that is not in place": {"docs/a.md", "![x](missing.png)", `the link "missing.png" names no file or folder at this commit`},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDocumentGateWorld(t)
			require.NoError(t, os.Symlink("limit.go", filepath.Join(w.clone.Root, "link.md")))
			writeFile(t, w.clone.Root, "README.md", "readme\n")
			writeFile(t, w.clone.Root, tt.file, tt.text)
			submitted, subject := w.submit(t, true)

			receipts := w.run(t, submitted, subject)

			require.Equal(t, "artifact:fail", verdicts(receipts)[len(receipts)-1], name)
			require.Contains(t, receipts[len(receipts)-1].Evidence()[0].Summary, tt.want, name)
		})
	}
}

func TestDocumentGates_ALinkToAFileThatOnlyTheWorktreeHoldsDoesNotCount(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	writeFile(t, w.clone.Root, "docs/a.md", "[x](draft.md)")
	submitted, subject := w.submit(t, true)
	exclude := filepath.Join(w.source.String(), ".git", "info", "exclude")
	existing, err := os.ReadFile(exclude)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(exclude, append(existing, []byte("docs/draft.md\n")...), 0o644))
	writeFile(t, w.clone.Root, "docs/draft.md", "ignored, never committed\n")

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:fail"}, verdicts(receipts), "the link is judged at the commit")
}

func TestDocumentGates_ALinkBetweenTwoCommittedDocumentsPasses(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	writeFile(t, w.clone.Root, "docs/a.md", "[x](b.md)")
	writeFile(t, w.clone.Root, "docs/b.md", "b")
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, verdicts(receipts))
}

func TestDocumentGates_ALinkToAFolderTheRootOrAFolderWithAnAngleBracketPathPassesAndAMissingFolderFails(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	writeFile(t, w.clone.Root, "docs/guide it.md", "g\n")
	writeFile(t, w.clone.Root, "docs/a.md", "[src](../docs/) [here](.) [root](..) [api](<guide it.md>) [limit](../limit.go)\n")
	submitted, subject := w.submit(t, true)
	require.Equal(t, "artifact:pass", verdicts(w.run(t, submitted, subject))[2])

	missing := newDocumentGateWorld(t)
	writeFile(t, missing.clone.Root, "docs/a.md", "[x](nowhere/)\n")
	submitted, subject = missing.submit(t, true)
	receipts := missing.run(t, submitted, subject)
	require.Equal(t, "artifact:fail", verdicts(receipts)[2])
	require.Contains(t, receipts[2].Evidence()[0].Summary, "names no file or folder at this commit (docs/nowhere)")
}

func TestDocumentGates_ALinkToACommittedSymlinkFailsWhileALinkToItsTargetPasses(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	require.NoError(t, os.Symlink("limit.go", filepath.Join(w.clone.Root, "alias")))
	w.restartAtHead(t)
	writeFile(t, w.clone.Root, "docs/a.md", "[alias](../alias)\n")
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, "artifact:fail", verdicts(receipts)[2])
	require.Equal(t, `docs/a.md: the link "../alias" names a symlink or a submodule, which is neither a file nor a folder (alias)`, receipts[2].Evidence()[0].Summary)

	target := newDocumentGateWorld(t)
	writeFile(t, target.clone.Root, "docs/a.md", "[limit](../limit.go)\n")
	submitted, subject = target.submit(t, true)
	require.Equal(t, "artifact:pass", verdicts(target.run(t, submitted, subject))[2])
}

func TestDocumentGates_ABrokenLinkInAMarkdownExtensionFileIsFound(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	writeFile(t, w.clone.Root, "docs/guide.markdown", "[x](gone.md)\n")
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, "artifact:fail", verdicts(receipts)[2])
}

func (w *gateWorld) restartAtHead(t *testing.T) {
	t.Helper()
	shell(t, w.clone.Root, "git", "add", "-A")
	shell(t, w.clone.Root, "git", "commit", "--quiet", "-m", "seed")
	head, err := w.git.Head(t.Context(), w.clone.Root, w.task.Branch())
	require.NoError(t, err)
	project, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Write the contract", Objective: "Document it", Criteria: []string{"It is documented"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(w.task.ID(), project, goalID, nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, contract, at())
	require.NoError(t, err)
	w.task, _, err = created.Start("richard", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: w.task.Pin().Bases()[0].Root, Commit: head.Commit()}}), at())
	require.NoError(t, err)
}

func TestDocumentGates_RealImagesAndBinaryFilesGetAVerdictInsteadOfAStalledCheck(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("\x00\xff", 6<<20)
	for name, tt := range map[string]struct {
		files   map[string]string
		verdict string
		summary string
	}{
		"a real 1x1 png added":       {map[string]string{"docs/img/dot.png": onePixelPNG, "docs/a.md": "![dot](img/dot.png)\n"}, "artifact:pass", "2 documents and 1 links checked"},
		"a 12 MB png added":          {map[string]string{"docs/img/huge.png": huge}, "artifact:pass", "1 documents and 0 links checked"},
		"a 12 MB markdown file":      {map[string]string{"docs/huge.md": huge}, "artifact:fail", "docs/huge.md is larger than 10 MiB"},
		"a markdown file with a NUL": {map[string]string{"docs/nul.md": "text\x00more\n"}, "artifact:pass", "1 documents and 0 links checked"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDocumentGateWorld(t)
			for path, content := range tt.files {
				writeFile(t, w.clone.Root, path, content)
			}
			submitted, subject := w.submit(t, true)

			receipts := w.run(t, submitted, subject)

			require.Equal(t, []string{"guard:pass", "checklist:pass", tt.verdict}, verdicts(receipts))
			require.Equal(t, tt.summary, receipts[2].Evidence()[0].Summary)
		})
	}
}

func TestDocumentGates_DeletingARealImageIsAVerdictAndNotAStalledCheck(t *testing.T) {
	t.Parallel()
	w := newDocumentGateWorld(t)
	writeFile(t, w.clone.Root, "old.png", onePixelPNG)
	w.restartAtHead(t)
	shell(t, w.clone.Root, "git", "rm", "--quiet", "old.png")
	writeFile(t, w.clone.Root, "docs/a.md", "the screenshot is gone\n")
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass", "artifact:pass"}, verdicts(receipts))
}

func TestGates_ACodeTaskThatAddsABinaryFileGetsAGuardNoteInsteadOfAStalledCheck(t *testing.T) {
	t.Parallel()
	w := newGateWorld(t)
	writeFile(t, w.clone.Root, "limit.go", "package demo\n\nfunc Limit() int { return 100 }\n")
	writeFile(t, w.clone.Root, "assets/logo.png", onePixelPNG)
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass"}, verdicts(receipts))
	require.Contains(t, receipts[0].Evidence()[0].Notes, "This task touched 1 file outside its scope: \"assets/logo.png\".")
}
