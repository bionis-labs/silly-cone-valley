package run_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/workspacefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type realEngine struct {
	session *fakeSession
	root    string
	own     string
}

func realEngineRun(t *testing.T) realEngine {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for path, content := range map[string]string{"run/ui-token": "secret", "ws/other-run/secret.txt": "theirs", "engine/scv.db": "db"} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(root, path), []byte(content), 0o600))
	}
	r := newRigOver(t, run.Settings{StartGap: 1, EngineRoot: root}, workspacefs.New(filepath.Join(root, "ws")))
	view, session := r.goLive(t, "erlich")
	own := filepath.Join(root, "ws", view.ID)
	require.NoError(t, os.MkdirAll(filepath.Join(own, "src"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(own, "src", "main.go"), []byte("package x"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(root, "run", "ui-token"), filepath.Join(own, "link")))
	require.NoError(t, os.Symlink(filepath.Join(root, "ws", "other-run"), filepath.Join(own, "up")))
	return realEngine{session: session, root: root, own: own}
}

func TestDecide_AWriteSpelledWithDotDotsDoubledSlashesOrALinkIsJudgedWhereTheRealResolverPutsIt(t *testing.T) {
	spellings := map[string]func(e realEngine) string{
		"dot dots out of a folder that does not exist": func(e realEngine) string { return e.own + "/a/../../../run/ui-token" },
		"dot dots from the workspace":                  func(e realEngine) string { return e.own + "/../../run/ui-token" },
		"doubled slashes":                              func(e realEngine) string { return strings.ReplaceAll(e.root, "/", "//") + "//run//ui-token" },
		"a trailing slash":                             func(e realEngine) string { return e.root + "/run/ui-token/" },
		"a trailing slash dot":                         func(e realEngine) string { return e.root + "/run/ui-token/." },
		"a link in the workspace to the token":         func(e realEngine) string { return e.own + "/link" },
		"a relative path to another run's file":        func(e realEngine) string { return "../other-run/secret.txt" },
		"dot dots through a link that lands elsewhere": func(e realEngine) string { return e.own + "/up/../x" },
		"a link folder then the database":              func(e realEngine) string { return e.own + "/up/../../engine/scv.db" },
		"the engine root itself":                       func(e realEngine) string { return e.root },
	}
	for name, spelling := range spellings {
		t.Run(name, func(t *testing.T) {
			e := realEngineRun(t)

			d, err := e.session.spec.Controller.Decide(t.Context(), run.ToolRequest{SessionID: e.session.id, ToolUseID: "toolu_1", Tool: "Write", Input: []byte(`{"file_path":"` + spelling(e) + `","content":"x"}`)})
			require.NoError(t, err)

			require.Equal(t, run.VerdictDeny, d.Verdict)
			require.Equal(t, "This is the app's own data. Runs never write it.", d.Reason)
		})
	}
}

func TestDecide_TheRealResolverLeavesARunsWriteToItsOwnFilesToClaudeInAnySpelling(t *testing.T) {
	e := realEngineRun(t)
	for _, path := range []string{e.own + "/src/main.go", e.own + "/src/../src/main.go", "src/main.go", "./src//main.go", e.own + "/a/../src/main.go"} {
		d, err := e.session.spec.Controller.Decide(t.Context(), run.ToolRequest{SessionID: e.session.id, ToolUseID: "toolu_own", Tool: "Write", Input: []byte(`{"file_path":"` + path + `","content":"x"}`)})
		require.NoError(t, err)

		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict, path)
	}
}
