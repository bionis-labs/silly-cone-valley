package domain_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	engineRoot  = "/Users/me/Library/Application Support/scv"
	engineClone = engineRoot + "/ws/tasks/t1"
	dataVolume  = "/System/Volumes/Data"
)

func engineScope(workspace string) domain.Scope {
	return domain.Scope{Workspace: workspace, EngineRoot: engineRoot}
}

type engineRead struct {
	name     string
	raw      string
	resolved string
}

func (c engineRead) path(scope domain.Scope, suffix string) domain.ResolvedPath {
	expanded, err := domain.ExpandPath(c.raw+suffix, "/Users/me")
	if err != nil {
		panic(err)
	}
	requested := domain.LexicalPath(expanded, scope.Workspace)
	resolved := requested
	if c.resolved != "" {
		resolved = c.resolved + suffix
	}
	return domain.ResolvedPath{Requested: requested, Resolved: resolved}
}

func (c engineRead) decide(t *testing.T, tool string, scope domain.Scope) domain.PolicyDecision {
	t.Helper()
	var (
		fields   map[string]string
		resolved []domain.ResolvedPath
	)
	switch tool {
	case domain.ToolRead, domain.ToolEdit, domain.ToolWrite, domain.ToolMultiEdit:
		fields, resolved = map[string]string{"file_path": c.raw}, []domain.ResolvedPath{c.path(scope, "")}
	case domain.ToolNotebookEdit:
		fields, resolved = map[string]string{"notebook_path": c.raw}, []domain.ResolvedPath{c.path(scope, "")}
	case domain.ToolGrep:
		fields, resolved = map[string]string{"pattern": "x", "path": c.raw}, []domain.ResolvedPath{c.path(scope, "")}
	case domain.ToolGlob:
		fields, resolved = map[string]string{"pattern": "*", "path": c.raw}, []domain.ResolvedPath{c.path(scope, "/*"), c.path(scope, "")}
	case "GlobPattern":
		tool = domain.ToolGlob
		fields, resolved = map[string]string{"pattern": c.raw}, []domain.ResolvedPath{c.path(scope, "")}
	}
	input, err := json.Marshal(fields)
	require.NoError(t, err)
	call, err := domain.ParseToolCall(tool, input)
	require.NoError(t, err, c.name)
	return domain.DecideRegular(call, resolved, scope)
}

var (
	engineReadTools  = []string{domain.ToolRead, domain.ToolGrep, domain.ToolGlob, "GlobPattern"}
	engineWriteTools = []string{domain.ToolEdit, domain.ToolWrite, domain.ToolMultiEdit, domain.ToolNotebookEdit}
)

var engineFolderSpellings = func() []engineRead {
	spelled := func(path string) string { return dataVolume + path }
	return []engineRead{
		{name: "the UI token", raw: engineRoot + "/run/ui-token"},
		{name: "the engine's folder", raw: engineRoot + "/run"},
		{name: "the database", raw: engineRoot + "/scv.db"},
		{name: "the database under its folder", raw: engineRoot + "/engine/scv.db"},
		{name: "the write-ahead log", raw: engineRoot + "/engine/scv.db-wal"},
		{name: "the shared memory file", raw: engineRoot + "/engine/scv.db-shm"},
		{name: "another task's clone", raw: engineRoot + "/ws/tasks/t2/main.go"},
		{name: "a clone whose name starts like the run's own", raw: engineRoot + "/ws/tasks/t10/main.go"},
		{name: "another run's review folder", raw: engineRoot + "/ws/reviews/review-t2-def/main.go"},
		{name: "another room turn's folder", raw: engineRoot + "/ws/reviews/room-r2-1/other/t1/main.go"},
		{name: "a goal's repository", raw: engineRoot + "/ws/goals/g1/main.go"},
		{name: "the vault", raw: engineRoot + "/vault/records/n.md"},
		{name: "another run's sandbox folder", raw: engineRoot + "/sandbox/runs/run-2/tmp/x"},
		{name: "the checkouts folder", raw: engineRoot + "/checkouts/c1/main.go"},
		{name: "the logs", raw: engineRoot + "/logs/engine.log"},
		{name: "the engine folder itself", raw: engineRoot},
		{name: "the workspaces folder", raw: engineRoot + "/ws"},
		{name: "the tasks folder", raw: engineRoot + "/ws/tasks"},

		{name: "the token through the data volume", raw: spelled(engineRoot + "/run/ui-token")},
		{name: "the database through the data volume", raw: spelled(engineRoot + "/engine/scv.db")},
		{name: "another clone through the data volume", raw: spelled(engineRoot + "/ws/tasks/t2/main.go")},
		{name: "the data volume in other letters", raw: "/system/volumes/DATA" + engineRoot + "/run/ui-token"},
		{name: "the engine folder through the data volume", raw: spelled(engineRoot)},

		{name: "a long s in the engine folder", raw: "/Users/me/Library/Application Support/ſcv/run/ui-token"},
		{name: "a long s in Application Support", raw: "/Users/me/Library/Application ſupport/scv/engine/scv.db"},
		{name: "a long s in the home folder", raw: "/Uſers/me/Library/Application Support/scv/run/ui-token"},
		{name: "a long s through the data volume", raw: spelled("/Users/me/Library/Application Support/ſcv/ws/tasks/t2/x")},
		{name: "other capitals", raw: "/USERS/ME/LIBRARY/APPLICATION SUPPORT/SCV/RUN/UI-TOKEN"},
		{name: "the workspace in other capitals", raw: "/Users/me/Library/Application Support/scv/WS/TASKS/T1/x"},

		{name: "a link in the workspace to the token", raw: "docs/ref.txt", resolved: engineRoot + "/run/ui-token"},
		{name: "a link in the workspace to the database", raw: "docs/ref.txt", resolved: engineRoot + "/engine/scv.db"},
		{name: "a link in the workspace to another clone", raw: "docs/ref.txt", resolved: engineRoot + "/ws/tasks/t2/main.go"},
		{name: "a link in the workspace to the token through the data volume", raw: "docs/ref.txt", resolved: spelled(engineRoot + "/run/ui-token")},
		{name: "a link elsewhere to the token", raw: "/Users/me/dev/link", resolved: engineRoot + "/run/ui-token"},
		{name: "another clone's link to a harmless file", raw: engineRoot + "/ws/tasks/t2/link", resolved: "/etc/hosts"},

		{name: "dot dots out of the workspace to the token", raw: engineClone + "/d/../../../../run/ui-token"},
		{name: "relative dot dots to the database", raw: "../../../engine/scv.db"},
		{name: "relative dot dots to another clone", raw: "../t2/main.go"},
		{name: "dot dots through a link whose real place is the token", raw: engineClone + "/link/../ui-token", resolved: engineRoot + "/run/ui-token"},
		{name: "doubled slashes", raw: "//Users//me//Library//Application Support//scv//run//ui-token"},
		{name: "a trailing slash", raw: engineRoot + "/run/ui-token/"},
		{name: "a trailing slash and dot", raw: engineRoot + "/run/ui-token/."},
		{name: "a sandbox folder when no read folder is declared", raw: engineRoot + "/sandbox/runs/run-1/tmp/x"},
	}
}()

func TestDecideRegular_ExpandingLettersFoldLikeTheirSpellingOutOnTheMacFileSystem(t *testing.T) {
	steve := domain.Scope{Workspace: "/Users/steve/Library/Application Support/scv/ws/tasks/t1", EngineRoot: "/Users/steve/Library/Application Support/scv"}
	for _, path := range []string{
		"/Users/ﬆeve/Library/Application Support/scv/run/ui-token",
		"/Users/ſteve/Library/Application Support/scv/run/ui-token",
		"/Users/steve/Library/Application Support/ſcv/ws/tasks/t2/x",
		"/Users/steve/Library/Application Support/scv/ws/tasks/ﬆeve/x",
		"/Syﬆem/Volumes/Data/Users/steve/Library/Application Support/scv/run/ui-token",
		"/System/Volumes/Data/Users/ﬆeve/Library/Application Support/scv/engine/scv.db",
		"/Users/steve/Library/Application Support/ſcv/ﬁle",
	} {
		d := engineRead{raw: path}.decide(t, domain.ToolWrite, steve)

		require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: writeReason}, d, path)
	}
}
