package httpapi_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSkills_ADamagedInstalledSkillIsListedWithItsReasonAndRemoveDeletesIt(t *testing.T) {
	h := start(t)
	h.login(t)
	text := skillText("my-skill", "d", "b")
	hash := h.previewText(t, "p1", text).Skill.Hash
	require.Equal(t, http.StatusOK, h.command(t, "i1", skillCommand("skill.install", map[string]any{"source": "text", "value": text, "hash": hash})).StatusCode)
	require.NoError(t, os.WriteFile(filepath.Join(h.skills.dir, "installed", "my-skill", ".origin.json"), []byte("{garbage"), 0o600))

	var damaged skillShape
	for _, s := range h.skillList(t).Skills {
		if s.ID == "my-skill" {
			damaged = s
		}
	}
	require.NotEmpty(t, damaged.Damaged)
	require.Equal(t, "installed", damaged.Source)
	require.Empty(t, damaged.EnabledFor)
	detail := h.do(t, http.MethodGet, "/api/v1/snapshot/skill/my-skill", "", nil)
	require.Equal(t, http.StatusConflict, detail.StatusCode)
	set := h.command(t, "s1", skillCommand("persona.set_skill", map[string]any{"persona_id": "dinesh", "skill_id": "my-skill", "enabled": true}))
	require.Equal(t, http.StatusConflict, set.StatusCode)

	require.Equal(t, http.StatusOK, h.command(t, "r1", skillCommand("skill.remove", map[string]any{"skill_id": "my-skill"})).StatusCode)

	for _, s := range h.skillList(t).Skills {
		require.NotEqual(t, "my-skill", s.ID)
	}
	_, err := os.Stat(filepath.Join(h.skills.dir, "installed", "my-skill"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestSkills_AReviewOfAnAddressNamesTheAddressTheOwnerTypedAndTheOneItAnsweredFrom(t *testing.T) {
	h := start(t)
	h.login(t)
	text := skillText("fetched-skill", "From an address.", "body")
	h.skills.fetcher.page = domain.WebPage{Final: "https://raw.example.com/raw/SKILL.md", Status: 200, Text: text, Bytes: len(text)}

	resp := h.command(t, "a1", skillCommand("skill.preview", map[string]any{"source": "address", "value": "https://raw.example.com/blob/SKILL.md"}))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[struct {
		Result struct {
			Asked string `json:"asked"`
			Skill struct {
				Origin struct {
					Detail string `json:"detail"`
				} `json:"origin"`
			} `json:"skill"`
		} `json:"result"`
	}](t, resp).Result
	require.Equal(t, "https://raw.example.com/blob/SKILL.md", got.Asked)
	require.Equal(t, "https://raw.example.com/raw/SKILL.md", got.Skill.Origin.Detail)
}
