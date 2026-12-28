package e2e_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

func TestAppWalk_TheHostMakesUpAPersonDressesThemAndGivesThemASkillWhenTheOwnerAsks(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=folders")
	answers := func(run string) []string {
		texts, _ := w.runTexts(t, run)
		return slices.DeleteFunc(slices.Clone(texts), func(text string) bool { return strings.HasPrefix(text, "fake:") })
	}
	heard := 0
	ask := func(tool, args string) string {
		sent, err := w.b.Thread.Send(t.Context(), "erlich", "fake:"+tool+" "+args)
		require.NoError(t, err)
		eventually.Until(t, func() bool {
			live, held, err := w.b.Run.LiveOf(t.Context(), "erlich")
			require.NoError(t, err)
			return len(answers(sent.RunID)) > heard && (!held || !live.TurnRunning)
		}, time.Minute, 20*time.Millisecond, "the host answers %s", args)
		given := answers(sent.RunID)
		heard = len(given)
		return given[heard-1]
	}
	change := func(command, payload string) string {
		answer := ask("app_change", fmt.Sprintf(`{"command":%q,"payload":%s}`, command, payload))
		require.Contains(t, answer, `"accepted":true`, command)
		return answer
	}

	for _, page := range []string{"commands", "choices", "team", "models", "skills", "catalogue", "notifications", "weather", "settings", "usage"} {
		answer := ask("app_read", fmt.Sprintf(`{"page":%q}`, page))
		require.True(t, strings.HasPrefix(answer, "{"), "%s: %s", page, answer)
		t.Logf("%s: %d bytes", page, len(answer))
	}

	change("persona.add", `{"id":"zoe","name":"Zoe","role":"ux","brief":"Zoe draws first and argues later."}`)
	change("persona.set_title", `{"persona_id":"zoe","title":"Queen of buttons"}`)
	change("persona.set_look", `{"persona_id":"zoe","look":{"skin":"#f1c8a4","hair":"#7a3cff","style":"mohawk","shirt":"#222222","acc":["shades"]}}`)
	zoe, err := w.b.Roster.Get(t.Context(), "zoe")
	require.NoError(t, err)
	require.Equal(t, "Queen of buttons", zoe.JobTitle)
	require.Equal(t, "mohawk", zoe.Look.Parts().Style)
	require.Contains(t, ask("app_read", `{"page":"persona","id":"zoe"}`), "Zoe draws first and argues later.")

	const recipe = `"source":"text","value":"---\nname: pick-a-button\ndescription: Use when a page needs a button.\n---\n\n# Pick a button\n\nOne main button for each page."`
	var review struct {
		Result struct {
			Skill struct {
				Hash string `json:"hash"`
			} `json:"skill"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(change("skill.preview", "{"+recipe+"}")), &review))
	require.Contains(t, ask("app_change", `{"command":"skill.install","payload":{`+recipe+`,"hash":"wrong"}}`), "nothing was installed")
	change("skill.install", fmt.Sprintf(`{%s,"hash":%q}`, recipe, review.Result.Skill.Hash))
	change("persona.set_skill", `{"persona_id":"zoe","skill_id":"pick-a-button","enabled":true}`)
	library, err := w.b.Skills.Snapshot(t.Context())
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(library.Personas, func(p skills.PersonaSkills) bool {
		return p.ID == "zoe" && slices.Contains(p.Enabled, "pick-a-button")
	}))

	change("notify.set", `{"disabled":[],"quiet":"22:00-07:00"}`)
	require.Contains(t, ask("app_change", `{"command":"approval.decide","payload":{}}`), "not something the host can change")
	require.Contains(t, ask("app_change", `{"command":"persona.dismiss","payload":{"persona_id":"erlich"}}`), "host")

	run, delivered, err := w.b.Thread.Offer(t.Context(), "erlich", `fake:app_change {"command":"persona.dismiss","payload":{"persona_id":"zoe"}}`)
	require.NoError(t, err)
	require.True(t, delivered)
	eventually.Until(t, func() bool {
		return slices.ContainsFunc(answers(run.String()), func(text string) bool {
			return strings.Contains(text, "did not start with the owner's own message")
		})
	}, time.Minute, 20*time.Millisecond, "a colleague's message changes nothing")
	zoe, err = w.b.Roster.Get(t.Context(), "zoe")
	require.NoError(t, err)
	require.False(t, zoe.Dismissed)

	sent, err := w.b.Thread.Send(t.Context(), "erlich", `fake:app_change {"command":"persona.make_host","payload":{"persona_id":"zoe","old_host_role":"pm"}}`)
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		zoe, err = w.b.Roster.Get(t.Context(), "zoe")
		require.NoError(t, err)
		return zoe.Role == "host"
	}, time.Minute, 20*time.Millisecond, "the job is handed over once the turn ends, %s", sent.RunID)
}
