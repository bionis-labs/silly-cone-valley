package standup

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	titlePrefix  = "Standup "
	titleLayout  = "2006-01-02 15:04"
	lineLimit    = 200
	idLimit      = 100
	nothing      = "Nothing."
	maxBodyBytes = domain.MaxRecordBodyBytes - 64<<10
)

var capLadder = []int{100, 25, 5, 1}

type item struct {
	rank int
	at   time.Time
	id   string
	text string
	subs []string
	kind NeedKind
	goal bool
}

type renderer struct {
	cap  int
	zone *time.Location
}

func Render(f Facts) (title, body string) {
	title, body, _ = render(f)
	return title, body
}

func Request(f Facts) LedeRequest {
	_, body, counts := render(f)
	return LedeRequest{Counts: counts, Standup: body}
}

func render(f Facts) (title, body string, counts Counts) {
	for _, c := range capLadder {
		body, counts = renderer{cap: c, zone: f.At.Location()}.body(f)
		if len(body) <= maxBodyBytes {
			break
		}
	}
	return titlePrefix + f.At.Format(titleLayout), body, counts
}

func (r renderer) body(f Facts) (string, Counts) {
	var b strings.Builder
	if f.Lede.present() {
		b.WriteString("> " + f.Lede.Line() + "\n\n")
	}
	previous := "none"
	if f.Previous != "" {
		previous = "[[" + f.Previous + "]]"
	}
	fmt.Fprintf(&b, "Previous: %s.\n\nPeriod: %s to %s.\n", previous, domain.LocalStamp(f.Since, r.zone), domain.LocalStamp(f.At, r.zone))
	shipped, derived := r.shippedItems(f.Shipped)
	needs, decided, progress, risks := r.needItems(f.Needs), decidedItems(f.Decided), progressItems(f.Progress), riskItems(f.Risks, derived)
	counts := countsOf(needs, shipped, decided, progress, risks)
	if f.Knowledge != nil {
		b.WriteString("\n" + knowledgeLine(*f.Knowledge) + "\n")
	}
	r.section(&b, "Needs you", needs)
	r.section(&b, "Shipped", shipped)
	r.section(&b, "Decided", decided)
	r.section(&b, "In progress", progress)
	r.section(&b, "At risk", risks)
	r.usage(&b, f.Usage)
	return strings.TrimRight(b.String(), "\n"), counts
}

func (r renderer) section(b *strings.Builder, name string, items []item) {
	fmt.Fprintf(b, "\n## %s\n\n", name)
	if len(items) == 0 {
		b.WriteString(nothing + "\n")
		return
	}
	slices.SortStableFunc(items, func(a, c item) int {
		return cmp.Or(cmp.Compare(a.rank, c.rank), a.at.Compare(c.at), cmp.Compare(a.id, c.id), cmp.Compare(a.text, c.text))
	})
	for _, it := range items[:min(len(items), r.cap)] {
		b.WriteString("- " + it.text + "\n")
		for _, sub := range it.subs[:min(len(it.subs), r.cap)] {
			b.WriteString("  - " + sub + "\n")
		}
		if hidden := len(it.subs) - r.cap; hidden > 0 {
			fmt.Fprintf(b, "  - %d more are not listed.\n", hidden)
		}
	}
	if hidden := len(items) - r.cap; hidden > 0 {
		fmt.Fprintf(b, "- %d more are not listed.\n", hidden)
	}
}

func inline(s string) string { return domain.ClipRunes(domain.InertLine(s), lineLimit) }

func identifier(s string) string { return domain.ClipRunes(domain.InertLine(s), idLimit) }

func folderList(roots []string) string {
	shown := make([]string, len(roots))
	for i, r := range roots {
		shown[i] = identifier(r)
	}
	return strings.Join(shown, ", ")
}

func sentence(s string) string { return strings.TrimRight(inline(s), ".") + "." }

var labelBreaks = strings.NewReplacer("|", " ", "[", " ", "]", " ")

func labelText(s string) string { return domain.OneLine(labelBreaks.Replace(inline(s))) }

func detail(s string) string {
	text := sentence(s)
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}

var needOrder = []NeedKind{NeedPlan, NeedReplan, NeedPushGoal, NeedPushTask, NeedBlocked, NeedFrozen, NeedWaiting, NeedApproval, NeedSuggestion}

func (r renderer) needItems(needs []Need) []item {
	items := make([]item, 0, len(needs))
	for _, n := range needs {
		rank := slices.Index(needOrder, n.Kind)
		if rank < 0 {
			rank = len(needOrder)
		}
		items = append(items, item{rank: rank, at: n.At, id: n.ID, text: needText(n), kind: n.Kind})
	}
	return items
}

func needText(n Need) string {
	title, id := inline(n.Title), inline(n.ID)
	var text string
	switch n.Kind {
	case NeedPlan:
		text = fmt.Sprintf("Approve the plan: %s (goal %s).", title, id)
	case NeedReplan:
		text = fmt.Sprintf("Planning failed, plan it again: %s (goal %s).", title, id)
	case NeedPushGoal:
		text = fmt.Sprintf("Push the goal: %s (goal %s).", title, id)
	case NeedPushTask:
		text = fmt.Sprintf("Approve the push of the task: %s (task %s).", title, id)
	case NeedBlocked:
		text = fmt.Sprintf("Task blocked: %s (task %s).", title, id)
	case NeedFrozen:
		text = fmt.Sprintf("Task frozen: %s (task %s).", title, id)
	case NeedWaiting:
		text = fmt.Sprintf("Task waiting for you: %s (task %s).", title, id)
	case NeedApproval:
		text = fmt.Sprintf("Approval waiting: %s asks to use %s (approval %s).", inline(n.Persona), title, id)
	case NeedSuggestion:
		text = fmt.Sprintf("Goal suggested by %s: %s (suggestion %s).", inline(n.Persona), title, id)
	default:
		text = fmt.Sprintf("%s: %s (%s).", inline(string(n.Kind)), title, id)
	}
	if n.Detail != "" {
		text += " " + detail(n.Detail)
	}
	return text
}

func (r renderer) receiptsText(receipts []Receipt) string {
	var parts []string
	for _, rc := range receipts {
		if rc.Passed {
			parts = append(parts, identifier(rc.Gate)+" "+identifier(rc.ID))
		}
	}
	more := len(parts) - r.cap
	parts = parts[:min(len(parts), r.cap)]
	if more > 0 {
		parts = append(parts, fmt.Sprintf("and %d more", more))
	}
	return strings.Join(parts, ", ")
}

type receipted struct {
	task     DeliveredTask
	receipts string
}

func (r renderer) shippedItems(deliveries []Delivery) (shipped, risks []item) {
	for _, d := range deliveries {
		var kept []receipted
		for _, t := range d.Tasks {
			text := r.receiptsText(t.Receipts)
			if text == "" {
				risks = append(risks, item{at: d.At, id: t.ID, text: noReceiptText(d, t)})
				continue
			}
			kept = append(kept, receipted{task: t, receipts: text})
		}
		if len(kept) == 0 {
			if len(d.Tasks) == 0 {
				risks = append(risks, item{at: d.At, id: d.ID, text: noReceiptText(d, DeliveredTask{ID: d.ID, Title: d.Title})})
			}
			continue
		}
		shipped = append(shipped, r.delivery(d, kept))
	}
	return shipped, risks
}

func noReceiptText(d Delivery, t DeliveredTask) string {
	noun := "Task"
	if d.Goal && t.ID == d.ID {
		noun = "Goal"
	}
	text := fmt.Sprintf("%s shipped with no receipt: %s (%s).", noun, inline(t.Title), strings.ToLower(noun)+" "+inline(t.ID))
	if d.Goal && t.ID != d.ID {
		text += fmt.Sprintf(" It is part of goal %s.", inline(d.ID))
	}
	return text
}

func (r renderer) delivery(d Delivery, tasks []receipted) item {
	noun := "Task"
	if d.Goal {
		noun = "Goal"
	}
	head := []string{fmt.Sprintf("%s %s: %s", noun, inline(d.ID), sentence(d.Title))}
	if d.Branch != "" {
		head = append(head, "Branch "+sentence(d.Branch))
	}
	switch {
	case len(d.Folders) > 0:
		head = append(head, "Changed in place in the folder roots "+folderList(d.Folders)+", which are never pushed.")
	case d.Published:
		head = append(head, "Published to Records, nothing was pushed.")
	}
	for _, l := range d.Landings {
		in := ""
		if len(d.Landings) > 1 {
			in = " in " + identifier(l.Root)
		}
		switch {
		case l.PullRequest != "":
			head = append(head, "Pull request"+in+" "+sentence(l.PullRequest))
		case l.Compare != "":
			head = append(head, "Compare"+in+" "+sentence(l.Compare))
		}
	}
	it := item{at: d.At, id: d.ID, goal: d.Goal}
	if !d.Goal {
		it.text = strings.Join(append(head, "Receipts: "+tasks[0].receipts+"."), " ")
		return it
	}
	it.text = strings.Join(head, " ")
	for _, t := range tasks {
		it.subs = append(it.subs, fmt.Sprintf("Task %s: %s Receipts: %s.%s", inline(t.task.ID), sentence(t.task.Title), t.receipts, recordLink(t.task)))
	}
	return it
}

func recordLink(t DeliveredTask) string {
	id, err := domain.ParseRecordID(t.Record)
	if err != nil || id.Type() != domain.RecordResearch {
		return ""
	}
	return fmt.Sprintf(" Research: [[%s|%s]].", id, labelText(t.Title))
}

func decidedItems(decided []Decision) []item {
	items := make([]item, 0, len(decided))
	for _, d := range decided {
		items = append(items, item{at: d.At, id: d.ID, text: fmt.Sprintf("[[%s|%s]]", d.ID, labelText(d.Title))})
	}
	return items
}

func progressItems(progress []Progress) []item {
	items := make([]item, 0, len(progress))
	for _, p := range progress {
		rank := 1
		if p.Goal {
			rank = 0
		}
		items = append(items, item{rank: rank, id: p.ID, text: progressText(p), goal: p.Goal})
	}
	return items
}

func progressText(p Progress) string {
	if p.Goal {
		if p.State == string(domain.GoalStatePlanning) {
			return fmt.Sprintf("Goal %s: %s Being planned.", inline(p.ID), sentence(p.Title))
		}
		return fmt.Sprintf("Goal %s: %s %s", inline(p.ID), sentence(p.Title), taskCount(p))
	}
	return fmt.Sprintf("Task %s: %s %s, attempt %d, %s.", inline(p.ID), sentence(p.Title), inline(p.Persona), p.Attempt, inline(p.State))
}

func taskCount(p Progress) string {
	switch {
	case p.Research == 0:
		return fmt.Sprintf("%d of %d tasks merged.", p.Done, p.Total)
	case p.Research == p.Total-p.Cancelled:
		return fmt.Sprintf("%d of %d tasks published.", p.Done, p.Total)
	case p.Done == 0:
		return fmt.Sprintf("%d of %d tasks done.", p.Done, p.Total)
	}
	return fmt.Sprintf("%d of %d tasks done: %d merged, %d published.", p.Done, p.Total, p.Done-p.Published, p.Published)
}

func riskItems(risks []Risk, derived []item) []item {
	items := slices.Clone(derived)
	for _, r := range risks {
		items = append(items, item{at: r.At, id: r.ID, text: riskText(r)})
	}
	return items
}

func riskText(r Risk) string {
	base := fmt.Sprintf("Task %s: %s", inline(r.ID), sentence(r.Title))
	switch r.Kind {
	case RiskStalled:
		return base + " Checks stalled: " + sentence(r.Detail)
	case RiskRetry:
		return fmt.Sprintf("%s On attempt %d.", base, r.Attempt)
	}
	return base + " " + detail(r.Detail)
}

func knowledgeLine(k KnowledgeTally) string {
	line := "Knowledge: nothing kept, changed or retired"
	if k.Kept+k.Changed+k.Retired > 0 {
		entries := "entries"
		if k.Kept == 1 {
			entries = "entry"
		}
		line = fmt.Sprintf("Knowledge: %d %s kept, %d changed, %d retired", k.Kept, entries, k.Changed, k.Retired)
	}
	if k.Stale > 0 {
		line += fmt.Sprintf("; %d not changed in 60 days", k.Stale)
	}
	return line + "."
}

func (r renderer) usage(b *strings.Builder, u Usage) {
	fmt.Fprintf(b, "\n## Usage\n\n- Runs in this period: %d. Turns: %d.\n", u.Runs, u.Turns)
	fmt.Fprintf(b, "- Tokens in this period (estimated): %d in, %d out.\n", u.InputTokens, u.OutputTokens)
	fmt.Fprintf(b, "- Usage limits hit since the engine last started: %d.\n", u.LimitPauses)
	fmt.Fprintf(b, "- %s\n", laneText(u, r.zone))
}

func laneText(u Usage, zone *time.Location) string {
	switch u.Lane {
	case LaneOpen:
		return "The lane is open."
	case LaneUsageLimit:
		if u.LaneResumes.IsZero() {
			return "The lane is paused by a usage limit."
		}
		return "The lane is paused by a usage limit. It resumes at " + domain.LocalStamp(u.LaneResumes, zone) + "."
	case LaneLogin:
		return "The lane is paused: the CLI needs a new login."
	case LaneOwner:
		return "The lane is paused, as you asked."
	}
	return "The lane is paused."
}
