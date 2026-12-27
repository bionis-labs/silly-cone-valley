package domain_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var (
	pngBytes  = append([]byte("\x89PNG\r\n\x1a\n"), 0, 0, 0, 13)
	jpegBytes = []byte{0xff, 0xd8, 0xff, 0xe0, 0, 0x10}
	gifBytes  = []byte("GIF89a\x01\x00")
	webpBytes = []byte("RIFF\x10\x00\x00\x00WEBPVP8 ")
)

func contentOf(data []byte) domain.ShareContent {
	content, _ := domain.ReadShareContent(bytes.NewReader(data))
	return content
}

func sized(name string, size int) domain.ShareFileInput {
	content := contentOf(pngBytes)
	content.Size = size
	return domain.ShareFileInput{Name: name, Content: content}
}

func TestParseShareFile_TellsAFileByItsContent(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		data  []byte
		kind  domain.ShareKind
		media string
		table bool
	}{
		{"a png", "shot.png", pngBytes, domain.ShareKindImage, "image/png", false},
		{"a png named txt", "notes.txt", pngBytes, domain.ShareKindImage, "image/png", false},
		{"a jpeg", "a.jpg", jpegBytes, domain.ShareKindImage, "image/jpeg", false},
		{"a gif named md", "a.md", gifBytes, domain.ShareKindImage, "image/gif", false},
		{"a webp", "a.webp", webpBytes, domain.ShareKindImage, "image/webp", false},
		{"an svg", "logo.svg", []byte(`<?xml version="1.0"?><!-- c --><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), domain.ShareKindSVG, "image/svg+xml", false},
		{"an svg with no extension", "logo", []byte("\xef\xbb\xbf  <svg/>"), domain.ShareKindSVG, "image/svg+xml", false},
		{"text named svg", "x.svg", []byte("hello <svg"), domain.ShareKindText, "text/plain", false},
		{"markdown", "README.md", []byte("# Hi\n"), domain.ShareKindMarkdown, "text/markdown", false},
		{"markdown by long extension", "r.markdown", []byte("x"), domain.ShareKindMarkdown, "text/markdown", false},
		{"html by extension", "r.html", []byte("<p>x</p>"), domain.ShareKindHTML, "text/html", false},
		{"htm by extension", "r.HTM", []byte("x"), domain.ShareKindHTML, "text/html", false},
		{"html by content", "report", []byte("\n  <!DOCTYPE HTML><html>"), domain.ShareKindHTML, "text/html", false},
		{"csv is a table", "t.csv", []byte("a,b\n1,2\n"), domain.ShareKindText, "text/plain", true},
		{"tsv is a table", "t.tsv", []byte("a\tb\n"), domain.ShareKindText, "text/plain", true},
		{"json is text", "a.json", []byte(`{"a":1}`), domain.ShareKindText, "text/plain", false},
		{"empty is text", "empty.log", nil, domain.ShareKindText, "text/plain", false},
		{"a control character makes it a file", "a.txt", []byte("a\x00b"), domain.ShareKindFile, "application/octet-stream", false},
		{"invalid utf-8 is a file", "a.txt", []byte{0xff, 0xfe, 'a'}, domain.ShareKindFile, "application/octet-stream", false},
		{"a pdf is a file", "a.pdf", []byte("%PDF-1.7\n\x00\x01"), domain.ShareKindFile, "application/octet-stream", false},
		{"a pdf of plain characters is a file", "a.pdf", []byte("%PDF-1.4\n%%EOF\n"), domain.ShareKindFile, "application/octet-stream", false},
		{"html by extension but binary is a file", "a.html", []byte{0, 1, 2}, domain.ShareKindFile, "application/octet-stream", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := domain.ParseShareFile(c.file, contentOf(c.data))

			require.Equal(t, c.kind, got.Kind)
			require.Equal(t, c.media, got.Media)
			require.Equal(t, c.table, got.Table)
			require.Equal(t, len(c.data), got.Size)
			require.Len(t, got.Hash, 64)
		})
	}
}

func TestParseShareFile_CleansTheName(t *testing.T) {
	cases := map[string]string{
		"/tmp/work/shot.png":    "shot.png",
		`C:\work\shot.png`:      "shot.png",
		"a\u202eb.png":          "a<U+202E>b.png",
		"":                      "file",
		"..":                    "file",
		"dir/":                  "file",
		strings.Repeat("x", 90): strings.Repeat("x", 80),
	}
	for in, want := range cases {
		got := domain.ParseShareFile(in, contentOf(nil))

		require.Equal(t, want, got.Name, in)
	}
}

func TestReadShareContent_ReadsTheWholeStreamButKeepsOnlyItsHead(t *testing.T) {
	late := strings.Repeat("a line of text\n", 20_000)
	split := strings.Repeat("é", domain.ShareHeadBytes)
	cases := map[string]struct {
		data  string
		plain bool
	}{
		"empty":                              {"", true},
		"text longer than the head":          {late, true},
		"a control character past the head":  {late + "\x00" + late, false},
		"a cut character at the end":         {late + "\xc3", false},
		"characters split between two reads": {"x" + split, true},
	}
	for name, c := range cases {
		content, err := domain.ReadShareContent(iotest.HalfReader(strings.NewReader(c.data)))

		require.NoError(t, err, name)
		sum := sha256.Sum256([]byte(c.data))
		require.Equal(t, hex.EncodeToString(sum[:]), content.Hash, name)
		require.Equal(t, len(c.data), content.Size, name)
		require.Equal(t, c.plain, content.Plain, name)
		require.Equal(t, c.data[:min(len(c.data), domain.ShareHeadBytes)], string(content.Head), name)
	}
	_, err := domain.ReadShareContent(iotest.TimeoutReader(strings.NewReader(late)))
	require.ErrorIs(t, err, iotest.ErrTimeout)
}

func shareAt() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }

const shareUUID = "00000000-0000-4000-9000-000000000001"

func TestAddShare_NumbersAndRenamesDuplicates(t *testing.T) {
	in := domain.ShareInput{Title: " Report ", Note: "n", Files: []domain.ShareFileInput{
		{Name: "a.png", Content: contentOf(pngBytes)}, {Name: "dir/a.png", Content: contentOf(pngBytes)}, {Name: "A.png", Content: contentOf(pngBytes)}, {Name: "b.md", Content: contentOf([]byte("x"))},
	}}

	s, events, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh", Run: "run-1", Task: "task-1"}, in, shareAt())

	require.NoError(t, err)
	require.Equal(t, "Report", s.Title())
	var names []string
	for _, f := range s.Files() {
		names = append(names, f.StoredName())
	}
	require.Equal(t, []string{"1-a.png", "2-a-2.png", "3-A-3.png", "4-b.md"}, names)
	require.Equal(t, "Shared 4 files with the owner.", s.AddedText())
	require.Len(t, events, 1)
	require.Equal(t, s.Files(), events[0].(domain.ShareAdded).Files)
}

func TestAddShare_RefusesWithTheCountAndNeverClips(t *testing.T) {
	file := domain.ShareFileInput{Name: "a.txt", Content: contentOf([]byte("x"))}
	many := make([]domain.ShareFileInput, domain.MaxShareFiles+1)
	for i := range many {
		many[i] = file
	}
	big := sized("b.png", 200<<20)
	cases := map[string]struct {
		in   domain.ShareInput
		want string
	}{
		"no files":     {domain.ShareInput{Title: "t"}, "must have 1 to 50 files, not 0"},
		"too many":     {domain.ShareInput{Title: "t", Files: many}, "not 51"},
		"no title":     {domain.ShareInput{Files: []domain.ShareFileInput{file}}, "title: is empty"},
		"long title":   {domain.ShareInput{Title: strings.Repeat("é", 121), Files: []domain.ShareFileInput{file}}, "has 121 characters and at most 120"},
		"long note":    {domain.ShareInput{Title: "t", Note: strings.Repeat("x", 4001), Files: []domain.ShareFileInput{file}}, "has 4001 characters and at most 4000"},
		"two lines":    {domain.ShareInput{Title: "a\nb", Files: []domain.ShareFileInput{file}}, "must be one line"},
		"over a share": {domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{big, big, big}}, "add up to 600.0 MiB and at most 512.0 MiB"},
	}
	_, _, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh"}, domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{sized("a.png", domain.MaxShareBytes)}}, shareAt())
	require.NoError(t, err)
	for name, c := range cases {
		_, events, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh"}, c.in, shareAt())

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Contains(t, err.Error(), c.want, name)
		require.Empty(t, events, name)
	}
}

func TestShare_RemoveIsIdempotentAndRestoreRoundTrips(t *testing.T) {
	s, _, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh", Run: "r"}, domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{{Name: "a.png", Content: contentOf(pngBytes)}}}, shareAt())
	require.NoError(t, err)

	removed, events := s.Remove(shareAt().Add(time.Hour))
	again, more := removed.Remove(shareAt().Add(2 * time.Hour))

	require.True(t, removed.Removed())
	require.Len(t, events, 1)
	require.Empty(t, more)
	require.Equal(t, removed, again)
	back, err := domain.RestoreShare(removed.Snapshot())
	require.NoError(t, err)
	require.Equal(t, removed, back)
	_, err = domain.RestoreShare(domain.ShareSnapshot{ID: "nope"})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestImageMediaOf_OnlyPicturesPass(t *testing.T) {
	media, ok := domain.ImageMediaOf(pngBytes)
	require.True(t, ok)
	require.Equal(t, "image/png", media)
	media, ok = domain.ImageMediaOf([]byte("<svg/>"))
	require.True(t, ok)
	require.Equal(t, "image/svg+xml", media)
	_, ok = domain.ImageMediaOf([]byte("<html></html>"))
	require.False(t, ok)
}

func pair(label string) domain.SharePairInput {
	return domain.SharePairInput{Label: label, Before: domain.ShareFileInput{Name: "old/shot.png", Content: contentOf(pngBytes)}, After: domain.ShareFileInput{Name: "new/shot.png", Content: contentOf(jpegBytes)}}
}

func TestAddShare_PairsFollowThePlainFilesAndCountAsTwoFilesEach(t *testing.T) {
	in := domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{{Name: "shot.png", Content: contentOf(gifBytes)}}, Pairs: []domain.SharePairInput{pair(" Settings, dark "), pair("Settings, dark")}}

	s, events, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh", Run: "r"}, in, shareAt())

	require.NoError(t, err)
	type got struct {
		n, pair int
		side    domain.ShareSide
		label   string
		name    string
	}
	var files []got
	for _, f := range s.Files() {
		files = append(files, got{f.N, f.Pair, f.Side, f.Label, f.Name})
	}
	require.Equal(t, []got{
		{1, 0, "", "", "shot.png"},
		{2, 1, domain.ShareSideBefore, "Settings, dark", "shot-2.png"},
		{3, 1, domain.ShareSideAfter, "Settings, dark", "shot-3.png"},
		{4, 2, domain.ShareSideBefore, "Settings, dark", "shot-4.png"},
		{5, 2, domain.ShareSideAfter, "Settings, dark", "shot-5.png"},
	}, files)
	for i, data := range [][]byte{gifBytes, pngBytes, jpegBytes, pngBytes, jpegBytes} {
		require.Equal(t, contentOf(data).Hash, s.Files()[i].Hash)
	}
	require.Equal(t, s.Files(), events[0].(domain.ShareAdded).Files)
	require.Equal(t, "Shared 1 file and 2 before and after pairs with the owner.", s.AddedText())
	back, err := domain.RestoreShare(s.Snapshot())
	require.NoError(t, err)
	require.Equal(t, s, back)
}

func TestAddShare_SaysWhatItSharedForOneAndManyOfEach(t *testing.T) {
	file := domain.ShareFileInput{Name: "a.txt", Content: contentOf([]byte("x"))}
	cases := []struct {
		files, pairs int
		want         string
	}{
		{1, 0, "Shared 1 file with the owner."},
		{2, 0, "Shared 2 files with the owner."},
		{0, 1, "Shared 1 before and after pair with the owner."},
		{0, 2, "Shared 2 before and after pairs with the owner."},
		{2, 1, "Shared 2 files and 1 before and after pair with the owner."},
	}
	for _, c := range cases {
		in := domain.ShareInput{Title: "t"}
		for range c.files {
			in.Files = append(in.Files, file)
		}
		for range c.pairs {
			in.Pairs = append(in.Pairs, pair("p"))
		}

		s, _, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh"}, in, shareAt())

		require.NoError(t, err)
		require.Equal(t, c.want, s.AddedText())
	}
}

func TestAddShare_RefusesABadPairAndSharesNothing(t *testing.T) {
	spoil := func(change func(*domain.SharePairInput)) domain.ShareInput {
		p := pair("Settings, dark")
		change(&p)
		return domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{{Name: "a.txt", Content: contentOf([]byte("x"))}}, Pairs: []domain.SharePairInput{p}}
	}
	many := domain.ShareInput{Title: "t"}
	for range 26 {
		many.Pairs = append(many.Pairs, pair("p"))
	}
	half := sized("h.png", 200<<20)
	big := domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{half}, Pairs: []domain.SharePairInput{{Label: "p", Before: half, After: half}}}
	cases := map[string]struct {
		in   domain.ShareInput
		want string
	}{
		"too many pairs": {many, "must have 1 to 50 files, not 52"},
		"no before":      {spoil(func(p *domain.SharePairInput) { p.Before = domain.ShareFileInput{} }), `pairs: "Settings, dark" has no before picture`},
		"no after":       {spoil(func(p *domain.SharePairInput) { p.After = domain.ShareFileInput{} }), `pairs: "Settings, dark" has no after picture`},
		"text": {spoil(func(p *domain.SharePairInput) {
			p.After = domain.ShareFileInput{Name: "docs/notes.md", Content: contentOf([]byte("# x"))}
		}), `pairs: "Settings, dark": the after file notes.md is not a PNG, JPEG, GIF or WebP picture`},
		"an svg": {spoil(func(p *domain.SharePairInput) {
			p.Before = domain.ShareFileInput{Name: "a.png", Content: contentOf([]byte("<svg/>"))}
		}), `pairs: "Settings, dark": the before file a.png is not a PNG, JPEG, GIF or WebP picture`},
		"no label":     {spoil(func(p *domain.SharePairInput) { p.Label = "  " }), "label of pair 1: is empty"},
		"long label":   {spoil(func(p *domain.SharePairInput) { p.Label = strings.Repeat("é", 61) }), "label of pair 1: has 61 characters and at most 60"},
		"two lines":    {spoil(func(p *domain.SharePairInput) { p.Label = "a\nb" }), "label of pair 1: must be one line"},
		"over a share": {big, "add up to 600.0 MiB and at most 512.0 MiB"},
	}
	for name, c := range cases {
		s, events, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh"}, c.in, shareAt())

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Contains(t, err.Error(), c.want, name)
		require.Empty(t, events, name)
		require.Empty(t, s.Files(), name)
	}
	_, _, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh"}, spoil(func(p *domain.SharePairInput) { p.Label = strings.Repeat("é", 60) }), shareAt())
	require.NoError(t, err)
}

func TestRestoreShare_RefusesASideThatDoesNotMatchItsPair(t *testing.T) {
	for name, f := range map[string]domain.SharedFile{
		"unknown side":  {N: 1, Kind: domain.ShareKindImage, Pair: 1, Side: "during"},
		"no side":       {N: 1, Kind: domain.ShareKindImage, Pair: 1},
		"side, no pair": {N: 1, Kind: domain.ShareKindImage, Side: domain.ShareSideAfter},
	} {
		_, err := domain.RestoreShare(domain.ShareSnapshot{ID: shareUUID, Files: []domain.SharedFile{f}})

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}
