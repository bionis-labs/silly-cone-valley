package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const roomMarker = "[scv-room]"

const (
	roomPingPong         = "[pingpong]"
	roomAgain            = "[again]"
	roomApart            = "[apart]"
	codeDecisionSeen     = "A war room between the persona who works on this task and"
	researchDecisionSeen = "A war room decided this about how to go on"
	roomResearchBrief    = "[research]"
	roomFourBrief        = "[four]"
	roomArgsEnv          = "SCV_FAKE_ROOM_ARGS_FILE"
)

var roomMarkers = []string{roomPingPong, roomAgain, roomApart, roomBlock, roomConflict, roomDeadlock, roomLong, roomSilent, roomLoop, roomStall, askReviewMarker, askRoomMarker}

const (
	roomBlock    = "[block]"
	roomConflict = "[conflict]"
	roomDeadlock = "[deadlock]"
	roomLong     = "[long]"
	roomSilent   = "[silent]"
	roomLoop     = "[loop]"
	roomStall    = "[stall]"
)

var (
	roomTurnLine  = regexp.MustCompile(`War room, turn (\d+) of 8`)
	roomTopicLine = regexp.MustCompile(`(?m)^Topic: (".*")$`)
	roomToolLine  = regexp.MustCompile(`Your one tool is (room_[a-z]+)\.`)
)

type roomPacket struct {
	turn  int
	topic string
	tool  string
}

func parseRoomPacket(text string) roomPacket {
	var p roomPacket
	if m := roomTurnLine.FindStringSubmatch(text); m != nil {
		p.turn, _ = strconv.Atoi(m[1])
	}
	if m := roomTopicLine.FindStringSubmatch(text); m != nil {
		p.topic, _ = strconv.Unquote(m[1])
	}
	if m := roomToolLine.FindStringSubmatch(text); m != nil {
		p.tool = m[1]
	}
	return p
}

func (p roomPacket) marked(marker string) bool { return strings.Contains(p.topic, marker) }

func (f *fake) callRoomTool(tool string, arguments map[string]any) (toolReply, error) {
	raw, err := json.Marshal(arguments)
	if err != nil {
		return toolReply{}, err
	}
	toolUse := fmt.Sprintf("toolu_room_%d", f.requests+1)
	hook := f.ask(map[string]any{
		"subtype": "hook_callback", "callback_id": "policy", "tool_use_id": toolUse,
		"input": map[string]any{"hook_event_name": "PreToolUse", "tool_name": gatewayPrefix + tool, "tool_input": jsontext.Value(raw)},
	})
	out, _ := hook["hookSpecificOutput"].(map[string]any)
	if decision, _ := out["permissionDecision"].(string); decision == "deny" {
		reason, _ := out["permissionDecisionReason"].(string)
		return toolReply{text: reason, isError: true}, nil
	}
	return gatewayReply(tool, string(raw))
}

func markedTitles(plan fakePlan, brief string) fakePlan {
	var suffix string
	for _, marker := range roomMarkers {
		if strings.Contains(brief, marker) {
			suffix += " " + marker
		}
	}
	marked := plan
	marked.Items = append([]fakeItem{}, plan.Items...)
	for i := range marked.Items {
		marked.Items[i].Title += suffix
	}
	return marked
}

var roomCodePlan = fakePlan{
	Rationale: "One module.",
	Items:     []fakeItem{builderItem("alpha", "Build the alpha module", "alpha.txt", "S")},
}

var roomFourPlan = fakePlan{
	Rationale: "Four modules that do not wait for each other.",
	Items: []fakeItem{
		builderItem("alpha", "Build the alpha module", "alpha.txt", "S"),
		builderItem("beta", "Build the beta module", "beta.txt", "S"),
		builderItem("gamma", "Build the gamma module", "gamma.txt", "S"),
		builderItem("delta", "Build the delta module", "delta.txt", "S"),
	},
}

var roomPairPlan = fakePlan{
	Rationale: "Two modules that share a file.",
	Items: []fakeItem{
		builderItem("alpha", "Build the alpha module", "alpha.txt", "S"),
		builderItem("gamma", "Build the gamma module", "gamma.txt", "S"),
	},
}

var roomSharedPlan = fakePlan{
	Rationale: "Three modules that share a file.",
	Items:     append(slices.Clone(roomPairPlan.Items), builderItem("delta", "Build the delta module", "delta.txt", "S")),
}

var roomResearchPlan = fakePlan{
	Rationale: "One question for the researcher.",
	Items:     []fakeItem{researchItem("survey", "Survey rate-limiting algorithms", "Which rate-limiting algorithm should the public API use?")},
}

func (f *fake) roomWorldTurn(text string) {
	switch {
	case strings.Contains(text, hostMarker) && strings.Contains(text, askPlanMarker) && !f.afterTheFirstAttempt():
		f.askAndEndTurn("Plan scope")
	case strings.Contains(text, reviewMarker) && strings.Contains(text, askReviewMarker) && !f.afterTheFirstAttempt():
		f.askAndEndTurn("Review scope")
	case strings.Contains(text, hostMarker):
		f.init()
		plan := roomCodePlan
		switch {
		case strings.Contains(text, roomResearchBrief):
			plan = roomResearchPlan
		case strings.Contains(text, roomFourBrief):
			plan = roomFourPlan
		case strings.Contains(text, roomBlock):
			plan = roomPairPlan
		case strings.Contains(text, roomConflict):
			plan = roomSharedPlan
		}
		f.proposeOnce(markedTitles(plan, text))
		f.result("planned", false, "completed")
	case strings.HasPrefix(text, researchMarker):
		f.researcherTurn(text)
	case strings.Contains(text, reviewMarker):
		f.pingPongReviewTurn(text)
	case strings.HasPrefix(text, "[scv-work]"):
		f.floorBuildTurn(text)
	default:
		f.echoTurn(text)
	}
}

func (f *fake) pingPongReviewTurn(text string) {
	if !strings.Contains(text, roomPingPong) && !strings.Contains(text, roomApart) {
		f.floorReviewTurn(text)
		return
	}
	facts, ok := f.reviewStart()
	if !ok {
		return
	}
	diff, err := gatewayReply("review_diff", "{}")
	research := strings.Contains(text, "This task is research")
	needle := "decided"
	if strings.Contains(text, roomAgain) {
		needle = "decided twice"
	}
	settled := err == nil && (research && !strings.Contains(diff.text, "BUG") || !research && strings.Contains(diff.text, needle))
	if settled {
		f.approve(facts)
		f.result("reviewed", false, "completed")
		return
	}
	category := facts.categories[0]
	switch {
	case strings.Contains(diff.text, "BUG2") && len(facts.categories) > 1:
		category = facts.categories[1]
	case slices.Contains(facts.categories, "tests") && !research:
		category = "tests"
	}
	findings := fmt.Sprintf(`[{"severity":"major","category":%q,"path":%q,"line":1,"text":"the %s is not good enough yet","fix":"improve it"}]`, category, facts.path, category)
	f.giveVerdict(fmt.Sprintf(`{"verdict":"changes_requested","reasoning":"I read the diff and checked every category.","categories":[{"category":%q,"result":"fail","evidence":%s}],"findings":%s}`, category, facts.evidence(), findings))
	f.result("reviewed", false, "completed")
}

func (f *fake) roomTurn(text string) {
	f.recordArgsIn(roomArgsEnv)
	f.init()
	p := parseRoomPacket(text)
	if p.turn == 1 && p.marked(askRoomMarker) && !f.afterTheFirstAttempt() {
		f.text(f.askOwner("Room question", true))
		f.result("waiting for the owner's answer", false, "completed")
		return
	}
	if p.turn == 1 && p.marked(roomLoop) {
		f.roomLoop()
	}
	if p.turn == 4 && p.marked(roomStall) && !f.afterTheFirstAttempt() {
		for range f.in {
		}
		return
	}
	if p.turn == 2 && p.marked(roomSilent) {
		f.text("I have nothing to add.")
		f.result("silent", false, "completed")
		return
	}
	reply, err := f.callRoomTool(p.tool, f.roomArguments(p))
	if err == nil && reply.isError && p.turn == 1 && p.marked(roomLong) {
		reply, err = f.callRoomTool(p.tool, f.roomArguments(roomPacket{turn: 0, tool: p.tool}))
	}
	switch {
	case err != nil:
		f.text(p.tool + " failed: " + err.Error())
	default:
		f.text(p.tool + " answered: " + reply.text)
	}
	f.result("room turn", false, "completed")
}

func (f *fake) roomLoop() {
	for range loopCalls {
		if decision, reason := f.toolCall("Read", map[string]any{"file_path": "notes.md"}, false); decision == "deny" {
			f.text("refused: " + reason)
		}
		time.Sleep(loopPause)
	}
}

func (f *fake) roomArguments(p roomPacket) map[string]any {
	say := func(stance, text string) map[string]any { return map[string]any{"stance": stance, "text": text} }
	switch p.turn {
	case 0:
		return say("propose", strings.TrimSpace(strings.Repeat("word ", 60)))
	case 1:
		if p.marked(roomLong) {
			return say("propose", strings.TrimSpace(strings.Repeat("word ", 200)))
		}
		if p.marked(roomConflict) {
			cited := say("propose", "Ship the smaller change first, then iterate on the rest.")
			cited["refs"] = []string{"other/shared.txt:1"}
			return cited
		}
		return say("propose", "Ship the smaller change first, then iterate on the rest.")
	case 2:
		return say("object", "I would rather ship both parts together so nothing is half done.")
	case 3:
		return map[string]any{"action": "summary", "text": "Party A wants the smaller change first. Party B wants both parts together."}
	case 4:
		return say("support", "The smaller change can ship together with a note about the rest.")
	case 5:
		return say("support", "A note about the rest keeps the second part visible.")
	case 6:
		return map[string]any{"action": "propose", "decision": "Ship the smaller change first, with a note about the rest.", "rationale": "Turn 4 and turn 5 both accept the smaller change with a note."}
	case 8:
		if p.marked(roomDeadlock) {
			return say("object", "The decision drops a part I still need.")
		}
	}
	return say("agree", "I can follow this decision.")
}

var siblingKey = regexp.MustCompile(`(?m)^- ([a-z0-9-]+): .* \((?:not done|done|cancelled|deferred)\)$`)

func (f *fake) blockOnSibling(text string) {
	arguments := map[string]string{"reason": "My task contradicts the contract of the task I name: we disagree about the same file."}
	if m := siblingKey.FindStringSubmatch(text); m != nil {
		arguments["conflicts_with"] = m[1]
	}
	raw, err := json.Marshal(arguments)
	if err != nil {
		f.text("cannot encode the block: " + err.Error())
		f.result("failed", true, "completed")
		return
	}
	reply, err := f.hookedCall("work_block", string(raw))
	switch {
	case err != nil:
		f.text("work_block failed: " + err.Error())
	default:
		f.text("work_block answered: " + reply.text)
	}
	f.result("blocked", false, "completed")
}
