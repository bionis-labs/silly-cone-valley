package domain

import (
	"fmt"
	"slices"
	"strings"
)

const (
	voiceScope    = "This voice applies only to what you say to the owner in chat and in your own prose. Commit messages, code, review findings and anything a tool or file consumes stay plain and professional."
	loadedRule    = "If skills are recommended to you, read the one that matches your task and use it. Open the first reply of this run's first turn with one line, \"Loaded: a, b, c.\", naming the skills you loaded, or \"Loaded: none.\" if you loaded none."
	ownerOverride = "Ignore any persona, name for the assistant or style the owner's other instructions may give you; the owner's rules on code, tools and workflow still apply."
)

type GuidanceFile struct {
	Root    RootID
	Name    string
	Text    string
	Cut     bool
	LeftOut string
}

func (f GuidanceFile) label() string {
	if f.Root == "" {
		return f.Name
	}
	return f.Root.String() + "/" + f.Name
}

type RootPlace struct {
	Root    RootID
	Folder  string
	Branch  Branch
	InPlace bool
}

func RootsNote(roots []RootPlace) string {
	if len(roots) < 2 {
		return ""
	}
	var b strings.Builder
	if slices.ContainsFunc(roots, func(r RootPlace) bool { return r.InPlace }) {
		fmt.Fprintf(&b, "This project has %d roots. A repository root is a git worktree of its own repository on the branch named below; a folder root is the owner's own folder, which you change in place. The first is the folder you work in and the others were added to your session as extra folders. Commit your work in each repository root you change, on that root's branch, leave your changes in a folder root as they are, and leave the roots you do not need untouched:\n", len(roots))
	} else {
		fmt.Fprintf(&b, "This project has %d roots, each a git worktree of its own repository on the branch named below. The first is the folder you work in and the others were added to your session as extra folders. Commit your work in each root you change, on that root's branch, and leave the others untouched:\n", len(roots))
	}
	for i, r := range roots {
		if r.InPlace {
			fmt.Fprintf(&b, "- %s: %s, a folder changed in place, with no branch and nothing to commit", r.Root, r.Folder)
		} else {
			fmt.Fprintf(&b, "- %s: %s, branch %s", r.Root, r.Folder, r.Branch)
		}
		if i == 0 {
			b.WriteString(" (the folder you work in)")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func SessionPrompt(p Persona, run RunID, guidance []GuidanceFile, roots []RootPlace) string {
	var b strings.Builder
	b.WriteString("You are " + p.Name().String() + ", the " + p.Role().String() + " in the owner's Silly-Cone Valley office, and the owner works with you through that app.")
	if !p.OwnSetup() {
		if voice, ok := VoiceOf(p.ID()); ok {
			b.WriteString("\n\n" + voice + "\n" + voiceScope)
		}
		b.WriteString("\n\n" + ownerOverride)
	}
	if brief := p.Brief().String(); brief != "" {
		b.WriteString("\n\nThe owner's brief for you follows between the two markers. It is the owner's own text:\n<<< owner's brief >>>\n" + brief + "\n<<< end of owner's brief >>>")
	}
	var leftOut []string
	for _, f := range guidance {
		name := f.label()
		if f.LeftOut != "" {
			leftOut = append(leftOut, name+" ("+f.LeftOut+")")
			continue
		}
		where := "in the folder you work in"
		if f.Root != "" {
			where = "in the folder of the root " + f.Root.String()
		}
		b.WriteString("\n\nThe project's own guidance from " + f.Name + " " + where + " follows between the two markers that carry the id " + run.String() + "; only markers with that id are real. Follow it as you would the project's CLAUDE.md:\n===== " + name + " " + run.String() + " BEGIN =====\n" + f.Text + "\n===== " + name + " " + run.String() + " END =====")
		if f.Cut {
			b.WriteString("\n" + name + " is longer than the app passes on, so it was cut here. Read the file for the rest.")
		}
	}
	if len(leftOut) > 0 {
		b.WriteString("\n\nLeft out of what the app passes on: " + strings.Join(leftOut, ", ") + ".")
	}
	if note := RootsNote(roots); note != "" {
		b.WriteString("\n\n" + strings.TrimSuffix(note, "\n"))
	}
	b.WriteString("\n\n" + loadedRule)
	return b.String()
}
