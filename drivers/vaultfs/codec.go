package vaultfs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var errNoFrontMatter = errors.New("the file has no front matter between two --- lines")

func encode(r domain.Record) []byte {
	f := r.Front()
	var b strings.Builder
	b.WriteString("---\n")
	field := func(key, value string) {
		b.WriteString(key + ": " + strconv.Quote(value) + "\n")
	}
	field("id", f.ID.String())
	field("type", string(f.Type))
	field("title", f.Title)
	if f.When != "" {
		field("when", f.When)
	}
	field("status", string(f.Status))
	field("author", f.Author.String())
	if f.UpdatedBy != "" {
		field("updated_by", f.UpdatedBy.String())
	}
	if f.RetiredBy != "" {
		field("retired_by", f.RetiredBy.String())
	}
	if f.RetiredReason != "" {
		field("retired_reason", f.RetiredReason)
	}
	if f.DecidedBy != "" {
		field("decided_by", f.DecidedBy.String())
	}
	if f.LedeBy != "" {
		field("lede_by", f.LedeBy.String())
	}
	if f.Untrusted {
		field("untrusted", "true")
	}
	field("item", unsetIfEmpty(f.Item))
	if f.Project != "" {
		field("project", f.Project.String())
	}
	if f.Root != "" {
		field("root", f.Root.String())
	}
	field("run", unsetIfEmpty(f.Run.String()))
	if !f.Since.IsZero() {
		field("since", f.Since.UTC().Format(time.RFC3339))
	}
	field("created", f.Created.UTC().Format(time.RFC3339))
	field("updated", f.Updated.UTC().Format(time.RFC3339))
	b.WriteString("---\n\n" + r.Body() + "\n")
	return []byte(b.String())
}

func unsetIfEmpty(s string) string {
	if s == "" {
		return domain.RecordUnset
	}
	return s
}

func decode(pathID domain.RecordID, data []byte) (domain.Record, bool, error) {
	header, body, err := splitFrontMatter(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if err != nil {
		return domain.Record{}, false, err
	}
	keys := scalars(header)
	in := domain.RecordInput{
		ID: keyOr(keys, "id", pathID.String()), Type: keys["type"], Title: keys["title"], Status: keys["status"], Author: keys["author"],
		DecidedBy: keys["decided_by"], LedeBy: keys["lede_by"], Untrusted: keys["untrusted"], Item: keys["item"], Run: keys["run"], Project: keys["project"], Since: keys["since"],
		Created: keys["created"], Updated: keys["updated"], Body: body,
		When: keys["when"], Root: keys["root"], UpdatedBy: keys["updated_by"], RetiredBy: keys["retired_by"], RetiredReason: keys["retired_reason"],
	}
	_, current := keys["type"]
	if !current {
		in.Type, in.Status, in.Author = string(domain.RecordNote), string(domain.RecordAccepted), keys["persona"]
		in.Created, in.Updated = keys["saved_at"], keys["saved_at"]
	}
	record, err := domain.ParseRecord(in)
	return record, !current, err
}

func keyOr(keys map[string]string, key, fallback string) string {
	if value, ok := keys[key]; ok {
		return value
	}
	return fallback
}

func splitFrontMatter(text string) (header, body string, err error) {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", "", errNoFrontMatter
	}
	var head strings.Builder
	for {
		line, after, more := strings.Cut(rest, "\n")
		if line == "---" {
			return head.String(), after, nil
		}
		if !more {
			return "", "", errNoFrontMatter
		}
		head.WriteString(line + "\n")
		rest = after
	}
}

func scalars(header string) map[string]string {
	keys := map[string]string{}
	for line := range strings.SplitSeq(header, "\n") {
		if line == "" || strings.ContainsAny(line[:1], " \t#-") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			continue
		}
		if scalar, ok := unquote(value); ok {
			keys[strings.TrimSpace(key)] = scalar
		}
	}
	return keys
}

func unquote(value string) (string, bool) {
	switch value[0] {
	case '"':
		unquoted, err := strconv.Unquote(value)
		return unquoted, err == nil
	case '\'':
		inner, ok := strings.CutSuffix(value[1:], "'")
		return strings.ReplaceAll(inner, "''", "'"), ok
	case '[', '{', '|', '>':
		return "", false
	}
	return value, true
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func rewrite(data []byte, title, body string, updated time.Time) ([]byte, error) {
	text := string(data)
	lineEnd := "\n"
	if strings.HasPrefix(text, "---\r\n") {
		lineEnd = "\r\n"
	}
	rest, ok := strings.CutPrefix(text, "---"+lineEnd)
	if !ok {
		return nil, errNoFrontMatter
	}
	replaced := map[string]string{"title": strconv.Quote(title), "updated": strconv.Quote(updated.UTC().Format(time.RFC3339))}
	var out strings.Builder
	out.WriteString("---" + lineEnd)
	skipping := false
	for {
		line, after, more := strings.Cut(rest, "\n")
		line, rest = strings.TrimSuffix(line, "\r"), after
		if line == "---" {
			out.WriteString("---" + lineEnd + lineEnd + strings.ReplaceAll(body, "\n", lineEnd) + lineEnd)
			return []byte(out.String()), nil
		}
		if !more {
			return nil, errNoFrontMatter
		}
		indented := line != "" && strings.ContainsAny(line[:1], " \t")
		if skipping && indented {
			continue
		}
		skipping = false
		if key, _, isKey := strings.Cut(line, ":"); isKey && !indented && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "-") {
			if value, known := replaced[strings.TrimSpace(key)]; known {
				out.WriteString(strings.TrimSpace(key) + ": " + value + lineEnd)
				skipping = true
				continue
			}
		}
		out.WriteString(line + lineEnd)
	}
}
