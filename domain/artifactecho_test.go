package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestCheckMarkdown_EveryMessageNamesTheFileInPlainASCIIOnOneLine(t *testing.T) {
	file := "docs/a\nfake: pass‮.md"
	want := "docs/a\\nfake: pass\\u202e.md"

	link := domain.CheckMarkdown(file, 10, []byte("[x](/etc/passwd)"))
	bad := domain.CheckMarkdown(file, 3, []byte("\xff\xfe\xfd"))
	big := domain.CheckMarkdown(file, domain.MaxMarkdownBytes+1, nil)

	require.Equal(t, []string{want + `: the link "/etc/passwd" is an absolute path, a link must be relative to the file`}, link.Problems)
	require.Equal(t, []string{want + " is not valid UTF-8"}, bad.Problems)
	require.Equal(t, []string{want + " is larger than 10 MiB"}, big.Problems)
}

func TestEchoPath_ALongOrBrokenPathIsClippedAndMadeASCIIAndAPlainOneIsUnchanged(t *testing.T) {
	require.Equal(t, "docs/a b.md", domain.EchoPath("docs/a b.md"))
	require.Equal(t, `a\"b`, domain.EchoPath(`a"b`))
	require.Equal(t, `a\ufffdb`, domain.EchoPath("a\xffb"), "a byte that is not UTF-8 reads as the replacement character, as the change list names it")
	require.LessOrEqual(t, len(domain.EchoPath(string(make([]byte, 1000)))), 200*4+10)
}
