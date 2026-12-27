package domain

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxShareFiles     = 50
	MaxShareBytes     = 512 << 20
	MaxShareTitle     = 120
	MaxShareNote      = 4000
	MaxShareNameRunes = 80
	MaxShareLabel     = 60

	ShareHeadBytes = 64 << 10
)

type ShareID string

func ParseShareID(s string) (ShareID, error) {
	id, err := parseUUID("share_id", s)
	return ShareID(id), err
}

func (id ShareID) String() string { return string(id) }

type ShareKind string

const (
	ShareKindImage    ShareKind = "image"
	ShareKindSVG      ShareKind = "svg"
	ShareKindMarkdown ShareKind = "markdown"
	ShareKindText     ShareKind = "text"
	ShareKindHTML     ShareKind = "html"
	ShareKindFile     ShareKind = "file"
)

func ParseShareKind(s string) (ShareKind, error) {
	switch kind := ShareKind(s); kind {
	case ShareKindImage, ShareKindSVG, ShareKindMarkdown, ShareKindText, ShareKindHTML, ShareKindFile:
		return kind, nil
	}
	return "", invalid("kind", "must be image, svg, markdown, text, html or file")
}

type ShareSide string

const (
	ShareSideBefore ShareSide = "before"
	ShareSideAfter  ShareSide = "after"
)

type SharedFile struct {
	N     int
	Name  string
	Kind  ShareKind
	Media string
	Size  int
	Hash  string
	Table bool
	Pair  int
	Side  ShareSide
	Label string
}

func (f SharedFile) StoredName() string { return strconv.Itoa(f.N) + "-" + f.Name }

type ShareContent struct {
	Size  int
	Hash  string
	Head  []byte
	Plain bool
}

func ReadShareContent(r io.Reader) (ShareContent, error) {
	sum := sha256.New()
	reader := bufio.NewReaderSize(io.TeeReader(r, sum), ShareHeadBytes)
	head, err := reader.Peek(ShareHeadBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return ShareContent{}, err
	}
	content := ShareContent{Head: bytes.Clone(head), Plain: true}
	for content.Plain {
		char, size, err := reader.ReadRune()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ShareContent{}, err
		}
		content.Size += size
		content.Plain = plainRune(char, size)
	}
	rest, err := io.Copy(io.Discard, reader)
	if err != nil {
		return ShareContent{}, err
	}
	content.Size += int(rest)
	content.Hash = hex.EncodeToString(sum.Sum(nil))
	return content, nil
}

type ShareFileInput struct {
	Name    string
	Content ShareContent
}

type ShareInput struct {
	Title string
	Note  string
	Files []ShareFileInput
	Pairs []SharePairInput
}

type SharePairInput struct {
	Label         string
	Before, After ShareFileInput
}

type ShareRequest struct {
	Title string
	Note  string
	Files []string
	Pairs []SharePairPaths
}

type SharePairPaths struct {
	Label  string
	Before string
	After  string
}

func (r ShareRequest) CheckCount() error { return checkShareCount(len(r.Files), len(r.Pairs)) }

func checkShareCount(files, pairs int) error {
	if n := files + 2*pairs; n == 0 || n > MaxShareFiles {
		return invalid("files", "must have 1 to "+strconv.Itoa(MaxShareFiles)+" files, not "+strconv.Itoa(n))
	}
	return nil
}

type shareEntry struct {
	pair  int
	side  ShareSide
	label string
	file  ShareFileInput
}

func (in ShareInput) entries() []shareEntry {
	out := make([]shareEntry, 0, len(in.Files)+2*len(in.Pairs))
	for _, f := range in.Files {
		out = append(out, shareEntry{file: f})
	}
	for i, p := range in.Pairs {
		label := strings.TrimSpace(p.Label)
		out = append(out, shareEntry{i + 1, ShareSideBefore, label, p.Before}, shareEntry{i + 1, ShareSideAfter, label, p.After})
	}
	return out
}

func (e shareEntry) parse() (SharedFile, error) {
	if e.pair == 0 {
		return ParseShareFile(e.file.Name, e.file.Content), nil
	}
	if e.file.Name == "" {
		return SharedFile{}, invalid("pairs", strconv.Quote(e.label)+" has no "+string(e.side)+" picture")
	}
	file := ParseShareFile(e.file.Name, e.file.Content)
	if file.Kind != ShareKindImage {
		return SharedFile{}, invalid("pairs", strconv.Quote(e.label)+": the "+string(e.side)+" file "+file.Name+" is not a PNG, JPEG, GIF or WebP picture")
	}
	file.Pair, file.Side, file.Label = e.pair, e.side, e.label
	return file, nil
}

func ShareSizeText(n int) string {
	return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MiB"
}

func cleanShareName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(VisibleText(name))
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return ClipRunes(name, MaxShareNameRunes)
}

func ParseShareFile(name string, content ShareContent) SharedFile {
	file := SharedFile{Name: cleanShareName(name), Size: content.Size, Hash: content.Hash}
	file.Kind, file.Media, file.Table = shareKindOf(file.Name, content)
	return file
}

func shareKindOf(name string, content ShareContent) (ShareKind, string, bool) {
	if media := imageMedia(content.Head); media != "" {
		return ShareKindImage, media, false
	}
	if looksLikeSVG(content.Head) {
		return ShareKindSVG, "image/svg+xml", false
	}
	if !content.Plain || bytes.HasPrefix(content.Head, []byte("%PDF-")) {
		return ShareKindFile, "application/octet-stream", false
	}
	ext := strings.ToLower(path.Ext(name))
	switch {
	case ext == ".html" || ext == ".htm" || looksLikeHTML(content.Head):
		return ShareKindHTML, "text/html", false
	case ext == ".md" || ext == ".markdown":
		return ShareKindMarkdown, "text/markdown", false
	}
	return ShareKindText, "text/plain", ext == ".csv" || ext == ".tsv"
}

func imageMedia(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif"
	case len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp"
	}
	return ""
}

func ImageMediaOf(data []byte) (string, bool) {
	if media := imageMedia(data); media != "" {
		return media, true
	}
	if looksLikeSVG(data) {
		return "image/svg+xml", true
	}
	return "", false
}

func plainRune(char rune, size int) bool {
	if char == utf8.RuneError && size == 1 {
		return false
	}
	return !unicode.IsControl(char) || char == '\n' || char == '\r' || char == '\t'
}

func looksLikeHTML(data []byte) bool {
	head := bytes.TrimLeft(bytes.TrimPrefix(data[:min(len(data), 512)], []byte("\xef\xbb\xbf")), " \t\r\n")
	lower := bytes.ToLower(head)
	return bytes.HasPrefix(lower, []byte("<!doctype html")) || bytes.HasPrefix(lower, []byte("<html"))
}

func looksLikeSVG(data []byte) bool {
	data = bytes.TrimPrefix(data[:min(len(data), ShareHeadBytes)], []byte("\xef\xbb\xbf"))
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		switch t := token.(type) {
		case xml.StartElement:
			return t.Name.Local == "svg"
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return false
			}
		}
	}
}

type ShareOrigin struct {
	Persona PersonaID
	Run     RunID
	Task    TaskID
}

type Share struct {
	id        ShareID
	origin    ShareOrigin
	title     string
	note      string
	files     []SharedFile
	createdAt time.Time
	removedAt time.Time
}

func checkShareText(field, text string, most int, oneLine bool) error {
	switch {
	case !utf8.ValidString(text):
		return invalid(field, "is not valid UTF-8")
	case utf8.RuneCountInString(text) > most:
		return invalid(field, "has "+strconv.Itoa(utf8.RuneCountInString(text))+" characters and at most "+strconv.Itoa(most)+" are allowed")
	case strings.ContainsRune(text, 0):
		return invalid(field, "contains a NUL character")
	case oneLine && strings.ContainsAny(text, "\n\r"):
		return invalid(field, "must be one line")
	}
	return nil
}

func AddShare(id ShareID, origin ShareOrigin, in ShareInput, at time.Time) (Share, []Event, error) {
	if _, err := ParseShareID(id.String()); err != nil {
		return Share{}, nil, err
	}
	if _, err := ParsePersonaID(origin.Persona.String()); err != nil {
		return Share{}, nil, err
	}
	title, note := strings.TrimSpace(in.Title), strings.TrimSpace(in.Note)
	problems := []error{checkShareText("title", title, MaxShareTitle, true), checkShareText("note", note, MaxShareNote, false)}
	if title == "" {
		problems = append(problems, invalid("title", "is empty"))
	}
	problems = append(problems, checkShareCount(len(in.Files), len(in.Pairs)))
	for i, p := range in.Pairs {
		field, label := "label of pair "+strconv.Itoa(i+1), strings.TrimSpace(p.Label)
		problems = append(problems, checkShareText(field, label, MaxShareLabel, true))
		if label == "" {
			problems = append(problems, invalid(field, "is empty"))
		}
	}
	var files []SharedFile
	var total int
	taken := map[string]bool{}
	for _, entry := range in.entries() {
		parsed, err := entry.parse()
		if err != nil {
			problems = append(problems, err)
			continue
		}
		total += parsed.Size
		parsed.Name = uniqueShareName(parsed.Name, taken)
		parsed.N = len(files) + 1
		files = append(files, parsed)
	}
	if total > MaxShareBytes {
		problems = append(problems, invalid("files", "the files add up to "+ShareSizeText(total)+" and at most "+ShareSizeText(MaxShareBytes)+" a share are allowed"))
	}
	if err := errors.Join(problems...); err != nil {
		return Share{}, nil, err
	}
	s := Share{id: id, origin: origin, title: title, note: note, files: files, createdAt: at}
	return s, []Event{ShareAdded{ShareID: id, PersonaID: origin.Persona, RunID: origin.Run, TaskID: origin.Task, Title: title, Note: note, Files: s.Files(), At: at}}, nil
}

func uniqueShareName(name string, taken map[string]bool) string {
	candidate := name
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		suffix := "-" + strconv.Itoa(n)
		candidate = ClipRunes(stem, MaxShareNameRunes-utf8.RuneCountInString(ext)-len(suffix)) + suffix + ext
	}
	taken[strings.ToLower(candidate)] = true
	return candidate
}

func (s Share) ID() ShareID { return s.id }

func (s Share) Origin() ShareOrigin { return s.origin }

func (s Share) PersonaID() PersonaID { return s.origin.Persona }

func (s Share) Title() string { return s.title }

func (s Share) Note() string { return s.note }

func (s Share) Files() []SharedFile { return slices.Clone(s.files) }

func (s Share) File(n int) (SharedFile, bool) {
	if n < 1 || n > len(s.files) {
		return SharedFile{}, false
	}
	return s.files[n-1], true
}

func (s Share) CreatedAt() time.Time { return s.createdAt }

func (s Share) Removed() bool { return !s.removedAt.IsZero() }

func (s Share) RemovedAt() time.Time { return s.removedAt }

func (s Share) Remove(at time.Time) (Share, []Event) {
	if s.Removed() {
		return s, nil
	}
	s.removedAt = at
	return s, []Event{ShareRemoved{ShareID: s.id, At: at}}
}

func (s Share) AddedText() string {
	pairs := 0
	for _, f := range s.files {
		pairs = max(pairs, f.Pair)
	}
	var shared []string
	if plain := len(s.files) - 2*pairs; plain > 0 {
		shared = append(shared, counted(plain, "file"))
	}
	if pairs > 0 {
		shared = append(shared, counted(pairs, "before and after pair"))
	}
	return "Shared " + strings.Join(shared, " and ") + " with the owner."
}

type ShareSnapshot struct {
	ID        ShareID
	Origin    ShareOrigin
	Title     string
	Note      string
	Files     []SharedFile
	CreatedAt time.Time
	RemovedAt time.Time
}

func (s Share) Snapshot() ShareSnapshot {
	return ShareSnapshot{ID: s.id, Origin: s.origin, Title: s.title, Note: s.note, Files: s.Files(), CreatedAt: s.createdAt, RemovedAt: s.removedAt}
}

func RestoreShare(s ShareSnapshot) (Share, error) {
	if _, err := ParseShareID(s.ID.String()); err != nil {
		return Share{}, err
	}
	for i, f := range s.Files {
		if _, err := ParseShareKind(string(f.Kind)); err != nil {
			return Share{}, err
		}
		if f.N != i+1 {
			return Share{}, invalid("files", "are not numbered in order")
		}
		paired := f.Side == ShareSideBefore || f.Side == ShareSideAfter
		if paired != (f.Pair > 0) || !paired && f.Side != "" {
			return Share{}, invalid("files", "have a side that does not match the pair")
		}
	}
	return Share{id: s.ID, origin: s.Origin, title: s.Title, note: s.Note, files: slices.Clone(s.Files), createdAt: s.CreatedAt, removedAt: s.RemovedAt}, nil
}
