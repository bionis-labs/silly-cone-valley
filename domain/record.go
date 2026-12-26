package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxRecordIDBytes       = 200
	maxRecordIDSegments    = 4
	maxRecordSlugLength    = 40
	maxRecordTitleRunes    = 200
	maxRecordItemBytes     = 64
	MaxRecordBodyBytes     = 1 << 19
	MaxRecordEditBodyBytes = MaxRecordBodyBytes - 1<<10
	RecordUnset            = "none"
	recordFolderPersonas   = "personas"
	recordFolderDecisions  = "decisions"
	recordFolderStandups   = "standups"
	recordFolderResearch   = "research"
	recordFolderKnowledge  = "knowledge"
)

type RecordType string

const (
	RecordNote      RecordType = "note"
	RecordDecision  RecordType = "decision"
	RecordStandup   RecordType = "standup"
	RecordResearch  RecordType = "research"
	RecordKnowledge RecordType = "knowledge"
)

type RecordID string

type RecordAuthor string

const (
	RecordAuthorOwner  RecordAuthor = "owner"
	RecordAuthorEngine RecordAuthor = "engine"
)

type RecordStatus string

const (
	RecordAccepted   RecordStatus = "accepted"
	RecordDraft      RecordStatus = "draft"
	RecordSuperseded RecordStatus = "superseded"
	RecordRetired    RecordStatus = "retired"
)

func (id RecordID) String() string { return string(id) }

func (a RecordAuthor) String() string { return string(a) }

func (id RecordID) Path() string { return string(id) + ".md" }

func ParseRecordID(s string) (RecordID, error) {
	if s == "" || len(s) > maxRecordIDBytes {
		return "", invalid("id", fmt.Sprintf("must be 1 to %d bytes", maxRecordIDBytes))
	}
	segments := strings.Split(s, "/")
	if len(segments) > maxRecordIDSegments {
		return "", invalid("id", fmt.Sprintf("has more than %d segments", maxRecordIDSegments))
	}
	if !slices.Contains(RecordRootFolders(), segments[0]) {
		return "", invalid("id", "must start with personas, decisions, standups, research or knowledge")
	}
	for _, segment := range segments {
		if segment == "" || segment[0] == '-' || strings.ContainsFunc(segment, func(r rune) bool { return !isIDRune(r) }) {
			return "", invalid("id", "segments may only hold lowercase letters, digits and hyphens, and may not start with a hyphen")
		}
	}
	return RecordID(s), nil
}

func RecordRootFolders() []string {
	return []string{recordFolderPersonas, recordFolderDecisions, recordFolderStandups, recordFolderResearch, recordFolderKnowledge}
}

func ParseRecordType(s string) (RecordType, error) {
	switch t := RecordType(s); t {
	case RecordNote, RecordDecision, RecordStandup, RecordResearch, RecordKnowledge:
		return t, nil
	}
	return "", invalid("type", "must be note, decision, standup, research or knowledge")
}

func HistoryRecordTypes() []RecordType {
	return []RecordType{RecordDecision, RecordStandup, RecordNote}
}

func ParseRecordStatus(s string) (RecordStatus, error) {
	switch status := RecordStatus(s); status {
	case RecordAccepted, RecordDraft, RecordSuperseded, RecordRetired:
		return status, nil
	}
	return "", invalid("status", "must be accepted, draft, superseded or retired")
}

func isBidiControl(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }

func isLineBreakRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp)
}

func ParseRecordAuthor(s string) (RecordAuthor, error) {
	if s == RecordUnset {
		return "", invalid("author", "must be owner, engine or a persona id")
	}
	switch a := RecordAuthor(s); a {
	case RecordAuthorOwner, RecordAuthorEngine:
		return a, nil
	}
	persona, err := ParsePersonaID(s)
	if err != nil {
		return "", invalid("author", "must be owner, engine or a persona id")
	}
	return RecordAuthor(persona), nil
}

func (a RecordAuthor) isPersona() bool { return a != RecordAuthorOwner && a != RecordAuthorEngine }

func NewRecordID(t RecordType, author RecordAuthor, at time.Time, name string) RecordID {
	switch t {
	case RecordNote:
		return RecordID(fmt.Sprintf("%s/%s/notes/%s-%s", recordFolderPersonas, author, at.UTC().Format("20060102-150405"), recordSlug(name, "note")))
	case RecordDecision:
		return RecordID(fmt.Sprintf("%s/%s-%s", recordFolderDecisions, at.Format(time.DateOnly), recordSlug(name, "decision")))
	case RecordResearch:
		return RecordID(fmt.Sprintf("%s/%s-%s", recordFolderResearch, at.Format(time.DateOnly), recordSlug(name, "research")))
	default:
		return RecordID(fmt.Sprintf("%s/%s", recordFolderStandups, at.Format(time.DateOnly)))
	}
}

func (id RecordID) Type() RecordType {
	switch first, _, _ := strings.Cut(string(id), "/"); first {
	case recordFolderDecisions:
		return RecordDecision
	case recordFolderStandups:
		return RecordStandup
	case recordFolderResearch:
		return RecordResearch
	case recordFolderKnowledge:
		return RecordKnowledge
	}
	return RecordNote
}

func RecordFolder(t RecordType, author RecordAuthor) string {
	switch t {
	case RecordNote:
		return fmt.Sprintf("%s/%s/notes", recordFolderPersonas, author)
	case RecordDecision:
		return recordFolderDecisions
	case RecordResearch:
		return recordFolderResearch
	case RecordKnowledge:
		return recordFolderKnowledge
	default:
		return recordFolderStandups
	}
}

func recordSlug(name, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case 'a' <= r && r <= 'z' || '0' <= r && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return fallback
	}
	return strings.TrimRight(slug[:min(len(slug), maxRecordSlugLength)], "-")
}

type Frontmatter struct {
	ID        RecordID
	Type      RecordType
	Title     string
	Status    RecordStatus
	Author    RecordAuthor
	Item      string
	Run       RunID
	Project   ProjectID
	DecidedBy RecordAuthor
	LedeBy    PersonaID
	Untrusted bool
	Since     time.Time
	Created   time.Time
	Updated   time.Time

	When          string
	Root          RootID
	UpdatedBy     RecordAuthor
	RetiredBy     RecordAuthor
	RetiredReason string
}

type Record struct {
	front Frontmatter
	body  string
}

type RecordInput struct {
	ID, Type, Title, Status, Author, DecidedBy string
	LedeBy, Untrusted                          string
	Item, Run, Project                         string
	Since, Created, Updated                    string
	When, Root, UpdatedBy, RetiredBy           string
	RetiredReason                              string
	Body                                       string
}

func unsetOr(s string) string {
	if s == RecordUnset {
		return ""
	}
	return s
}

func parseRecordItem(s string) (string, error) {
	s = unsetOr(s)
	if len(s) > maxRecordItemBytes || strings.ContainsFunc(s, func(r rune) bool { return !isIDRune(r) }) {
		return "", invalid("item", "may only hold lowercase letters, digits and hyphens, up to 64 bytes")
	}
	return s, nil
}

func parseRecordUntrusted(s string) (bool, error) {
	switch s {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, invalid("untrusted", `must be "true" or "false" when it is there`)
}

func parseRecordTime(field, s string, required bool) (time.Time, error) {
	if s == "" && !required {
		return time.Time{}, nil
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, invalid(field, "must be an RFC 3339 time")
	}
	if at.IsZero() {
		return time.Time{}, invalid(field, "must be a real time")
	}
	return at.UTC(), nil
}

func ParseRecord(in RecordInput) (Record, error) {
	var f Frontmatter
	id, err := ParseRecordID(in.ID)
	if err != nil {
		return Record{}, err
	}
	f.ID = id
	if f.Type, err = ParseRecordType(in.Type); err != nil {
		return Record{}, err
	}
	if f.Title, err = parseRecordTitle(in.Title); err != nil {
		return Record{}, err
	}
	if f.Status, err = ParseRecordStatus(in.Status); err != nil {
		return Record{}, err
	}
	if f.Author, err = ParseRecordAuthor(in.Author); err != nil {
		return Record{}, err
	}
	if decidedBy := unsetOr(in.DecidedBy); decidedBy != "" {
		if f.DecidedBy, err = ParseRecordAuthor(decidedBy); err != nil {
			return Record{}, invalid("decided_by", "must be owner, engine or a persona id")
		}
	}
	if ledeBy := unsetOr(in.LedeBy); ledeBy != "" {
		if f.LedeBy, err = ParsePersonaID(ledeBy); err != nil {
			return Record{}, invalid("lede_by", "must be none or a persona id")
		}
	}
	if f.Untrusted, err = parseRecordUntrusted(in.Untrusted); err != nil {
		return Record{}, err
	}
	if f.Item, err = parseRecordItem(in.Item); err != nil {
		return Record{}, err
	}
	if run := unsetOr(in.Run); run != "" {
		parsed, err := ParseRunID(run)
		if err != nil {
			return Record{}, invalid("run", "must be none or a run id")
		}
		f.Run = parsed
	}
	if project := unsetOr(in.Project); project != "" {
		parsed, err := ParseProjectID(project)
		if err != nil {
			return Record{}, invalid("project", "must be none or a project id")
		}
		f.Project = parsed
	}
	if f.Since, err = parseRecordTime("since", in.Since, false); err != nil {
		return Record{}, err
	}
	if f.Created, err = parseRecordTime("created", in.Created, true); err != nil {
		return Record{}, err
	}
	if f.Updated, err = parseRecordTime("updated", in.Updated, true); err != nil {
		return Record{}, err
	}
	if err := parseKnowledgeFront(&f, in); err != nil {
		return Record{}, err
	}
	body, err := parseRecordBody(in.Body, MaxRecordBodyBytes)
	if err != nil {
		return Record{}, err
	}
	if err := checkRecordRules(f); err != nil {
		return Record{}, err
	}
	return Record{front: f, body: body}, nil
}

func parseRecordTitle(s string) (string, error) {
	title := strings.TrimSpace(s)
	if title == "" || !utf8.ValidString(title) || utf8.RuneCountInString(title) > maxRecordTitleRunes || strings.ContainsFunc(title, isLineBreakRune) || strings.ContainsFunc(title, isBidiControl) {
		return "", invalid("title", fmt.Sprintf("must be 1 to %d characters on one line", maxRecordTitleRunes))
	}
	return title, nil
}

func parseRecordBody(s string, limit int) (string, error) {
	body := strings.TrimSpace(s)
	if len(body) > limit || strings.ContainsRune(body, 0) || !utf8.ValidString(body) {
		return "", invalid("body", "is too long or holds characters that are not text")
	}
	return body, nil
}

func checkRecordRules(f Frontmatter) error {
	switch f.Type {
	case RecordNote:
		if !f.Author.isPersona() {
			return invalid("author", "a note is written by a persona")
		}
	case RecordDecision:
		if f.Item == "" {
			return invalid("item", "a decision names what it decides")
		}
		if f.DecidedBy == "" {
			return invalid("decided_by", "a decision names who decided")
		}
	case RecordStandup:
		if f.Author != RecordAuthorEngine {
			return invalid("author", "a standup is written by the engine")
		}
	case RecordResearch:
		if !f.Author.isPersona() {
			return invalid("author", "a research record is written by a persona")
		}
		if f.Item == "" {
			return invalid("item", "a research record names the task it answers")
		}
	case RecordKnowledge:
		return checkKnowledgeRules(f)
	}
	if f.When != "" || f.Root != "" || f.UpdatedBy != "" || f.RetiredBy != "" || f.RetiredReason != "" || f.Status == RecordRetired {
		return invalid("type", "only a knowledge entry has when, root, updated_by, retired_by, retired_reason or the status retired")
	}
	if f.LedeBy != "" && f.Type != RecordStandup {
		return invalid("lede_by", "only a standup has a lede")
	}
	return nil
}

var lineBreaks = regexp.MustCompile(`\r+\n|\r`)

func (r Record) WithEdit(title, body string, at time.Time) (Record, error) {
	newTitle, err := parseRecordTitle(title)
	if err != nil {
		return Record{}, err
	}
	body = lineBreaks.ReplaceAllString(body, "\n")
	if size := len(strings.TrimSpace(body)); size > MaxRecordEditBodyBytes {
		return Record{}, fmt.Errorf("%w: the body is %d bytes and may be at most %d", ErrTooLarge, size, MaxRecordEditBodyBytes)
	}
	newBody, err := parseRecordBody(body, MaxRecordEditBodyBytes)
	if err != nil {
		return Record{}, err
	}
	r.front.Title, r.body, r.front.Updated = newTitle, newBody, at.UTC()
	return r, nil
}

func (r Record) Front() Frontmatter { return r.front }

func (r Record) Body() string { return r.body }

func (r Record) ID() RecordID { return r.front.ID }

func (r Record) WithID(id RecordID) (Record, error) {
	parsed, err := ParseRecordID(id.String())
	if err != nil {
		return Record{}, err
	}
	r.front.ID = parsed
	return r, nil
}

func (r Record) Links() []string {
	var out []string
	seen := map[string]struct{}{}
	body := r.body
	scan, closeAt, pipeAt := 0, -2, -2
	for {
		open := strings.Index(body[scan:], "[[")
		if open < 0 {
			return out
		}
		inner := scan + open + 2
		if closeAt != -1 && closeAt < inner {
			closeAt = indexFrom(body, "]]", inner)
		}
		if closeAt == -1 {
			return out
		}
		if pipeAt != -1 && pipeAt < inner {
			pipeAt = indexFrom(body, "|", inner)
		}
		end := closeAt
		if pipeAt != -1 && pipeAt < closeAt {
			end = pipeAt
		}
		raw := body[inner:end]
		if strings.Contains(raw, "[") {
			scan = inner
			continue
		}
		target := strings.TrimSpace(raw)
		if target == "" || strings.Contains(target, "\n") {
			scan = inner
			continue
		}
		scan = closeAt + 2
		if _, known := seen[target]; !known {
			seen[target] = struct{}{}
			out = append(out, strings.Clone(target))
		}
	}
}

func indexFrom(s, sub string, from int) int {
	i := strings.Index(s[from:], sub)
	if i < 0 {
		return -1
	}
	return from + i
}
