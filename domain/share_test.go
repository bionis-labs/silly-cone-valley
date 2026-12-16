package domain_test

import (
	"bytes"
	"strings"
	"testing"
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
		{"html by extension but binary is a file", "a.html", []byte{0, 1, 2}, domain.ShareKindFile, "application/octet-stream", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := domain.ParseShareFile(c.file, c.data)

			require.NoError(t, err)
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
		got, err := domain.ParseShareFile(in, nil)

		require.NoError(t, err)
		require.Equal(t, want, got.Name, in)
	}
}

func TestParseShareFile_RefusesAFileOverTheLimitWithItsSize(t *testing.T) {
	_, err := domain.ParseShareFile("big.bin", make([]byte, domain.MaxShareFileBytes+1))

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Contains(t, err.Error(), "10.0 MiB")
	_, err = domain.ParseShareFile("ok.bin", make([]byte, domain.MaxShareFileBytes))
	require.NoError(t, err)
}

func shareAt() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }

const shareUUID = "00000000-0000-4000-9000-000000000001"

func TestAddShare_NumbersAndRenamesDuplicates(t *testing.T) {
	in := domain.ShareInput{Title: " Report ", Note: "n", Files: []domain.ShareFileInput{
		{Name: "a.png", Data: pngBytes}, {Name: "dir/a.png", Data: pngBytes}, {Name: "A.png", Data: pngBytes}, {Name: "b.md", Data: []byte("x")},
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
	file := domain.ShareFileInput{Name: "a.txt", Data: []byte("x")}
	many := make([]domain.ShareFileInput, domain.MaxShareFiles+1)
	for i := range many {
		many[i] = file
	}
	big := domain.ShareFileInput{Name: "b.bin", Data: bytes.Repeat([]byte{0}, domain.MaxShareFileBytes)}
	cases := map[string]struct {
		in   domain.ShareInput
		want string
	}{
		"no files":     {domain.ShareInput{Title: "t"}, "must have 1 to 10 files, not 0"},
		"eleven":       {domain.ShareInput{Title: "t", Files: many}, "not 11"},
		"no title":     {domain.ShareInput{Files: []domain.ShareFileInput{file}}, "title: is empty"},
		"long title":   {domain.ShareInput{Title: strings.Repeat("é", 121), Files: []domain.ShareFileInput{file}}, "has 121 characters and at most 120"},
		"long note":    {domain.ShareInput{Title: "t", Note: strings.Repeat("x", 1001), Files: []domain.ShareFileInput{file}}, "has 1001 characters and at most 1000"},
		"two lines":    {domain.ShareInput{Title: "a\nb", Files: []domain.ShareFileInput{file}}, "must be one line"},
		"over a share": {domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{big, big, big}}, "add up to 30.0 MiB and at most 25.0 MiB"},
	}
	for name, c := range cases {
		_, events, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh"}, c.in, shareAt())

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Contains(t, err.Error(), c.want, name)
		require.Empty(t, events, name)
	}
}

func TestShare_RemoveIsIdempotentAndRestoreRoundTrips(t *testing.T) {
	s, _, err := domain.AddShare(shareUUID, domain.ShareOrigin{Persona: "dinesh", Run: "r"}, domain.ShareInput{Title: "t", Files: []domain.ShareFileInput{{Name: "a.png", Data: pngBytes}}}, shareAt())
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
