package e2e_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type skillsWalkSnapshot struct {
	Skills []struct {
		ID         string   `json:"id"`
		Source     string   `json:"source"`
		Hash       string   `json:"hash"`
		EnabledFor []string `json:"enabled_for"`
	} `json:"skills"`
	Personas []struct {
		ID      string   `json:"id"`
		Enabled []string `json:"enabled"`
	} `json:"personas"`
}

func (e *engine) skillsSnapshot() skillsWalkSnapshot {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/skills", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var snap skillsWalkSnapshot
	require.NoError(e.t, json.Unmarshal(body, &snap))
	return snap
}

func (e *engine) enabledFor(persona string) []string {
	e.t.Helper()
	for _, p := range e.skillsSnapshot().Personas {
		if p.ID == persona {
			return p.Enabled
		}
	}
	e.t.Fatalf("no persona %s in the skills snapshot", persona)
	return nil
}

func (e *engine) startedSkills(id string) []string {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/run/"+id+"?limit=1000", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var page struct {
		Events []struct {
			Type string `json:"type"`
			Data struct {
				Skills []struct {
					ID   string `json:"id"`
					Hash string `json:"hash"`
				} `json:"skills"`
			} `json:"data"`
		} `json:"events"`
	}
	require.NoError(e.t, json.Unmarshal(body, &page))
	var ids []string
	for _, ev := range page.Events {
		if ev.Type == "run.started" {
			for _, s := range ev.Data.Skills {
				ids = append(ids, s.ID)
			}
		}
	}
	return ids
}

func (e *engine) firstEcho(id string) string {
	e.t.Helper()
	e.await("the run answers its first message", func() bool { return len(e.replies(id)) > 0 })
	return e.replies(id)[0]
}

const walkSkillText = "---\nname: walk-skill\ndescription: Use when the walk asks.\n---\nTHE-WALK-BODY-MARKER\n"

func TestSkillsWalk_TheLibraryIsWrittenAtStartAChoiceReachesTheNextRunAndTheCopiesLiveAndDieWithTheRun(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	e := startEngine(t, root, home)

	snap := e.skillsSnapshot()
	require.Len(t, snap.Skills, len(domain.ShippedSkillIDs()))
	for _, s := range snap.Skills {
		require.Equal(t, "shipped", s.Source)
		_, err := os.Stat(filepath.Join(root, "skills", "shipped", s.ID, "SKILL.md"))
		require.NoError(t, err, s.ID)
	}
	require.Contains(t, e.enabledFor("dinesh"), "hand-in-your-work", "a builder has the builders' skills on by default")
	require.NotContains(t, e.enabledFor("dinesh"), "review-with-the-verdict")

	var review struct {
		Result struct {
			Skill struct {
				Hash string `json:"hash"`
			} `json:"skill"`
		} `json:"result"`
	}
	payload, err := json.Marshal(map[string]any{"source": "text", "value": walkSkillText})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(e.ok("skill.preview", string(payload)), &review))
	installPayload, err := json.Marshal(map[string]any{"source": "text", "value": walkSkillText, "hash": review.Result.Skill.Hash})
	require.NoError(t, err)
	e.ok("skill.install", string(installPayload))
	e.ok("persona.set_skill", `{"persona_id":"dinesh","skill_id":"walk-skill","enabled":true}`)
	e.ok("persona.set_skill", `{"persona_id":"dinesh","skill_id":"find-the-edge-cases","enabled":false}`)

	id := e.startRun("dinesh", "hello")
	e.firstEcho(id)
	offered := e.startedSkills(id)
	copied := filepath.Join(root, "skills", "runs", id, ".claude", "skills", "walk-skill", "SKILL.md")

	require.Contains(t, offered, "walk-skill", "the choice reaches the persona's next run")
	require.NotContains(t, offered, "find-the-edge-cases")
	require.FileExists(t, copied)
	e.ok("run.stop", `{"run_id":"`+id+`"}`)
	e.await("the copies go with the run", func() bool {
		_, err := os.Stat(copied)
		return os.IsNotExist(err)
	})
}

func TestSkillsWalk_InstalledSkillsAndChoicesSurviveARestartAndARemovalTakesTheFilesAndEveryonesChoice(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	e := startEngine(t, root, home)
	payload, err := json.Marshal(map[string]any{"source": "text", "value": walkSkillText})
	require.NoError(t, err)
	var review struct {
		Result struct {
			Skill struct {
				Hash string `json:"hash"`
			} `json:"skill"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(e.ok("skill.preview", string(payload)), &review))
	installPayload, err := json.Marshal(map[string]any{"source": "text", "value": walkSkillText, "hash": review.Result.Skill.Hash})
	require.NoError(t, err)
	e.ok("skill.install", string(installPayload))
	e.ok("persona.set_skill", `{"persona_id":"gilfoyle","skill_id":"walk-skill","enabled":true}`)
	require.NoError(t, e.terminate())

	again := startEngine(t, root, home)

	require.Contains(t, again.enabledFor("gilfoyle"), "walk-skill")
	var hash string
	for _, s := range again.skillsSnapshot().Skills {
		if s.ID == "walk-skill" {
			hash = s.Hash
			require.Equal(t, "installed", s.Source)
		}
	}
	require.Equal(t, review.Result.Skill.Hash, hash, "the same text has the same fingerprint after a restart")

	again.refused("skill.remove", `{"skill_id":"hand-in-your-work"}`, http.StatusConflict, "conflict")
	again.ok("skill.remove", `{"skill_id":"walk-skill"}`)

	require.NotContains(t, again.enabledFor("gilfoyle"), "walk-skill")
	_, err = os.Stat(filepath.Join(root, "skills", "installed", "walk-skill"))
	require.ErrorIs(t, err, os.ErrNotExist)
	raw, err := os.ReadFile(filepath.Join(root, "skills", "choices.json"))
	require.NoError(t, err)
	require.False(t, strings.Contains(string(raw), "walk-skill"), "the choices forget a skill that is gone: %s", raw)
}
