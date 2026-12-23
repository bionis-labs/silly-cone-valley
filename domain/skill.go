package domain

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	SkillFileName       = "SKILL.md"
	MaxSkillBytes       = 256 << 20
	MaxSkillFiles       = 10000
	MaxSkillFileBytes   = 256 << 10
	MaxSkillDescription = 1536
	maxSkillIDLength    = 64
	maxSkillPathBytes   = 255
	maxSkillPathDepth   = 8
)

var skillScriptExtensions = []string{".sh", ".bash", ".zsh", ".py", ".js", ".mjs", ".ts", ".rb", ".go", ".sql", ".pl", ".ps1", ".r"}

type SkillID string

func ParseSkillID(s string) (SkillID, error) {
	if s == "" || len(s) > maxSkillIDLength {
		return "", invalid("name", fmt.Sprintf("must be 1 to %d characters", maxSkillIDLength))
	}
	for part := range strings.SplitSeq(s, "-") {
		if part == "" || strings.ContainsFunc(part, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
			return "", invalid("name", "must be lower-case letters and digits in words joined by single hyphens, like small-changes")
		}
	}
	return SkillID(s), nil
}

func (id SkillID) String() string { return string(id) }

type SkillSource string

const (
	SkillShipped   SkillSource = "shipped"
	SkillInstalled SkillSource = "installed"
)

type SkillOrigin struct {
	Kind   string
	Detail string
	At     time.Time
	Source string
	Path   string
	Commit string
	Ref    string
	Reader int
}

const SkillReaderGeneration = 3

const byteOrderMark = '\uFEFF'

const (
	OriginFolder    = "folder"
	OriginText      = "text"
	OriginAddress   = "address"
	OriginCatalogue = "catalogue"
	OriginGithub    = "github"
	OriginGlobal    = "global"
	OriginShipped   = "shipped"
)

type SkillFileData struct {
	Path string
	Data []byte
}

type SkillFile struct {
	Path    string
	Size    int
	Script  bool
	Unshown string
}

type Skill struct {
	id          SkillID
	description string
	hash        string
	files       []SkillFile
	size        int
	ignored     []string
}

func (s Skill) ID() SkillID { return s.id }

func (s Skill) Description() string { return s.description }

func (s Skill) Hash() string { return s.hash }

func (s Skill) Files() []SkillFile { return slices.Clone(s.files) }

func (s Skill) Size() int { return s.size }

func (s Skill) Ignored() []string { return slices.Clone(s.ignored) }

func (s Skill) Ref() OfferedSkill { return OfferedSkill{ID: s.id, Hash: s.hash} }

type SkillSkip struct {
	Path   string
	Reason string
}

type SkillPackage struct {
	Skill
	contents []SkillFileData
	skipped  []SkillSkip
}

func (p SkillPackage) Skipped() []SkillSkip { return slices.Clone(p.skipped) }

func (p SkillPackage) Contents() []SkillFileData {
	out := make([]SkillFileData, len(p.contents))
	for i, f := range p.contents {
		out[i] = SkillFileData{Path: f.Path, Data: slices.Clone(f.Data)}
	}
	return out
}

func ParseSkillIn(folder string, files []SkillFileData) (SkillPackage, error) {
	if len(files) == 0 {
		return SkillPackage{}, invalid("files", "a skill is a folder with a "+SkillFileName+" in it")
	}
	if len(files) > MaxSkillFiles {
		return SkillPackage{}, invalid("files", fmt.Sprintf("a skill has at most %d files and this one has %d", MaxSkillFiles, len(files)))
	}
	sorted := make([]SkillFileData, len(files))
	copy(sorted, files)
	slices.SortFunc(sorted, func(a, b SkillFileData) int { return strings.Compare(a.Path, b.Path) })
	total := 0
	var kept []SkillFileData
	var skipped []SkillSkip
	names := skillNames{files: map[string]string{}, folders: map[string]bool{}}
	for _, f := range sorted {
		reason := skillFileProblem(f)
		if reason == "" && f.Path == SkillFileName {
			reason = skillUnshown(f.Data)
		}
		if reason != "" {
			if f.Path == SkillFileName {
				return SkillPackage{}, invalid("files", fmt.Sprintf("%q %s", f.Path, reason))
			}
			skipped = append(skipped, SkillSkip{Path: f.Path, Reason: reason})
			continue
		}
		total += len(f.Data)
		if err := names.add(f.Path); err != nil {
			return SkillPackage{}, err
		}
		kept = append(kept, f)
	}
	if total > MaxSkillBytes {
		return SkillPackage{}, invalid("files", fmt.Sprintf("a skill is at most %d KB in all and this one is %d KB", MaxSkillBytes>>10, (total+1023)>>10))
	}
	i := slices.IndexFunc(kept, func(f SkillFileData) bool { return f.Path == SkillFileName })
	if i < 0 {
		return SkillPackage{}, invalid("files", "there is no "+SkillFileName+" at the top of the skill")
	}
	meta, err := parseFrontMatter(strings.TrimPrefix(string(kept[i].Data), "\uFEFF"))
	if err != nil {
		return SkillPackage{}, err
	}
	id, err := skillIDOf(cmp.Or(meta.values["name"], folder))
	if err != nil {
		return SkillPackage{}, err
	}
	description := OneLine(cmp.Or(meta.values["description"], firstLine(meta.body)))
	if description == "" {
		return SkillPackage{}, invalid("description", "the front matter needs a description of when to use the skill, or the text a first line that says it")
	}
	listed := make([]SkillFile, 0, len(kept))
	size := 0
	owned := make([]SkillFileData, len(kept))
	for i, f := range kept {
		listed = append(listed, SkillFile{Path: f.Path, Size: len(f.Data), Script: slices.Contains(skillScriptExtensions, strings.ToLower(path.Ext(f.Path))), Unshown: skillUnshown(f.Data)})
		size += len(f.Data)
		owned[i] = SkillFileData{Path: f.Path, Data: slices.Clone(f.Data)}
	}
	skill := Skill{id: id, description: ClipAtWord(description, MaxSkillDescription), hash: skillHash(kept), files: listed, size: size, ignored: meta.ignored}
	return SkillPackage{Skill: skill, contents: owned, skipped: skipped}, nil
}

func skillIDOf(name string) (SkillID, error) {
	if id, err := ParseSkillID(name); err == nil {
		return id, nil
	}
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			gap = false
		default:
			gap = true
		}
	}
	slug := strings.TrimRight(b.String()[:min(b.Len(), maxSkillIDLength)], "-")
	if slug == "" {
		return "", invalid("name", "the skill needs a name, or a folder name, with at least one English letter or digit")
	}
	return SkillID(slug), nil
}

func firstLine(body string) string {
	for line := range strings.SplitSeq(body, "\n") {
		if text := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#")); text != "" {
			return text
		}
	}
	return ""
}

func skillHash(sorted []SkillFileData) string {
	sum := sha256.New()
	for _, f := range sorted {
		fmt.Fprintf(sum, "%s\x00%d\x00", f.Path, len(f.Data))
		sum.Write(f.Data)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func skillFileProblem(f SkillFileData) string {
	if reason := skillPathProblem(f.Path); reason != "" {
		return reason
	}
	if len(f.Data) > MaxSkillBytes {
		return fmt.Sprintf("is over %d MB, the most a whole skill has", MaxSkillBytes>>20)
	}
	if skillUnshown(f.Data) != "" {
		return ""
	}
	return skillHiddenTextProblem(f.Data)
}

func skillUnshown(data []byte) string {
	switch {
	case len(data) > MaxSkillFileBytes:
		return fmt.Sprintf("is over %d KB, the most the review shows of a file", MaxSkillFileBytes>>10)
	case !utf8.Valid(data):
		return "is not text (it is not valid UTF-8)"
	case bytes.ContainsFunc(data, func(r rune) bool { return r != '\n' && r != '\r' && r != '\t' && (r == 0 || unicode.IsControl(r)) }):
		return "holds a control character, so it is not plain text"
	}
	return ""
}

func skillPathProblem(p string) string {
	switch {
	case p == "":
		return "has no name"
	case len(p) > maxSkillPathBytes:
		return fmt.Sprintf("has a name longer than %d characters", maxSkillPathBytes)
	case strings.HasPrefix(p, "/"), strings.Contains(p, "\\"):
		return "is not a relative path inside the skill"
	}
	segments := strings.Split(p, "/")
	if len(segments) > maxSkillPathDepth {
		return fmt.Sprintf("is more than %d folders deep", maxSkillPathDepth-1)
	}
	for _, segment := range segments {
		switch {
		case segment == "" || segment == "." || segment == "..":
			return "has an empty, . or .. part, so it could leave the skill"
		case strings.HasPrefix(segment, "."):
			return "is hidden (a name that starts with a dot)"
		case strings.ContainsFunc(segment, func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("-_. ", r)
		}):
			return "has a character other than the English letters, digits, space, hyphen, underscore and dot in its name"
		case strings.HasPrefix(segment, "-"):
			return "starts with a hyphen, which a command could read as an option"
		case segment != strings.TrimSpace(segment):
			return "starts or ends with a space"
		}
	}
	return ""
}

func skillHiddenTextProblem(data []byte) string {
	runes := []rune(strings.TrimPrefix(string(data), "\uFEFF"))
	for i, r := range runes {
		if hiddenSkillCharacter(r) && !emojiJoint(runes, i) && !loneMark(runes, i) {
			return fmt.Sprintf("holds an invisible character (U+%04X) that would hide text from your review", r)
		}
	}
	return ""
}

func loneMark(runes []rune, i int) bool {
	hidden := func(at int) bool { return at >= 0 && at < len(runes) && hiddenSkillCharacter(runes[at]) }
	lone := runes[i] == byteOrderMark || runes[i] == emojiSelector || runes[i] == emojiJoiner
	return lone && !hidden(i-1) && !hidden(i+1)
}

func hiddenSkillCharacter(r rune) bool {
	return isBidiControl(r) || isInvisibleFormat(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Cs)
}

type skillNames struct {
	files   map[string]string
	folders map[string]bool
}

func (n skillNames) add(p string) error {
	folded := strings.ToLower(p)
	if other, ok := n.files[folded]; ok {
		return invalid("files", fmt.Sprintf("%q and %q differ only by letter case", other, p))
	}
	if n.folders[folded] {
		return invalid("files", fmt.Sprintf("%q is both a file and a folder", p))
	}
	for i, c := range folded {
		if c != '/' {
			continue
		}
		if other, ok := n.files[folded[:i]]; ok {
			return invalid("files", fmt.Sprintf("%q is both a file and a folder", other))
		}
		n.folders[folded[:i]] = true
	}
	n.files[folded] = p
	return nil
}

type frontMatter struct {
	values  map[string]string
	ignored []string
	body    string
}

func parseFrontMatter(text string) (frontMatter, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	meta := frontMatter{values: map[string]string{}}
	if lines[0] != "---" {
		meta.body = strings.Join(lines, "\n")
		return meta, nil
	}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " \t")
		switch {
		case line == "---":
			slices.Sort(meta.ignored)
			meta.body = strings.Join(lines[i+1:], "\n")
			return meta, nil
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case i > 1 && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "- ")):
			continue
		}
		key, value, found := strings.Cut(line, ":")
		if !found || key == "" || key != strings.TrimSpace(key) || !plainKey(key) {
			return frontMatter{}, invalid("front matter", fmt.Sprintf("line %d is not a key and a value like name: small-changes", i+1))
		}
		if _, dup := meta.values[key]; dup {
			return frontMatter{}, invalid("front matter", fmt.Sprintf("%s is given twice", key))
		}
		value = strings.TrimSpace(value)
		if slices.Contains([]string{">", ">-", ">+", "|", "|-", "|+"}, value) {
			var block []string
			for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "\t") || strings.TrimSpace(lines[i+1]) == "") {
				i++
				block = append(block, strings.TrimSpace(lines[i]))
			}
			value = strings.Join(block, " ")
		} else {
			value = unquote(value)
		}
		meta.values[key] = value
		if key != "name" && key != "description" {
			meta.ignored = append(meta.ignored, key)
		}
	}
	return frontMatter{}, invalid("front matter", "the closing line of three hyphens is missing")
}

func plainKey(key string) bool {
	return !strings.ContainsFunc(key, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_'
	})
}

func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

type OfferedSkill struct {
	ID   SkillID
	Hash string
}

type SkillOffer struct {
	Section string
	Refs    []OfferedSkill
	Hidden  []string
}

func WithOfferedSkills(events []Event, refs []OfferedSkill) []Event {
	if len(refs) == 0 {
		return events
	}
	out := slices.Clone(events)
	for i, e := range out {
		if started, ok := e.(RunStarted); ok {
			started.Skills = slices.Clone(refs)
			out[i] = started
		}
	}
	return out
}

const RunSkillsFolderName = ".claude/skills"
