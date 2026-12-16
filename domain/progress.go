package domain

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	MaxProgressItems      = 20
	maxProgressTextRunes  = 120
	progressToolName      = "task_progress"
	progressSectionMarker = "===== CHECKLIST "
)

type ProgressState string

const (
	ProgressPending ProgressState = "pending"
	ProgressDoing   ProgressState = "doing"
	ProgressDone    ProgressState = "done"
	ProgressBlocked ProgressState = "blocked"
)

var progressCountOrder = []ProgressState{ProgressDone, ProgressDoing, ProgressPending, ProgressBlocked}

type ProgressItem struct {
	Text  string
	State ProgressState
}

type Progress struct {
	Items []ProgressItem
	Run   RunID
	At    time.Time
}

func (p Progress) Kept() bool { return len(p.Items) > 0 }

func ParseProgressItems(items []ProgressItem) ([]ProgressItem, error) {
	var problems askProblems
	if len(items) == 0 || len(items) > MaxProgressItems {
		problems.add("items", "must have one to "+strconv.Itoa(MaxProgressItems)+" items")
	}
	out := make([]ProgressItem, len(items))
	for i, item := range items {
		at := "items[" + strconv.Itoa(i) + "]"
		out[i] = ProgressItem{Text: strings.TrimSpace(item.Text), State: item.State}
		checkAskText(&problems, at+".text", out[i].Text, maxProgressTextRunes, true)
		if strings.ContainsAny(out[i].Text, "\n\r") {
			problems.add(at+".text", "must be one line")
		}
		if !slices.Contains(progressCountOrder, item.State) {
			problems.add(at+".state", "must be pending, doing, done or blocked")
		}
	}
	if err := problems.err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (p Progress) KeptText() string {
	tally := map[ProgressState]int{}
	for _, item := range p.Items {
		tally[item.State]++
	}
	counts := make([]string, 0, len(progressCountOrder))
	for _, state := range progressCountOrder {
		if tally[state] > 0 {
			counts = append(counts, strconv.Itoa(tally[state])+" "+string(state))
		}
	}
	noun := "items"
	if len(p.Items) == 1 {
		noun = "item"
	}
	return fmt.Sprintf("Kept %d %s: %s.", len(p.Items), noun, strings.Join(counts, ", "))
}

type ProgressSet struct {
	PersonaID PersonaID
	RunID     RunID
	TaskID    TaskID
	Items     []ProgressItem
	At        time.Time
}

func (ProgressSet) EventName() string { return "progress.set" }

func (e ProgressSet) OccurredAt() time.Time { return e.At }

func (e ProgressSet) List() Progress {
	return Progress{Items: slices.Clone(e.Items), Run: e.RunID, At: e.At}
}

type ProgressMark struct {
	Task    TaskID
	Persona PersonaID
	List    Progress
}

func ProgressAfter(e Event) (ProgressMark, bool) {
	switch e := e.(type) {
	case ProgressSet:
		if e.TaskID != "" {
			return ProgressMark{Task: e.TaskID, List: e.List()}, true
		}
		return ProgressMark{Persona: e.PersonaID, List: e.List()}, true
	case ConversationEnded:
		return ProgressMark{Persona: e.PersonaID}, true
	case PersonaDismissed:
		return ProgressMark{Persona: e.PersonaID}, true
	}
	return ProgressMark{}, false
}

func ProgressSection(run RunID, p Progress) string {
	if !p.Kept() {
		return ""
	}
	var b strings.Builder
	b.WriteString(progressSectionMarker + run.String() + " BEGIN =====\nYour checklist when you stopped:\n")
	for _, item := range p.Items {
		b.WriteString("- [" + string(item.State) + "] " + item.Text + "\n")
	}
	b.WriteString("Keep it with " + GatewayToolPrefix + progressToolName + ": each call replaces the whole list.\n")
	b.WriteString(progressSectionMarker + run.String() + " END =====")
	return b.String()
}

func KeepsChecklist(gateway []string) bool {
	return slices.Contains(gateway, GatewayToolPrefix+progressToolName)
}
