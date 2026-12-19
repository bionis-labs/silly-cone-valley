package e2e_test

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestColoursWalk_AFreshEngineHasNoLook_AndAfterAppearanceSetTheSnapshotReturnsIt(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=env")
	owner := serveAPI(t, w)
	type look struct {
		Set     bool   `json:"set"`
		Primary string `json:"primary"`
		Accent  string `json:"accent"`
		Theme   string `json:"theme"`
	}
	var before look
	owner.get("/api/v1/snapshot/appearance", &before)
	require.False(t, before.Set)

	owner.ok("appearance.set", `{"primary":"#E8590C","accent":"#12B886","theme":"daylight"}`)

	var after look
	owner.get("/api/v1/snapshot/appearance", &after)
	require.Equal(t, look{Set: true, Primary: "#e8590c", Accent: "#12b886", Theme: "daylight"}, after)
}

func TestColoursWalk_ARunStartedAfterTheOwnerPicksColoursBuildsAPageInThem(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=env")
	owner := serveAPI(t, w)
	owner.ok("appearance.set", `{"primary":"#E8590C","accent":"#12B886","theme":"night"}`)

	started := w.start(t)

	var env map[string]string
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), started.Run, 0, 1000)
		if err != nil {
			return false
		}
		for _, e := range detail.Events {
			if m, ok := e.Event.(domain.RunMessage); ok && m.Role == domain.RoleAssistant {
				return json.Unmarshal([]byte(m.Text), &env) == nil
			}
		}
		return false
	}, time.Minute, 50*time.Millisecond, "the run reports its environment")
	require.Equal(t, "#e8590c", env["SCV_OWNER_PRIMARY"])
	require.Equal(t, "#12b886", env["SCV_OWNER_ACCENT"])

	dir := t.TempDir()
	sections := filepath.Join(dir, "body.html")
	page := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(sections, []byte(`<section id="a" data-label="One" data-icon="tasks"><h2>One</h2></section>`), 0o600))
	script := filepath.Join(w.cfg.SkillRunsDir(), started.Run, domain.RunSkillsFolderName, "scv-docs", "scripts", "build.sh")
	build := exec.Command("sh", script, sections, page, "Colours")
	build.Env = append(os.Environ(), "SCV_OWNER_PRIMARY="+env["SCV_OWNER_PRIMARY"], "SCV_OWNER_ACCENT="+env["SCV_OWNER_ACCENT"])
	out, err := build.CombinedOutput()
	require.NoErrorf(t, err, "%s", out)
	built, err := os.ReadFile(page)
	require.NoError(t, err)
	require.True(t, strings.Contains(string(built), `<body data-primary="#e8590c" data-accent="#12b886">`))
}
