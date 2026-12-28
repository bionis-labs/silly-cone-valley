package mcpgateway_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestGateway_NoRunKindCanReachAnOwnerOnlyPersonaCommand(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithAsks(&stubAsker{})
	box.WithKnowledge(&stubKnowledge{})
	box.WithShares(&stubSharer{})
	builder.inputs = true
	box.WithSchedules(newStubDesk())
	box.WithProjects(&stubProjects{})
	box.WithApp(&stubApp{})
	box.WithHistory(&stubHistory{})
	accesses := map[string]run.GatewayAccess{}
	open := func(kind string, access run.GatewayAccess, err error) {
		require.NoError(t, err, kind)
		accesses[kind] = access
	}
	a, err := box.Open(t.Context(), "run-build", builder)
	open("build", a, err)
	a, err = box.OpenHost(t.Context(), "run-host", &stubHost{})
	open("host", a, err)
	a, err = box.OpenPersona(t.Context(), "run-persona", &stubPersona{})
	open("persona", a, err)
	a, err = box.OpenPersona(t.Context(), "run-host-chat", &keeperPersona{})
	open("host chat", a, err)
	a, err = box.OpenReview(t.Context(), "run-review", &stubReviewer{})
	open("review", a, err)
	a, err = box.OpenResearchReview(t.Context(), "run-research-review", &stubResearchReviewer{inputs: true})
	open("research review", a, err)
	_, _, researcher := researchRig(t)
	researcher.inputs = true
	a, err = box.OpenResearch(t.Context(), "run-research", researcher)
	open("research", a, err)
	a, err = box.OpenRoomTurn(t.Context(), "run-say", room.ToolSay, &stubRoom{}, true)
	open("room say", a, err)
	a, err = box.OpenRoomTurn(t.Context(), "run-moderate", room.ToolModerate, &stubRoom{}, false)
	open("room moderate", a, err)

	var seen []string
	for kind, access := range accesses {
		token := tokenOf(t, access)
		for _, name := range toolNames(t, client, token) {
			seen = append(seen, name)
			require.False(t, strings.HasPrefix(name, "persona"), "%s offers %s", kind, name)
			require.NotContains(t, name, "access", kind)
			require.NotContains(t, name, "host", kind)
			require.NotContains(t, name, "role", kind)
			require.NotContains(t, name, "look", kind)
			require.NotContains(t, name, "title", kind)
			require.NotContains(t, name, "props", kind)
			require.NotContains(t, name, "hire", kind)
			require.NotContains(t, name, "dismiss", kind)
			require.NotContains(t, name, "home", kind)
			require.NotContains(t, name, "notice", kind)
			require.NotContains(t, name, "desk", kind)
			require.NotContains(t, name, "model", kind)
			require.NotContains(t, name, "setup", kind)
			require.NotContains(t, name, "chrome", kind)
			require.NotContains(t, name, "grant", kind)
			require.NotContains(t, name, "allow", kind)
			require.NotContains(t, name, "skill", kind)
			require.NotContains(t, name, "proposal", kind)
			require.NotContains(t, name, "checks", kind)
			if !slices.Contains([]string{"projects_read", "project_add", "project_change"}, name) {
				require.NotContains(t, name, "project", kind)
			}
			require.NotContains(t, name, "root", kind)
			require.NotContains(t, name, "freeze", kind)
			require.NotContains(t, name, "thaw", kind)
			require.NotContains(t, name, "strike", kind)
			require.NotContains(t, name, "snapshot", kind)
			require.NotContains(t, name, "accept", kind)
			require.NotContains(t, name, "reject", kind)
			require.NotContains(t, name, "confirm", kind)
			require.NotContains(t, name, "decide", kind)
			require.NotContains(t, name, "confirmation.decide", kind)
			require.NotContains(t, name, "open", kind)
			require.NotContains(t, name, "link", kind)
			if name != "colleague_answer" {
				require.NotContains(t, name, "answer", kind)
			}
			require.NotContains(t, name, "question", kind)
			require.NotContains(t, name, "setting", kind)
			require.NotContains(t, name, "breaker", kind)
			require.NotContains(t, name, "ask.answer", kind)
			require.NotContains(t, name, "ask.dismiss", kind)
			require.NotContains(t, name, "approve", kind)
			require.NotContains(t, name, "knowledge.", kind)
			require.NotContains(t, name, "delete", kind)
			require.NotContains(t, name, "restore", kind)
			if name != "schedule_remove" {
				require.NotContains(t, name, "remove", kind)
			}
			require.NotContains(t, name, "share.", kind)
			require.NotContains(t, name, "set_review", kind)
			require.NotContains(t, name, "comment", kind)
			require.NotContains(t, name, "task.", kind)
			require.NotContains(t, name, "phone", kind)
			require.NotContains(t, name, "push", kind)
			require.NotContains(t, name, "snooze", kind)
			require.NotContains(t, name, "wake", kind)
		}
	}
	slices.Sort(seen)
	seen = slices.Compact(seen)
	known := []string{"app_change", "app_read", "colleague_answer", "colleague_ask", "commit_read", "goal_reply", "goal_suggest", "history_read", "history_search", "knowledge_retire", "knowledge_save", "memory_recall", "memory_save", "owner_ask", "owner_ask_withdraw", "owner_propose", "owner_share", "plan_propose", "project_add", "project_change", "projects_read", "records_read", "research_submit", "review_context", "schedule_remove", "schedule_save", "schedules_read", "review_diff", "review_verdict", "room_moderate", "room_say", "web_fetch", "work_block", "work_note", "work_submit"}
	for _, name := range seen {
		require.Contains(t, known, name, "a new gateway tool must be added to this list on purpose, and outside the host's own chat must never change a persona, its role, its brief, its look, its title, its desk props, its access, its model tier, its notes switch, a pending note proposal, a remembered allow, a skill, the checks a project keeps, the roots of a project, who is on the floor, and none may ever decide a confirmation that guards a push or a change of the checks")
	}
	require.NotEmpty(t, seen)
}

func TestSnoozeCommands_AreNotGatewayTools(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithAsks(&stubAsker{})
	box.WithKnowledge(&stubKnowledge{})
	box.WithShares(&stubSharer{})
	builder.inputs = true
	build, err := box.Open(t.Context(), "run-build", builder)
	require.NoError(t, err)
	host, err := box.OpenHost(t.Context(), "run-host", &stubHost{})
	require.NoError(t, err)
	persona, err := box.OpenPersona(t.Context(), "run-persona", &stubPersona{})
	require.NoError(t, err)

	for kind, access := range map[string]run.GatewayAccess{"build": build, "host": host, "persona": persona} {
		for _, name := range toolNames(t, client, tokenOf(t, access)) {
			require.NotContains(t, name, "snooze", kind)
			require.NotContains(t, name, "wake", kind)
			require.NotContains(t, name, "need", kind)
		}
	}
}

func TestScheduleTools_AreOnlyInTheHostsOwnChat(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithSchedules(newStubDesk())
	build, err := box.Open(t.Context(), "run-build", builder)
	require.NoError(t, err)
	planning, err := box.OpenHost(t.Context(), "run-host", &stubHost{})
	require.NoError(t, err)
	review, err := box.OpenReview(t.Context(), "run-review", &stubReviewer{})
	require.NoError(t, err)
	roomTurn, err := box.OpenRoomTurn(t.Context(), "run-say", room.ToolSay, &stubRoom{}, true)
	require.NoError(t, err)
	other, err := box.OpenPersona(t.Context(), "run-other", &keeperPersona{persona: "dinesh"})
	require.NoError(t, err)
	host, err := box.OpenPersona(t.Context(), "run-chat", &keeperPersona{})
	require.NoError(t, err)

	for kind, access := range map[string]run.GatewayAccess{"build": build, "planning": planning, "review": review, "room": roomTurn, "another persona": other} {
		for _, name := range toolNames(t, client, tokenOf(t, access)) {
			require.NotContains(t, name, "schedule", kind)
		}
	}
	require.Subset(t, toolNames(t, client, tokenOf(t, host)), []string{"schedules_read", "schedule_save", "schedule_remove"})
}

func TestScheduleCommands_AreNotGatewayTools(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithAsks(&stubAsker{})
	box.WithKnowledge(&stubKnowledge{})
	box.WithShares(&stubSharer{})
	builder.inputs = true
	build, err := box.Open(t.Context(), "run-build", builder)
	require.NoError(t, err)
	host, err := box.OpenHost(t.Context(), "run-host", &stubHost{})
	require.NoError(t, err)
	persona, err := box.OpenPersona(t.Context(), "run-persona", &stubPersona{})
	require.NoError(t, err)

	for kind, access := range map[string]run.GatewayAccess{"build": build, "host": host, "persona": persona} {
		for _, name := range toolNames(t, client, tokenOf(t, access)) {
			require.NotContains(t, name, "schedule_switch", kind)
			require.NotContains(t, name, "schedule_run", kind)
			require.NotContains(t, name, "schedule.", kind)
		}
	}
}
