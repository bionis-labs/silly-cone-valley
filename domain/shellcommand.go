package domain

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const maxShellDepth = 6

type ShellFindings struct {
	Publishes bool
	Unparsed  bool
}

var (
	assignment    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	shellNames    = []string{"sh", "bash", "zsh", "dash", "ksh", "fish"}
	reservedWords = []string{"{", "}", "!", "if", "then", "else", "elif", "fi", "while", "until", "do", "done"}
	passThrough   = map[string][]string{
		"env": {"-u", "-C", "-S"}, "command": nil, "builtin": nil, "exec": nil, "nohup": nil, "time": nil, "setsid": nil,
		"nice": {"-n"}, "ionice": {"-c", "-n"}, "stdbuf": {"-i", "-o", "-e"}, "timeout": {"-s", "-k"}, "xargs": {"-I", "-n", "-P", "-L", "-s", "-E", "-d", "-a"},
	}
	publishers = map[string][]string{
		"npm": {"publish"}, "pnpm": {"publish"}, "yarn": {"publish"}, "cargo": {"publish"}, "docker": {"push"},
		"twine": {"upload"}, "gem": {"push"}, "helm": {"push"},
	}
)

func ClassifyShell(command string) ShellFindings {
	var f ShellFindings
	scanShell(command, 0, &f)
	return f
}

type shellSegment struct {
	words []string
	subs  []string
}

func scanShell(text string, depth int, f *ShellFindings) {
	if depth > maxShellDepth {
		f.Unparsed = true
		return
	}
	segments, ok := lexShell(text)
	if !ok {
		f.Unparsed = true
	}
	for _, seg := range segments {
		for _, sub := range seg.subs {
			scanShell(sub, depth+1, f)
		}
		inspectSegment(seg, depth, f)
	}
}

func lexShell(text string) ([]shellSegment, bool) {
	l := &shellLexer{runes: []rune(text), ok: true}
	for l.i < len(l.runes) {
		l.step()
	}
	l.endCommand()
	return l.segments, l.ok
}

type shellLexer struct {
	runes    []rune
	i        int
	word     strings.Builder
	inWord   bool
	cur      shellSegment
	segments []shellSegment
	ok       bool
}

func (l *shellLexer) endWord() {
	if l.inWord {
		l.cur.words = append(l.cur.words, l.word.String())
		l.word.Reset()
		l.inWord = false
	}
}

func (l *shellLexer) endCommand() {
	l.endWord()
	if len(l.cur.words) > 0 || len(l.cur.subs) > 0 {
		l.segments = append(l.segments, l.cur)
	}
	l.cur = shellSegment{}
}

func (l *shellLexer) peek(offset int) rune {
	if l.i+offset < len(l.runes) {
		return l.runes[l.i+offset]
	}
	return 0
}

func (l *shellLexer) step() {
	r := l.runes[l.i]
	switch {
	case r == '\'':
		l.singleQuoted()
	case r == '"':
		l.doubleQuoted()
	case r == '\\':
		l.escape()
	case r == '`':
		l.substitute(l.backtick())
	case (r == '$' || r == '<' || r == '>') && l.peek(1) == '(':
		l.i += 2
		l.substitute(l.paren())
	case r == '#' && !l.inWord:
		l.comment()
	case r == '|' && l.peek(1) == '|', r == '&' && l.peek(1) == '&':
		l.i += 2
		l.endCommand()
	case r == ';', r == '\n', r == '&', r == '(', r == ')', r == '|':
		l.i++
		l.endCommand()
	case r == ' ' || r == '\t' || r == '\r':
		l.i++
		l.endWord()
	default:
		l.add(r)
		l.i++
	}
}

func (l *shellLexer) add(r rune) {
	l.word.WriteRune(r)
	l.inWord = true
}

func (l *shellLexer) comment() {
	for l.i < len(l.runes) && l.runes[l.i] != '\n' {
		l.i++
	}
}

func (l *shellLexer) escape() {
	l.i++
	if l.i < len(l.runes) {
		l.add(l.runes[l.i])
		l.i++
	}
}

func (l *shellLexer) singleQuoted() {
	l.inWord = true
	for l.i++; l.i < len(l.runes); l.i++ {
		if l.runes[l.i] == '\'' {
			l.i++
			return
		}
		l.word.WriteRune(l.runes[l.i])
	}
	l.ok = false
}

func (l *shellLexer) doubleQuoted() {
	l.inWord = true
	for l.i++; l.i < len(l.runes); {
		r := l.runes[l.i]
		switch {
		case r == '"':
			l.i++
			return
		case r == '\\' && l.i+1 < len(l.runes):
			l.word.WriteRune(l.runes[l.i+1])
			l.i += 2
		case r == '$' && l.peek(1) == '(':
			l.i += 2
			l.substitute(l.paren())
		case r == '`':
			l.substitute(l.backtick())
		default:
			l.word.WriteRune(r)
			l.i++
		}
	}
	l.ok = false
}

func (l *shellLexer) substitute(inner string, ok bool) {
	l.inWord = true
	l.word.WriteString("x")
	l.cur.subs = append(l.cur.subs, inner)
	l.ok = l.ok && ok
}

func (l *shellLexer) paren() (string, bool) {
	start, depth := l.i, 1
	for ; l.i < len(l.runes); l.i++ {
		switch l.runes[l.i] {
		case '\'':
			l.skipTo('\'')
		case '"':
			l.skipTo('"')
		case '\\':
			l.i++
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				inner := string(l.runes[start:l.i])
				l.i++
				return inner, true
			}
		}
	}
	return string(l.runes[min(start, len(l.runes)):]), false
}

func (l *shellLexer) skipTo(quote rune) {
	for l.i++; l.i < len(l.runes) && l.runes[l.i] != quote; l.i++ {
		if quote == '"' && l.runes[l.i] == '\\' {
			l.i++
		}
	}
}

func (l *shellLexer) backtick() (string, bool) {
	start := l.i + 1
	for l.i = start; l.i < len(l.runes); l.i++ {
		if l.runes[l.i] == '\\' {
			l.i++
			continue
		}
		if l.runes[l.i] == '`' {
			inner := string(l.runes[start:l.i])
			l.i++
			return inner, true
		}
	}
	return string(l.runes[min(start, len(l.runes)):]), false
}

func inspectSegment(seg shellSegment, depth int, f *ShellFindings) {
	words := unwrap(stripLeading(seg.words))
	if len(words) == 0 {
		return
	}
	cmd, args := filepath.Base(words[0]), words[1:]
	switch {
	case slices.Contains(shellNames, cmd):
		inspectShell(args, depth, f)
	case cmd == "eval":
		scanShell(strings.Join(args, " "), depth+1, f)
	default:
		inspectTool(cmd, args, f)
	}
}

func stripLeading(words []string) []string {
	for len(words) > 0 && (slices.Contains(reservedWords, words[0]) || assignment.MatchString(words[0])) {
		words = words[1:]
	}
	return words
}

func unwrap(words []string) []string {
	for len(words) > 0 {
		base := filepath.Base(words[0])
		if base == "sudo" || base == "doas" || base == "pkexec" {
			return words[1:]
		}
		valued, wrapper := passThrough[base]
		if !wrapper {
			return words
		}
		words = skipOptions(words[1:], valued)
		if base == "timeout" && len(words) > 0 {
			words = words[1:]
		}
		words = stripLeading(words)
	}
	return words
}

func skipOptions(words, valued []string) []string {
	for len(words) > 0 && (strings.HasPrefix(words[0], "-") || assignment.MatchString(words[0])) {
		skip := 1
		if slices.Contains(valued, words[0]) && len(words) > 1 {
			skip = 2
		}
		words = words[skip:]
	}
	return words
}

func inspectShell(args []string, depth int, f *ShellFindings) {
	for i, a := range args {
		if hasFlag(a, "c") && i+1 < len(args) {
			scanShell(args[i+1], depth+1, f)
			return
		}
	}
}

func hasFlag(arg, letters string) bool {
	if strings.HasPrefix(arg, "--") || !strings.HasPrefix(arg, "-") {
		return false
	}
	return strings.ContainsAny(arg[1:], letters)
}

func inspectTool(cmd string, args []string, f *ShellFindings) {
	switch cmd {
	case "git":
		f.Publishes = f.Publishes || gitPushes(args)
	case "gh":
		f.Publishes = f.Publishes || githubPublishes(args)
	default:
		verbs, publishes := publishers[cmd]
		f.Publishes = f.Publishes || publishes && slices.ContainsFunc(verbs, func(v string) bool { return slices.Contains(args, v) })
	}
}

func githubPublishes(args []string) bool {
	if len(args) < 2 {
		return false
	}
	switch args[0] {
	case "pr":
		return args[1] == "create" || args[1] == "merge"
	case "release":
		return args[1] == "create" || args[1] == "upload"
	case "gist":
		return args[1] == "create"
	}
	return false
}

func gitPushes(args []string) bool {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		skip := 1
		if slices.Contains([]string{"-C", "-c", "--git-dir", "--work-tree", "--namespace"}, args[0]) && len(args) > 1 {
			skip = 2
		}
		args = args[skip:]
	}
	return len(args) > 0 && args[0] == "push"
}
