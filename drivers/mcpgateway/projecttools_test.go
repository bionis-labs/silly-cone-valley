package mcpgateway_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type stubProjects struct {
	repositories map[string]string
	stored       []domain.Project
	added        []task.AddProjectInput
	roots        []any
	demoted      bool
	notAsked     bool
	refuse       error
}

func (d *stubProjects) List(_ context.Context, q folders.Query) (folders.View, error) {
	branch, git := d.repositories[q.Path]
	return folders.View{Path: q.Path, Git: git, Branch: branch}, nil
}

func (d *stubProjects) Projects(context.Context) ([]domain.Project, error) { return d.stored, nil }

func (d *stubProjects) AddProject(_ context.Context, in task.AddProjectInput) (task.ProjectView, error) {
	d.added = append(d.added, in)
	return task.ProjectView{ID: "p1", Name: in.Name, Roots: []task.RootView{{ID: "home", Kind: in.Kind, Path: in.Repository, Branch: in.BaseBranch}}}, d.refuse
}

func (d *stubProjects) changed(in any) (task.ProjectView, error) {
	d.roots = append(d.roots, in)
	return task.ViewOfProject(d.stored[0], nil), d.refuse
}

func (d *stubProjects) AddRoot(_ context.Context, in task.AddRootInput) (task.ProjectView, error) {
	return d.changed(in)
}

func (d *stubProjects) RemoveRoot(_ context.Context, in task.RootInput) (task.ProjectView, error) {
	return d.changed(in)
}

func (d *stubProjects) SetRoot(_ context.Context, in task.SetRootInput) (task.ProjectView, error) {
	return d.changed(in)
}

func (d *stubProjects) IsHost(_ context.Context, persona domain.PersonaID) bool {
	return !d.demoted && persona == "richard"
}

func (d *stubProjects) OwnerAsked(domain.PersonaID) bool { return !d.notAsked }

func shopProject(t *testing.T) domain.Project {
	t.Helper()
	name, err := domain.ParseName("Shop")
	require.NoError(t, err)
	repository, err := domain.ParseRepository("/home/me/dev/shop")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	shop, _ := domain.AddProject(shopID, name, domain.NewRepositoryRoot("shop", repository, branch), deskNow)
	return shop
}

func projectRig(t *testing.T) (*stubProjects, func(tool, args string) (string, bool)) {
	t.Helper()
	box, client, _ := toolboxRig(t)
	desk := &stubProjects{repositories: map[string]string{"/home/me/dev/site": "trunk"}, stored: []domain.Project{shopProject(t)}}
	box.WithProjects(desk)
	access, err := box.OpenPersona(t.Context(), "run-chat", &keeperPersona{})
	require.NoError(t, err)
	token := tokenOf(t, access)
	return desk, func(tool, args string) (string, bool) {
		_, body := call(client, token, tool, args)
		result := body["result"].(map[string]any)
		failed, _ := result["isError"].(bool)
		return result["content"].([]any)[0].(map[string]any)["text"].(string), failed
	}
}

func TestProjectAdd_SeesByItselfWhetherAPathIsARepositoryOrAFolder(t *testing.T) {
	for _, tc := range []struct {
		name, args, says string
		want             task.AddProjectInput
	}{
		{"a repository on its own branch", `{"path":"/home/me/dev/site"}`, "- home: /home/me/dev/site, a repository, branch trunk", task.AddProjectInput{Name: "site", Kind: "repository", Repository: "/home/me/dev/site", BaseBranch: "trunk"}},
		{"a repository on a given branch", `{"path":"/home/me/dev/site","name":"My site","branch":"next"}`, "Added the project My site (id p1)", task.AddProjectInput{Name: "My site", Kind: "repository", Repository: "/home/me/dev/site", BaseBranch: "next"}},
		{"a folder", `{"path":"/home/me/dev/recipes","name":" Recipes "}`, "- home: /home/me/dev/recipes, a plain folder", task.AddProjectInput{Name: "Recipes", Kind: "folder", Repository: "/home/me/dev/recipes"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			desk, use := projectRig(t)

			text, failed := use("project_add", tc.args)

			require.False(t, failed, text)
			require.Contains(t, text, tc.says)
			require.Equal(t, []task.AddProjectInput{tc.want}, desk.added)
		})
	}
}

func TestProjectChange_AddsRemovesAndMovesARootOfTheNamedProject(t *testing.T) {
	desk, use := projectRig(t)
	for _, args := range []string{
		`{"project":"shop","change":"add","path":"/home/me/dev/site"}`,
		`{"project":"shop","change":"remove","root":"site"}`,
		`{"project":"shop","change":"branch","root":"shop","branch":"next"}`,
	} {
		text, failed := use("project_change", args)
		require.False(t, failed, text)
		require.Contains(t, text, "Changed. The project is now Shop (id "+shopID+")\n- shop: /home/me/dev/shop, a repository, branch main")
	}
	require.Equal(t, []any{
		task.AddRootInput{ProjectID: shopID, Kind: "repository", Repository: "/home/me/dev/site", Branch: "trunk"},
		task.RootInput{ProjectID: shopID, Root: "site"},
		task.SetRootInput{ProjectID: shopID, Root: "shop", Branch: "next"},
	}, desk.roots)
}

func TestProjectTools_ARefusalSaysWhatIsWrongAndChangesNothing(t *testing.T) {
	desk, use := projectRig(t)
	for args, reason := range map[string]string{
		`{"project":"Shoop","change":"remove","root":"site"}`: `no project is named "Shoop": the projects are Shop`,
		`{"project":"","change":"remove","root":"site"}`:      "name the project",
		`{"project":"shop","change":"rename"}`:                "add, remove or branch",
		`{"project":"shop","change":"add"}`:                   "give the absolute path of a folder that exists",
	} {
		text, failed := use("project_change", args)
		require.True(t, failed, args)
		require.Contains(t, text, reason)
	}
	require.Empty(t, desk.roots)

	desk.refuse = &domain.ConflictError{Reason: "this folder is already the root notes of the project Notes"}
	text, failed := use("project_add", `{"path":"/home/me/dev/notes"}`)
	require.True(t, failed)
	require.Contains(t, text, "already the root notes of the project Notes")
}

func TestProjectTools_OnlyTheOwnersOwnMessageChangesAProjectAndOnlyWhileTheyAreTheHost(t *testing.T) {
	desk, use := projectRig(t)
	writes := map[string]string{"project_add": `{"path":"/home/me/dev/site"}`, "project_change": `{"project":"shop","change":"remove","root":"site"}`}
	desk.notAsked = true
	for tool, args := range writes {
		text, failed := use(tool, args)
		require.True(t, failed, tool)
		require.Contains(t, text, "did not start with the owner's own message")
	}
	text, failed := use("projects_read", `{}`)
	require.False(t, failed)
	require.Equal(t, "Shop (id "+shopID+")\n- shop: /home/me/dev/shop, a repository, branch main", text)

	desk.notAsked, desk.demoted = false, true
	writes["projects_read"] = `{}`
	for tool, args := range writes {
		text, failed := use(tool, args)
		require.True(t, failed, tool)
		require.Contains(t, text, "you are no longer the host")
	}
	require.Empty(t, desk.added)
	require.Empty(t, desk.roots)
}

func TestProjectsRead_SaysWhenThereAreNone(t *testing.T) {
	desk, use := projectRig(t)
	desk.stored = nil

	text, failed := use("projects_read", `{}`)

	require.False(t, failed)
	require.Equal(t, "There are no projects yet.", text)
}

func TestProjectTools_AreOnlyInTheHostsOwnChat(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithProjects(&stubProjects{})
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
			require.False(t, strings.HasPrefix(name, "project"), "%s offers %s", kind, name)
		}
	}
	require.Subset(t, toolNames(t, client, tokenOf(t, host)), []string{"projects_read", "project_add", "project_change"})
}
