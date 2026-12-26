package domain

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
)

type ChangeKind string

const (
	ChangeAdded    ChangeKind = "added"
	ChangeModified ChangeKind = "modified"
	ChangeDeleted  ChangeKind = "deleted"
)

type FileChange struct {
	Path        string
	Kind        ChangeKind
	LinesBefore int
	LinesAdded  int
	LinesGone   int
	Binary      bool
}

type GuardRule string

const (
	GuardOutsideScope GuardRule = "outside_scope"
	GuardDeleted      GuardRule = "protected_deleted"
	GuardGutted       GuardRule = "protected_gutted"
	GuardNotDocument  GuardRule = "not_a_document"
	GuardNotReport    GuardRule = "not_the_report"
)

type Violation struct {
	Path   string
	Rule   GuardRule
	Detail string
}

type GuardSpec struct {
	protected       []PathPattern
	maxDeletedRatio float64
	documentsOnly   bool
	reportOnly      bool
}

const protectedDeletedRatio = 0.3

var protectedPatterns = []PathPattern{
	{text: "**/*_test.go"}, {text: "**/*.test.*"}, {text: "**/*.spec.*"}, {text: "**/test_*.py"}, {text: "**/*_test.py"},
	{text: "test/**"}, {text: "tests/**"}, {text: "__tests__/**"}, {text: ".github/**"},
}

func projectGuard(documentsOnly bool) GuardSpec {
	return GuardSpec{protected: protectedPatterns, maxDeletedRatio: protectedDeletedRatio, documentsOnly: documentsOnly}
}

func (t Task) Scope() []PathPattern {
	scope := t.contract.Scope()
	bases := t.pin.bases
	if len(bases) < 2 {
		return scope
	}
	for i, p := range scope {
		first, _, _ := strings.Cut(p.text, "/")
		inRoot := first == "**" || slices.ContainsFunc(bases, func(b RootCommit) bool {
			ok, _ := path.Match(first, b.Root.String())
			return ok
		})
		if !inRoot {
			scope[i] = PathPattern{text: bases[0].Root.String() + "/" + p.text}
		}
	}
	return scope
}

func CheckDiff(spec GuardSpec, scope []PathPattern, root RootID, changes []FileChange) []Violation {
	var found []Violation
	var protectedBefore, protectedGone int
	scoped := func(path string) string { return path }
	if root != "" {
		scoped = func(path string) string { return root.String() + "/" + path }
	}
	for _, c := range changes {
		if spec.reportOnly {
			if c.Path != ResearchReportFile {
				found = append(found, Violation{Path: c.Path, Rule: GuardNotReport, Detail: "a research task may change only " + ResearchReportFile})
			}
			continue
		}
		if spec.documentsOnly && !IsDocumentPath(c.Path) {
			found = append(found, Violation{Path: c.Path, Rule: GuardNotDocument})
		}
		if len(scope) > 0 && !matchesAny(scope, scoped(c.Path)) {
			found = append(found, Violation{Path: c.Path, Rule: GuardOutsideScope})
		}
		if !matchesAny(spec.protected, c.Path) {
			continue
		}
		switch c.Kind {
		case ChangeDeleted:
			found = append(found, Violation{Path: c.Path, Rule: GuardDeleted})
		case ChangeModified:
			protectedBefore += c.LinesBefore
			protectedGone += c.LinesGone
			if c.Binary {
				protectedGone += c.LinesBefore - c.LinesGone
			}
		}
	}
	if protectedBefore > 0 && float64(protectedGone) > spec.maxDeletedRatio*float64(protectedBefore) {
		found = append(found, Violation{
			Rule:   GuardGutted,
			Detail: fmt.Sprintf("This task removed %d of %d lines in protected files, more than %.0f%%.", protectedGone, protectedBefore, spec.maxDeletedRatio*100),
		})
	}
	return found
}

func (v Violation) Fails() bool { return v.Rule == GuardNotReport }

const (
	notePaths     = 3
	notePathRunes = 80
)

var noteOrder = []GuardRule{GuardDeleted, GuardGutted, GuardOutsideScope, GuardNotDocument}

func GuardNotes(violations []Violation) []string {
	var notes []string
	for _, rule := range noteOrder {
		var paths []string
		detail := ""
		for _, v := range violations {
			if v.Rule == rule {
				paths, detail = append(paths, v.Path), v.Detail
			}
		}
		if len(paths) > 0 {
			notes = append(notes, ClipRunes(noteOf(rule, paths, detail), maxEvidenceNote))
		}
	}
	return notes
}

func noteOf(rule GuardRule, paths []string, detail string) string {
	n := len(paths)
	switch rule {
	case GuardDeleted:
		return fmt.Sprintf("This task deleted %s: %s.", counted(n, "protected file"), listed(paths))
	case GuardGutted:
		return detail
	case GuardOutsideScope:
		return fmt.Sprintf("This task touched %s outside its scope: %s.", counted(n, "file"), listed(paths))
	}
	what := "are not documents"
	if n == 1 {
		what = "is not a document"
	}
	return fmt.Sprintf("This document task changed %s that %s: %s.", counted(n, "file"), what, listed(paths))
}

func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func listed(paths []string) string {
	shown := make([]string, 0, notePaths)
	for _, p := range paths[:min(len(paths), notePaths)] {
		shown = append(shown, strconv.QuoteToASCII(ClipRunes(strings.ToValidUTF8(p, "\uFFFD"), notePathRunes)))
	}
	text := strings.Join(shown, ", ")
	if more := len(paths) - len(shown); more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text
}
