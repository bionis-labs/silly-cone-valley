package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func documentProfile(t *testing.T) domain.GateProfile {
	t.Helper()
	return domain.ProfileFor(domain.KindDocument, []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main")}, domain.ReviewChoice{})
}

func TestIsDocumentPath_OnlyTheListedExtensionsCountAndCaseIsFolded(t *testing.T) {
	for path, want := range map[string]bool{
		"README.md": true, "README.MD": true, "docs/Guide.Md": true, "a/b.markdown": true, "x.rst": true, "y.adoc": true,
		"img/a.png": true, "a.JPG": true, "a.jpeg": true, "a.gif": true, "a.webp": true,
		"notes.txt": false, "CMakeLists.txt": false, "requirements.txt": false, "constraints-dev.txt": false, "public/logo.svg": false, "a.SVG": false, ".md": true, "a/.md": true,
		"main.go": false, "main.GO": false, "a.md.go": false, "a.go.md": true, "Makefile": false, "README": false, "a.mdx": false,
		"a.md/main.go": false, "a.mdd": false, "a.m d": false, "a.md ": false, "a.mar\u212adown": false, "a.\u0131md": false, "docs": false, "": false,
		"script.sh": false, ".github/workflows/ci.yml": false, "go.mod": false, "a.tar.md.gz": false,
	} {
		require.Equal(t, want, domain.IsDocumentPath(path), path)
	}
}

func TestCheckDiff_AGuardWithTheDocumentRuleFailsEveryPathThatIsNotADocument(t *testing.T) {
	spec := guardOf(documentProfile(t))
	cases := map[string]domain.FileChange{
		"a go file added":         {Path: "main.go", Kind: domain.ChangeAdded},
		"a go file modified":      {Path: "main.go", Kind: domain.ChangeModified},
		"a go file deleted":       {Path: "main.go", Kind: domain.ChangeDeleted},
		"a mode change":           {Path: "run.sh", Kind: domain.ChangeModified},
		"a case game":             {Path: "main.GO", Kind: domain.ChangeAdded},
		"a rename's new half":     {Path: "docs/notes.go", Kind: domain.ChangeAdded},
		"a rename's old half":     {Path: "docs/notes.go", Kind: domain.ChangeDeleted},
		"a document in a go name": {Path: "a.md.go", Kind: domain.ChangeAdded},
		"a test fixture":          {Path: "testdata/golden.json", Kind: domain.ChangeModified},
		"the ci file":             {Path: ".github/workflows/ci.yml", Kind: domain.ChangeModified},
	}
	for name, change := range cases {
		got := domain.CheckDiff(spec, nil, "", []domain.FileChange{change})

		require.NotEmpty(t, got, name)
		require.Contains(t, ruleNames(got), domain.GuardNotDocument, name)
	}
}

func ruleNames(violations []domain.Violation) []domain.GuardRule {
	var rules []domain.GuardRule
	for _, v := range violations {
		rules = append(rules, v.Rule)
	}
	return rules
}

func TestCheckDiff_AGuardWithTheDocumentRulePassesDocumentsWhateverTheCaseOrTheFolder(t *testing.T) {
	got := domain.CheckDiff(guardOf(documentProfile(t)), nil, "", []domain.FileChange{
		{Path: "README.MD", Kind: domain.ChangeModified, LinesBefore: 10, LinesGone: 2},
		{Path: "docs/design/contract.md", Kind: domain.ChangeAdded},
		{Path: "docs/old.md", Kind: domain.ChangeDeleted},
		{Path: "docs/img/flow.PNG", Kind: domain.ChangeAdded},
		{Path: "node_modules/pkg/README.md", Kind: domain.ChangeAdded},
	})

	require.Empty(t, got)
}

func TestCheckDiff_TheDocumentRuleNamesEveryPathThatIsNotADocument(t *testing.T) {
	got := domain.CheckDiff(guardOf(documentProfile(t)), nil, "", []domain.FileChange{{Path: "main.go", Kind: domain.ChangeModified}, {Path: "package.json", Kind: domain.ChangeModified}})

	require.Equal(t, []domain.Violation{
		{Path: "main.go", Rule: domain.GuardNotDocument},
		{Path: "package.json", Rule: domain.GuardNotDocument},
	}, got)
}

func TestCheckDiff_ACodeGuardIsNotAffectedByTheDocumentRule(t *testing.T) {
	require.Empty(t, domain.CheckDiff(guard(t), nil, "", []domain.FileChange{{Path: "main.go", Kind: domain.ChangeModified}}))
}

func TestCheckDiff_TheDocumentRuleStillHonoursTheScopeAndTheProtectedPaths(t *testing.T) {
	scope := []domain.PathPattern{pattern(t, "docs/**")}

	got := domain.CheckDiff(guardOf(documentProfile(t)), scope, "", []domain.FileChange{{Path: "README.md", Kind: domain.ChangeModified}, {Path: ".github/PULL_REQUEST_TEMPLATE.md", Kind: domain.ChangeDeleted}})

	require.ElementsMatch(t, []domain.GuardRule{domain.GuardOutsideScope, domain.GuardOutsideScope, domain.GuardDeleted}, ruleNames(got))
}

func TestDocumentProfile_HoldsTheGuardTheChecklistTheArtifactCheckAndTheDocumentReviewInOrder(t *testing.T) {
	var ids []string
	var kinds []domain.GateKind
	var categories []string
	for _, g := range documentProfile(t).Gates() {
		ids = append(ids, g.ID().String())
		kinds = append(kinds, g.Kind())
		categories = append(categories, g.Categories()...)
		if g.Kind() == domain.GateArtifact {
			require.Equal(t, domain.ArtifactMarkdown, g.Target())
		}
	}

	require.Equal(t, []string{"guard", "checklist", "artifact", "review"}, ids)
	require.Equal(t, []domain.GateKind{domain.GateDiffGuard, domain.GateChecklist, domain.GateArtifact, domain.GateReview}, kinds)
	require.Equal(t, []string{"accuracy", "completeness", "scope", "conflicts"}, categories)
}

func TestCheckMarkdown_TheTargetOfEveryRelativeLinkAndImageIsListedResolvedAgainstTheFilesFolder(t *testing.T) {
	text := "# T\n\nSee [the guide](guide.md), [spec](../spec/api.md#top) and ![flow](img/flow.png \"Flow\").\n[again](guide.md)\n"

	got := domain.CheckMarkdown("docs/design/a.md", int64(len(text)), []byte(text))

	require.Empty(t, got.Problems)
	require.Equal(t, []domain.LinkTarget{
		{Link: "guide.md", Path: "docs/design/guide.md"},
		{Link: "../spec/api.md#top", Path: "docs/spec/api.md"},
		{Link: "img/flow.png", Path: "docs/design/img/flow.png"},
	}, got.Targets)
}

func TestCheckMarkdown_AnchorsExternalLinksAndEmptyTargetsAreNotChecked(t *testing.T) {
	text := "[a](#section) [b](https://example.org/x.md) [c](mailto:z@example.org) [d](http://x.y/../../z) [e]() [f](?plain=1) [g](C:/x/y)"

	got := domain.CheckMarkdown("a.md", int64(len(text)), []byte(text))

	require.Empty(t, got.Problems)
	require.Empty(t, got.Targets)
}

func TestCheckMarkdown_AQueryOrAnchorIsCutAndThePathIsWhatIsChecked(t *testing.T) {
	text := "[a](b.md?plain=1#l5) [c](d.md#x?y)"

	got := domain.CheckMarkdown("a.md", int64(len(text)), []byte(text))

	require.Equal(t, []string{"b.md", "d.md"}, targetPaths(got))
}

func targetPaths(check domain.MarkdownCheck) []string {
	var paths []string
	for _, target := range check.Targets {
		paths = append(paths, target.Path)
	}
	return paths
}

func TestCheckMarkdown_ALinkThatLeavesTheTreeOrIsAbsoluteOrIsBrokenIsAProblemWhateverHowItIsWritten(t *testing.T) {
	for link, want := range map[string]string{
		"../../outside.md":          "climbs out of the repository",
		"../outside.md":             "climbs out of the repository",
		"a/../../outside.md":        "climbs out of the repository",
		"%2e%2e/outside.md":         "climbs out of the repository",
		"%2E%2E/%2e%2e/x.md":        "climbs out of the repository",
		"..%2foutside.md":           "climbs out of the repository",
		"a/..%2f..%2foutside.md":    "climbs out of the repository",
		"/etc/passwd":               "is an absolute path, a link must be relative to the file",
		"%2fetc/passwd":             "is an absolute path, a link must be relative to the file",
		"bad%zz.md":                 "has a bad % escape",
		"a%00b.md":                  "has a control character",
		"a%0ab.md":                  "has a control character",
		"..":                        "climbs out of the repository",
		"docs/../..":                "climbs out of the repository",
		"sub/../../../../etc/hosts": "climbs out of the repository",
	} {
		text := "[x](" + link + ")"

		got := domain.CheckMarkdown("a.md", int64(len(text)), []byte(text))

		require.Equal(t, []string{`a.md: the link "` + link + `" ` + want}, got.Problems, link)
		require.Empty(t, got.Targets, link)
	}
}

func TestCheckMarkdown_ALinkFromAFileInAFolderMayClimbToTheRootButNotAboveIt(t *testing.T) {
	text := "[root](../../README.md) [above](../../../README.md)"

	got := domain.CheckMarkdown("docs/design/a.md", int64(len(text)), []byte(text))

	require.Equal(t, []string{"README.md"}, targetPaths(got))
	require.Equal(t, []string{`docs/design/a.md: the link "../../../README.md" climbs out of the repository`}, got.Problems)
}

func TestCheckMarkdown_AFileThatIsNotUTF8OrIsOverAMebibyteIsAProblemAndItsLinksAreNotRead(t *testing.T) {
	bad := []byte("[x](a.md) \xff\xfe")
	got := domain.CheckMarkdown("a.md", int64(len(bad)), bad)
	require.Equal(t, []string{"a.md is not valid UTF-8"}, got.Problems)
	require.Empty(t, got.Targets)

	got = domain.CheckMarkdown("big.md", domain.MaxMarkdownBytes+1, nil)
	require.Equal(t, []string{"big.md is larger than 10 MiB"}, got.Problems)

	exact := []byte(strings.Repeat("a", domain.MaxMarkdownBytes))
	require.Empty(t, domain.CheckMarkdown("exact.md", int64(len(exact)), exact).Problems)
}

func TestCheckMarkdown_AReferenceStyleLinkAndAnHTMLTagAreNotLinksTheCheckKnows(t *testing.T) {
	text := "[ref][1]\n\n[1]: missing.md\n\n<a href=\"gone.md\">x</a> <img src=\"gone.png\">\n"

	got := domain.CheckMarkdown("a.md", int64(len(text)), []byte(text))

	require.Empty(t, got.Problems)
	require.Empty(t, got.Targets)
}

func TestCheckMarkdown_AHostileLinkIsEchoedClippedAndWithoutBrokenBytes(t *testing.T) {
	text := "[x](" + strings.Repeat("../", 100) + "x.md)"

	got := domain.CheckMarkdown("a.md", int64(len(text)), []byte(text))

	require.Len(t, got.Problems, 1)
	require.Less(t, len(got.Problems[0]), 200)
}

func guardOf(p domain.GateProfile) domain.GuardSpec {
	for _, g := range p.Gates() {
		if g.Kind() == domain.GateDiffGuard {
			return g.Guard()
		}
	}
	return domain.GuardSpec{}
}
