package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type GuardWhen string

const (
	GuardAlways        GuardWhen = "always"
	GuardPushOrPublish GuardWhen = "push_or_publish"
	GuardAutoWider     GuardWhen = "auto_approval_on_or_wider"
)

type GuardedCommand struct {
	Name string
	When GuardWhen
}

var guardedCommands = []GuardedCommand{
	{"approval.decide", GuardPushOrPublish},
	{"goal.ship", GuardAlways},
	{"phone.pair_allow", GuardAlways},
	{"phone.remove", GuardAlways},
	{"project.set_auto_approval", GuardAutoWider},
	{"task.approve", GuardAlways},
}

func GuardedCommands() []GuardedCommand { return slices.Clone(guardedCommands) }

type GuardFacts struct {
	Publishes          bool
	WidensAutoApproval bool
	Persona            PersonaID
	Approval           ApprovalID
}

func NeedsConfirmation(command string, facts GuardFacts) bool {
	i := slices.IndexFunc(guardedCommands, func(g GuardedCommand) bool { return g.Name == command })
	if i < 0 {
		return false
	}
	switch guardedCommands[i].When {
	case GuardPushOrPublish:
		return facts.Publishes
	case GuardAutoWider:
		return facts.WidensAutoApproval
	}
	return true
}

func IsGuarded(command string) bool {
	return slices.ContainsFunc(guardedCommands, func(g GuardedCommand) bool { return g.Name == command })
}

const MaxConfirmationRunes = 20_000

type ConfirmFacts struct {
	Persona string
	Project string
	Roots   []string
	Branch  string
	Brief   string
	Task    string
	Tool    string
	Value   string
	Folders []string
	Stage   DeliveryStage
	Line    string
	Code    string

	AutoBefore AutoApprovalSettingsInput
	AutoAfter  AutoApprovalSettingsInput
}

func delimiterLookalike(r rune) bool {
	switch {
	case r == '"' || r == '\'':
		return false
	case unicode.Is(unicode.Quotation_Mark, r), unicode.In(r, unicode.Pi, unicode.Pf),
		r >= 0x275B && r <= 0x2760, r >= 0x301D && r <= 0x301F, r >= 0x1F676 && r <= 0x1F678,
		r == 0xFF02, r == 0x02EE, r == 0x02BA, r == 0x02DD, r == 0x05F4, r == 0x2033, r == 0x2036, r == 0x3003, r == 0x02F5, r == 0x02F6:
		return true
	}
	return false
}

func looseDoubleAcute(r, before rune) bool {
	return r == 0x030B && !unicode.IsLetter(before)
}

func named(s string) string {
	var b strings.Builder
	var before rune
	for _, r := range VisibleText(s) {
		if delimiterLookalike(r) || looseDoubleAcute(r, before) {
			fmt.Fprintf(&b, "<U+%04X>", r)
		} else {
			b.WriteRune(r)
		}
		before = r
	}
	return "“" + b.String() + "”"
}

func request(s string) string {
	shown := VisibleText(s)
	return fmt.Sprintf("Everything after this line, to the end, is the request exactly as sent (%d characters; a line break shows as ⏎, and an invisible character or a repeated space as <U+XXXX>):\n%s", utf8.RuneCountInString(shown), shown)
}

func ConfirmValue(tool string, input []byte) string {
	call, err := ParseToolCall(tool, input)
	if err != nil || tool != ToolBash {
		return string(input)
	}
	if call.LeavesSandbox() {
		return "outside the sandbox: " + call.Command()
	}
	return call.Command()
}

func Confirm(command string, f ConfirmFacts) string {
	persona := named(cmp.Or(f.Persona, "a persona"))
	switch command {
	case "goal.ship":
		project, branch, brief := named(f.Project), named(f.Branch), named(f.Brief)
		if f.Stage == StageLocal {
			if len(f.Roots) > 1 {
				return fmt.Sprintf("Keep the goal branch %s of project %s in each of its roots %s on this computer. Nothing is pushed. The goal is %s.", branch, project, namedList(f.Roots), brief)
			}
			return fmt.Sprintf("Keep the goal branch %s of project %s on this computer. Nothing is pushed. The goal is %s.", branch, project, brief)
		}
		if len(f.Roots) > 1 {
			return withFolders(fmt.Sprintf("Push the goal branch %s of project %s in each of its roots %s to that root's remote%s in each. The goal is %s.", branch, project, namedList(f.Roots), deliveryAfterPush(f.Stage), brief), f.Folders)
		}
		return withFolders(fmt.Sprintf("Push the goal branch %s of project %s to its remote%s. The goal is %s.", branch, project, deliveryAfterPush(f.Stage), brief), f.Folders)
	case "task.approve":
		task := named(f.Task)
		if f.Stage == StageLocal {
			if len(f.Roots) > 1 {
				return fmt.Sprintf("Keep the branch of the task %s in each of its roots %s on this computer. Nothing is pushed.", task, namedList(f.Roots))
			}
			return fmt.Sprintf("Keep the branch of the task %s on this computer. Nothing is pushed.", task)
		}
		if len(f.Roots) > 1 {
			return withFolders(fmt.Sprintf("Push the branch of the task %s in each of its roots %s to that root's remote%s in each.", task, namedList(f.Roots), deliveryAfterPush(f.Stage)), f.Folders)
		}
		return withFolders(fmt.Sprintf("Push the branch of the task %s to its remote%s.", task, deliveryAfterPush(f.Stage)), f.Folders)
	case "approval.decide":
		return fmt.Sprintf("Allow %s to push or publish work outside the app with %s, once. %s", persona, named(f.Tool), request(f.Value))
	case "phone.pair_allow":
		return "This adds a phone's key to the file that lets someone log in to this Mac, after the numbers matched. Allow only if the phone shows " + SpacedPairCode(f.Code) + ". The line below is written as is. " + request(f.Line)
	case "phone.remove":
		return "This removes a phone's key from the file that lets someone log in to this Mac. That phone can no longer connect. The line below is removed as is. " + request(f.Line)
	case "project.set_auto_approval":
		return confirmAutoApproval(f)
	}
	return "Run " + named(command) + "."
}

func deliveryAfterPush(stage DeliveryStage) string {
	switch stage {
	case StagePushed:
		return ""
	case StageOpenPR:
		return " and open a pull request that is ready for review"
	case StageMerged:
		return ", open a pull request that is ready for review and merge it"
	}
	return " and open a draft pull request"
}

func autoLimits(in AutoApprovalSettingsInput) string {
	return fmt.Sprintf("up to %d items, size %s or smaller, kinds %s", in.MaxItems, in.MaxSize, joinWords(in.Kinds))
}

func namedList(names []string) string {
	shown := make([]string, 0, len(names))
	for _, n := range names {
		shown = append(shown, named(n))
	}
	return joinWords(shown)
}

func withFolders(text string, folders []string) string {
	switch len(folders) {
	case 0:
		return text
	case 1:
		return text + " Nothing is pushed from its folder root " + namedList(folders) + ": its files were changed in place."
	}
	return text + " Nothing is pushed from its folder roots " + namedList(folders) + ": their files were changed in place."
}

func joinWords(words []string) string {
	switch len(words) {
	case 0:
		return "none"
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func confirmAutoApproval(f ConfirmFacts) string {
	project := named(f.Project)
	hold := "A plan it accepts starts after a " + fmt.Sprint(f.AutoAfter.HoldSeconds) + " second hold, with no approval from you."
	if f.AutoAfter.HoldSeconds == 0 {
		hold = "A plan it accepts starts at once, with no approval from you."
	}
	if !f.AutoBefore.On {
		return fmt.Sprintf("Turn on automatic plan approval for the project %s: plans of %s. %s", project, autoLimits(f.AutoAfter), hold)
	}
	return fmt.Sprintf("Widen automatic plan approval for the project %s. It accepts %s now, and after this it accepts %s. %s", project, autoLimits(f.AutoBefore), autoLimits(f.AutoAfter), hold)
}
