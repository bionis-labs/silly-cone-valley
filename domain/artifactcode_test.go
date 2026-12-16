package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func checked(text string) domain.MarkdownCheck {
	return domain.CheckMarkdown("docs/a.md", int64(len(text)), []byte(text))
}

func TestCheckMarkdown_CodeInAFenceOrASpanIsNotALinkWhateverTheLanguage(t *testing.T) {
	for name, text := range map[string]string{
		"go in a fence":                   "# API\n\n```go\nhandlers[name](w)\nrouter.routes[0](ctx)\n```\n",
		"js in a tilde fence":             "~~~js\nconst out = fns[0](x);\nmap[k](y)\n~~~\n",
		"python in a fence":               "```python\nresult = table[key](value)\n```\n",
		"a fence with a long end":         "````\n[x](gone.md)\n``````\n",
		"an indented fence":               "   ```\n[x](gone.md)\n   ```\n",
		"a broken link as a demo":         "```markdown\nSee [the guide](nowhere.md).\n```\n",
		"inline code":                     "Call `fns[0](x)` first.\n",
		"inline code with ticks":          "Write ``[x](gone.md)`` like that, or `[y](gone.md)`.\n",
		"inline across lines":             "A `span that\ncontinues [x](gone.md)` here.\n",
		"an unterminated fence":           "```go\nhandlers[name](w)\nand then the text goes on [x](gone.md)\n",
		"a short fence inside a long one": "````\n```\n[x](gone.md)\n````\n",
		"a fence of the wrong end":        "```\n[x](gone.md)\n~~~\n[y](gone.md)\n",
	} {
		got := checked(text)

		require.Empty(t, got.Problems, name)
		require.Empty(t, got.Targets, name)
	}
}

func TestCheckMarkdown_ALinkOutsideCodeIsStillCheckedBesideAFencedExample(t *testing.T) {
	text := "```go\nhandlers[name](w)\n```\n\nSee [the guide](guide.md) and `x[0](y)` and [more](more.md).\n\n```\ntail[1](z)\n```\n[after](after.md)\n"

	got := checked(text)

	require.Equal(t, []string{"docs/guide.md", "docs/more.md", "docs/after.md"}, targetPaths(got))
}

func TestCheckMarkdown_WhatIsNotAFenceOrASpanLeavesTheLinksBesideItChecked(t *testing.T) {
	for name, text := range map[string]string{
		"two ticks only": "``\n[x](gone.md)\n",
		"a backtick fence with a tick in its info": "```a`b\n[x](gone.md)\n",
		"a lone tick":                "it's a ` tick [x](gone.md)\n",
		"a span cut by a blank line": "`open\n\n[x](gone.md) close`\n",
		"mismatched tick runs":       "``a [x](gone.md) b`\n",
	} {
		require.Equal(t, []string{"docs/gone.md"}, targetPaths(checked(text)), name)
	}
}

func TestCheckMarkdown_AnUnterminatedFenceHidesEverythingToTheEndOfTheFile(t *testing.T) {
	text := "[before](before.md)\n```\n[inside](inside.md)\n[after](after.md)"

	require.Equal(t, []string{"docs/before.md"}, targetPaths(checked(text)))
}

func TestCheckMarkdown_AnAngleBracketTargetIsReadAndAProtocolRelativeOneIsExternal(t *testing.T) {
	got := checked("[b](<b.md>) [c](<with space.md> \"title\") ![i](<img/x y.png>) [d](//cdn.example.org/lib.js) [e](//host)")

	require.Empty(t, got.Problems)
	require.Equal(t, []string{"docs/b.md", "docs/with space.md", "docs/img/x y.png"}, targetPaths(got))
}

func TestCheckMarkdown_AFolderLinkResolvesToItsFolderAndTheRootIsDot(t *testing.T) {
	text := "[a](../docs/) [b](.) [c](..) [d](../../..) [e](sub/..) [f](sub/)"

	got := domain.CheckMarkdown("docs/a.md", int64(len(text)), []byte(text))

	require.Equal(t, []string{"docs", ".", "docs/sub"}, targetPaths(got), "docs/, . and sub/.. are all docs and are listed once")
	require.Equal(t, []string{`docs/a.md: the link "../../.." climbs out of the repository`}, got.Problems)
}

func TestCheckMarkdown_ALinkWithControlOrBidirectionalCharactersIsDescribedInPlainASCIISoItCanBeStored(t *testing.T) {
	for name, link := range map[string]string{
		"a raw NUL":       "a\x00b.md",
		"an escape":       "a\x1bb.md",
		"a bell":          "a\x07b.md",
		"a bidi override": "a‮b.md",
		"an isolate":      "⁦x.md",
		"invalid UTF-8":   "a\xffb.md",
	} {
		text := "[x](" + link + ")"

		got := checked(text)

		summary := strings.Join(got.Problems, "\n")
		for _, target := range got.Targets {
			summary += target.Quoted()
		}
		require.NotEmpty(t, summary, name)
		for _, r := range summary {
			require.True(t, r == '\n' || (r >= ' ' && r < 0x7f), "%s: %q is not plain ASCII", name, r)
		}
	}
}

func TestLinkTarget_QuotedEchoesAtMostAShortPartInASCII(t *testing.T) {
	target := domain.LinkTarget{Link: strings.Repeat("é", 200), Path: "x"}

	require.LessOrEqual(t, len(target.Quoted()), 80*6+2)
	require.True(t, strings.HasPrefix(target.Quoted(), `"\u00e9`))
}

func TestDocumentExtensions_AreTheOnesTheGuardAcceptsAndTheCopyIsNotTheTable(t *testing.T) {
	extensions := domain.DocumentExtensions()

	require.Equal(t, []string{".md", ".markdown", ".rst", ".adoc", ".png", ".jpg", ".jpeg", ".gif", ".webp"}, extensions)
	for _, ext := range extensions {
		require.True(t, domain.IsDocumentPath("x"+ext), ext)
		require.True(t, domain.IsDocumentPath("X"+strings.ToUpper(ext)), ext)
	}
	extensions[0] = ".go"
	require.True(t, domain.IsDocumentPath("a.md"))
}

func TestIsMarkdownPath_CoversMarkdownAndMarkdownAloneWhateverTheCase(t *testing.T) {
	for path, want := range map[string]bool{"a.md": true, "a.MARKDOWN": true, "a.rst": false, "a.png": false, "a.mdx": false} {
		require.Equal(t, want, domain.IsMarkdownPath(path), path)
	}
}
