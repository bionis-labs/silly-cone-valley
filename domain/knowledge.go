package domain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxKnowledgeTitleRunes  = 80
	MaxKnowledgeWhenRunes   = 160
	MaxKnowledgeTextRunes   = 8000
	MaxKnowledgeReasonRunes = 1000
	KnowledgeWholeBudget    = 8000
	KnowledgeLineBudget     = 4000
	KnowledgeStaleAfter     = 60 * 24 * time.Hour
	KnowledgeSaveTool       = "knowledge_save"
	KnowledgeRetireTool     = "knowledge_retire"
	KnowledgeCopiesFolder   = "knowledge"
	knowledgeGlobalFolder   = "global"
	knowledgeSlugFallback   = "entry"
	knowledgeSectionMarker  = "===== KNOWLEDGE "
)

const (
	KnowledgeSaveDescription = "Keep a short entry for whoever works here next: anyone on the team, in this task or a later one. " +
		"Give it a title, a level (root, project or global for all projects), optionally one line on when it applies, and the text (Markdown, at most 8,000 characters). " +
		"In a task the project is your task's, and the root defaults to its only root; in a conversation, name the project. " +
		"To change an entry, pass its id. If everyone who clones the repository should know it, change the repository's docs in your task instead."
	KnowledgeRetireDescription = "Take an entry out of what every run starts with, when it is wrong or no longer applies. Say why in one line. The owner can still read it."
)

type KnowledgeLevel string

const (
	KnowledgeGlobal  KnowledgeLevel = "global"
	KnowledgeProject KnowledgeLevel = "project"
	KnowledgeRoot    KnowledgeLevel = "root"
)

func ParseKnowledgeLevel(s string) (KnowledgeLevel, error) {
	switch level := KnowledgeLevel(s); level {
	case KnowledgeGlobal, KnowledgeProject, KnowledgeRoot:
		return level, nil
	}
	return "", invalid("level", "must be root, project or global")
}

func (l KnowledgeLevel) String() string { return string(l) }

func (l KnowledgeLevel) rank() int {
	switch l {
	case KnowledgeRoot:
		return 0
	case KnowledgeProject:
		return 1
	}
	return 2
}

type KnowledgePlace struct {
	Level   KnowledgeLevel
	Project ProjectID
	Root    RootID
}

func NewKnowledgePlace(level KnowledgeLevel, project ProjectID, root RootID) (KnowledgePlace, error) {
	switch level {
	case KnowledgeGlobal:
		if project != "" || root != "" {
			return KnowledgePlace{}, invalid("level", "an entry for all projects names no project and no root")
		}
	case KnowledgeProject:
		if project == "" {
			return KnowledgePlace{}, invalid("project", "an entry for a project names the project")
		}
		if root != "" {
			return KnowledgePlace{}, invalid("root", "an entry for the whole project names no root; use the level root for one root")
		}
	case KnowledgeRoot:
		if project == "" || root == "" {
			return KnowledgePlace{}, invalid("root", "an entry for a root names the project and the root")
		}
	default:
		return KnowledgePlace{}, invalid("level", "must be root, project or global")
	}
	return KnowledgePlace{Level: level, Project: project, Root: root}, nil
}

func (p KnowledgePlace) folder() string {
	switch p.Level {
	case KnowledgeGlobal:
		return recordFolderKnowledge + "/" + knowledgeGlobalFolder
	case KnowledgeProject:
		return recordFolderKnowledge + "/" + p.Project.String()
	}
	return recordFolderKnowledge + "/" + p.Project.String() + "/" + p.Root.String()
}

func (p KnowledgePlace) IDOf(slug string) RecordID { return RecordID(p.folder() + "/" + slug) }

func KnowledgeSlugOf(title string) string { return recordSlug(title, knowledgeSlugFallback) }

func KnowledgePlaceOf(id RecordID) (KnowledgePlace, bool) {
	parts := strings.Split(string(id), "/")
	if len(parts) < 3 || len(parts) > 4 || parts[0] != recordFolderKnowledge {
		return KnowledgePlace{}, false
	}
	if parts[1] == knowledgeGlobalFolder {
		return KnowledgePlace{Level: KnowledgeGlobal}, len(parts) == 3
	}
	project, err := ParseProjectID(parts[1])
	if err != nil {
		return KnowledgePlace{}, false
	}
	if len(parts) == 3 {
		return KnowledgePlace{Level: KnowledgeProject, Project: project}, true
	}
	root, err := ParseRootID(parts[2])
	if err != nil {
		return KnowledgePlace{}, false
	}
	return KnowledgePlace{Level: KnowledgeRoot, Project: project, Root: root}, true
}

func (id RecordID) Slug() string {
	_, slug, _ := strings.CutLast(string(id), "/")
	return slug
}

func parseKnowledgeFront(f *Frontmatter, in RecordInput) error {
	f.When = strings.TrimSpace(unsetOr(in.When))
	if !oneLine(f.When) {
		return invalid("when", "must be one line of text")
	}
	if root := unsetOr(in.Root); root != "" {
		parsed, err := ParseRootID(root)
		if err != nil {
			return err
		}
		f.Root = parsed
	}
	for _, field := range []struct {
		name  string
		value string
		into  *RecordAuthor
	}{{"updated_by", in.UpdatedBy, &f.UpdatedBy}, {"retired_by", in.RetiredBy, &f.RetiredBy}} {
		if value := unsetOr(field.value); value != "" {
			author, err := ParseRecordAuthor(value)
			if err != nil {
				return invalid(field.name, "must be owner or a persona id")
			}
			*field.into = author
		}
	}
	f.RetiredReason = strings.TrimSpace(unsetOr(in.RetiredReason))
	if !oneLine(f.RetiredReason) {
		return invalid("retired_reason", "must be one line of text")
	}
	return nil
}

func oneLine(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, isLineBreakRune) && !strings.ContainsFunc(s, isBidiControl)
}

func checkKnowledgeRules(f Frontmatter) error {
	place, ok := KnowledgePlaceOf(f.ID)
	if !ok {
		return invalid("id", "a knowledge entry lives in knowledge/global, knowledge/<project> or knowledge/<project>/<root>")
	}
	if place.Project != f.Project || place.Root != f.Root {
		return invalid("project", "a knowledge entry names the project and root of its folder")
	}
	if !f.Author.isPersona() && f.Author != RecordAuthorOwner {
		return invalid("author", "a knowledge entry is written by a persona or the owner")
	}
	switch f.Status {
	case RecordAccepted:
		if f.RetiredBy != "" || f.RetiredReason != "" {
			return invalid("retired_by", "only a retired entry names who retired it")
		}
	case RecordRetired:
		if f.RetiredBy == "" {
			return invalid("retired_by", "a retired entry names who retired it")
		}
	default:
		return invalid("status", "a knowledge entry is accepted or retired")
	}
	if f.LedeBy != "" {
		return invalid("lede_by", "only a standup has a lede")
	}
	return nil
}

type KnowledgeText struct {
	Title string
	When  string
	Text  string
}

func ParseKnowledgeText(title, when, text string) (KnowledgeText, error) {
	title, when = strings.TrimSpace(title), strings.TrimSpace(when)
	switch {
	case title == "":
		return KnowledgeText{}, invalid("title", "An entry needs a title.")
	case !oneLine(title):
		return KnowledgeText{}, invalid("title", "The title must be one line, with no control or direction characters.")
	case utf8.RuneCountInString(title) > MaxKnowledgeTitleRunes:
		return KnowledgeText{}, invalid("title", tooLong("title", utf8.RuneCountInString(title), MaxKnowledgeTitleRunes))
	case !oneLine(when):
		return KnowledgeText{}, invalid("when", "The when line must be one line, with no control or direction characters.")
	case utf8.RuneCountInString(when) > MaxKnowledgeWhenRunes:
		return KnowledgeText{}, invalid("when", tooLong("when line", utf8.RuneCountInString(when), MaxKnowledgeWhenRunes))
	}
	text = strings.TrimSpace(lineBreaks.ReplaceAllString(text, "\n"))
	switch {
	case text == "":
		return KnowledgeText{}, invalid("text", "An entry needs a text.")
	case !utf8.ValidString(text) || strings.ContainsRune(text, 0):
		return KnowledgeText{}, invalid("text", "The text holds characters that are not text.")
	case utf8.RuneCountInString(text) > MaxKnowledgeTextRunes:
		return KnowledgeText{}, invalid("text", tooLong("text", utf8.RuneCountInString(text), MaxKnowledgeTextRunes)+" Say less, or keep it as two entries.")
	}
	return KnowledgeText{Title: title, When: when, Text: text}, nil
}

func ParseKnowledgeReason(reason string, required bool) (string, error) {
	reason = strings.TrimSpace(reason)
	switch {
	case reason == "" && required:
		return "", invalid("reason", "Say in one line why the entry is retired.")
	case !oneLine(reason):
		return "", invalid("reason", "The reason must be one line, with no control or direction characters.")
	case utf8.RuneCountInString(reason) > MaxKnowledgeReasonRunes:
		return "", invalid("reason", tooLong("reason", utf8.RuneCountInString(reason), MaxKnowledgeReasonRunes))
	}
	return reason, nil
}

func tooLong(what string, count, limit int) string {
	return fmt.Sprintf("The %s is %s characters; it may have at most %s.", what, Thousands(count), Thousands(limit))
}

func Thousands(n int) string {
	digits := strconv.Itoa(n)
	if n < 0 || len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	head := len(digits) % 3
	if head > 0 {
		b.WriteString(digits[:head])
	}
	for i := head; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

type KnowledgeBy struct {
	Author RecordAuthor
	Run    RunID
	Item   string
}

func NewKnowledgeEntry(place KnowledgePlace, text KnowledgeText, by KnowledgeBy, at time.Time) (Record, error) {
	stamp := at.UTC().Format(time.RFC3339)
	return ParseRecord(RecordInput{
		ID: place.IDOf(KnowledgeSlugOf(text.Title)).String(), Type: string(RecordKnowledge), Title: text.Title, When: text.When, Body: text.Text,
		Status: string(RecordAccepted), Author: by.Author.String(), UpdatedBy: by.Author.String(), Item: by.Item, Run: by.Run.String(),
		Project: place.Project.String(), Root: place.Root.String(), Created: stamp, Updated: stamp,
	})
}

func (r Record) knowledgeInput() (RecordInput, error) {
	f := r.front
	if f.Type != RecordKnowledge {
		return RecordInput{}, invalid("id", "is not a knowledge entry")
	}
	return RecordInput{
		ID: f.ID.String(), Type: string(f.Type), Title: f.Title, When: f.When, Body: r.body, Status: string(f.Status), Author: f.Author.String(),
		UpdatedBy: f.UpdatedBy.String(), RetiredBy: f.RetiredBy.String(), RetiredReason: f.RetiredReason, Item: f.Item, Run: f.Run.String(),
		Project: f.Project.String(), Root: f.Root.String(), Created: f.Created.UTC().Format(time.RFC3339), Updated: f.Updated.UTC().Format(time.RFC3339),
	}, nil
}

func (r Record) KnowledgeChanged(place KnowledgePlace, text KnowledgeText, by KnowledgeBy, at time.Time) (Record, error) {
	in, err := r.knowledgeInput()
	if err != nil {
		return Record{}, err
	}
	in.ID, in.Project, in.Root = place.IDOf(r.front.ID.Slug()).String(), place.Project.String(), place.Root.String()
	in.Title, in.When, in.Body = text.Title, text.When, text.Text
	in.Status, in.RetiredBy, in.RetiredReason = string(RecordAccepted), "", ""
	in.UpdatedBy, in.Item, in.Run, in.Updated = by.Author.String(), by.Item, by.Run.String(), at.UTC().Format(time.RFC3339)
	return ParseRecord(in)
}

func (r Record) KnowledgeRetired(by RecordAuthor, reason string, at time.Time) (Record, error) {
	in, err := r.knowledgeInput()
	if err != nil {
		return Record{}, err
	}
	in.Status, in.RetiredBy, in.RetiredReason = string(RecordRetired), by.String(), reason
	in.UpdatedBy, in.Updated = by.String(), at.UTC().Format(time.RFC3339)
	return ParseRecord(in)
}

func (r Record) KnowledgeRestored(by RecordAuthor, at time.Time) (Record, error) {
	in, err := r.knowledgeInput()
	if err != nil {
		return Record{}, err
	}
	in.Status, in.RetiredBy, in.RetiredReason = string(RecordAccepted), "", ""
	in.UpdatedBy, in.Updated = by.String(), at.UTC().Format(time.RFC3339)
	return ParseRecord(in)
}

func KnowledgeStale(updated, now time.Time) bool { return now.Sub(updated) >= KnowledgeStaleAfter }

type KnowledgeOffered struct {
	ID       RecordID
	Place    KnowledgePlace
	Title    string
	When     string
	Text     string
	By       string
	Updated  time.Time
	File     string
	Research bool
}

type KnowledgeElsewhere struct {
	Name   string
	Count  int
	Folder string
}

type KnowledgeOffer struct {
	Run       RunID
	Project   string
	Folder    string
	Zone      *time.Location
	Entries   []KnowledgeOffered
	Elsewhere []KnowledgeElsewhere
}

func KnowledgeSection(o KnowledgeOffer) string {
	entries := slices.Clone(o.Entries)
	slices.SortStableFunc(entries, func(a, b KnowledgeOffered) int {
		return cmp.Or(cmp.Compare(a.Place.Level.rank(), b.Place.Level.rank()), b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID))
	})
	save, retire := GatewayToolPrefix+KnowledgeSaveTool, GatewayToolPrefix+KnowledgeRetireTool
	var b strings.Builder
	b.WriteString(knowledgeSectionMarker + o.Run.String() + " BEGIN =====\n")
	conversation := o.Project == ""
	switch {
	case len(entries) == 0 && len(o.Elsewhere) == 0 && conversation:
		b.WriteString("No knowledge is kept yet. To keep something for whoever works on a project next, use " + save + ".\n")
	case len(entries) == 0 && !conversation:
		b.WriteString("No knowledge is kept for " + o.Project + " yet. To keep something for whoever works here next, use " + save + ".\n")
	default:
		writeKnowledgeHead(&b, o, entries, save, retire)
		writeKnowledgeEntries(&b, o, entries)
	}
	b.WriteString(knowledgeSectionMarker + o.Run.String() + " END =====")
	return b.String()
}

func writeKnowledgeHead(b *strings.Builder, o KnowledgeOffer, entries []KnowledgeOffered, save, retire string) {
	if o.Project == "" {
		b.WriteString("Knowledge the team kept for all projects: " + entriesWord(len(entries)) + ".\n")
		if len(o.Elsewhere) > 0 {
			b.WriteString("Each project's entries are files in its folder:\n")
			for _, p := range o.Elsewhere {
				b.WriteString("- " + p.Name + ": " + entriesWord(p.Count) + " in " + p.Folder + "\n")
			}
		}
		b.WriteString("They come from whoever worked there before. The owner's words win over them, and an entry for a root wins over one for its whole project.\n")
	} else {
		b.WriteString("Knowledge the team kept for " + o.Project + ": " + entriesWord(len(entries)) + " (" + knowledgeCounts(entries) + ").\n")
		b.WriteString("They come from whoever worked here before. Your task's contract wins over them, and an entry for a root wins over one for the whole project.\n")
	}
	b.WriteString("An entry can be out of date: if one is wrong, change it with " + save + " or retire it with " + retire + ". To keep something for whoever works here next, use " + save + ".\n")
	b.WriteString("Every entry is also a file in " + o.Folder + "; search them with Grep.\n")
}

func writeKnowledgeEntries(b *strings.Builder, o KnowledgeOffer, entries []KnowledgeOffered) {
	whole, lines := KnowledgeWholeBudget, KnowledgeLineBudget
	var listed []string
	more := 0
	for _, e := range entries {
		if block := knowledgeBlock(e, o.Zone); !e.Research && utf8.RuneCountInString(block) <= whole {
			whole -= utf8.RuneCountInString(block)
			b.WriteString("\n" + block)
			continue
		}
		if line := knowledgeLine(e, o.Zone); utf8.RuneCountInString(line) <= lines {
			lines -= utf8.RuneCountInString(line)
			listed = append(listed, line)
			continue
		}
		more++
	}
	if len(listed) > 0 || more > 0 {
		b.WriteString("\nAlso kept (the text is in the file):\n")
		for _, line := range listed {
			b.WriteString(line)
		}
		if more > 0 {
			b.WriteString("and " + strconv.Itoa(more) + " more in the folder.\n")
		}
	}
}

func knowledgeBlock(e KnowledgeOffered, zone *time.Location) string {
	var b strings.Builder
	b.WriteString("## " + e.Title + "\n" + levelName(e.Place) + ".")
	if e.When != "" {
		b.WriteString(" When: " + e.When + ".")
	}
	b.WriteString(" " + e.By + ", " + knowledgeDate(e.Updated, zone) + ". Id " + e.ID.String() + "\n" + e.Text + "\n")
	return b.String()
}

func KnowledgeCopyText(e KnowledgeOffered, zone *time.Location) string {
	return knowledgeBlock(e, zone)
}

func knowledgeLine(e KnowledgeOffered, zone *time.Location) string {
	return "- " + e.Title + " (" + strings.ToLower(levelName(e.Place)[:1]) + levelName(e.Place)[1:] + ", " + e.By + ", " + knowledgeDate(e.Updated, zone) + "): " + e.File + "\n"
}

func levelName(p KnowledgePlace) string {
	switch p.Level {
	case KnowledgeRoot:
		return "Root " + p.Root.String()
	case KnowledgeProject:
		return "Whole project"
	}
	return "All projects"
}

func knowledgeDate(t time.Time, zone *time.Location) string {
	return t.In(zoneOrUTC(zone)).Format("2 January 2006")
}

func entriesWord(n int) string {
	if n == 1 {
		return "1 entry"
	}
	return strconv.Itoa(n) + " entries"
}

func knowledgeCounts(entries []KnowledgeOffered) string {
	roots := map[RootID]int{}
	var project, global int
	for _, e := range entries {
		switch e.Place.Level {
		case KnowledgeRoot:
			roots[e.Place.Root]++
		case KnowledgeProject:
			project++
		default:
			global++
		}
	}
	var parts []string
	for _, root := range slices.Sorted(maps.Keys(roots)) {
		parts = append(parts, strconv.Itoa(roots[root])+" for the root "+root.String())
	}
	if project > 0 {
		parts = append(parts, strconv.Itoa(project)+" for the whole project")
	}
	if global > 0 {
		parts = append(parts, strconv.Itoa(global)+" for all projects")
	}
	return strings.Join(parts, ", ")
}
