package httpapi_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
)

func skillArchive(t *testing.T, commit string, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zipped := gzip.NewWriter(&buf)
	w := tar.NewWriter(zipped)
	require.NoError(t, w.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": commit}}))
	for name, data := range files {
		require.NoError(t, w.WriteHeader(&tar.Header{Name: "repo-" + commit + "/" + name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(data))}))
		_, err := w.Write([]byte(data))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	require.NoError(t, zipped.Close())
	return buf.Bytes()
}

func catalogueGrilling(t *testing.T) (source, path, commit string) {
	t.Helper()
	catalogue, err := skillfs.Catalogue()
	require.NoError(t, err)
	for _, c := range catalogue {
		if c.Ref.Name() == "grilling" {
			return c.Ref.Source(), c.Ref.Path(), c.Ref.Commit()
		}
	}
	t.Fatal("the catalogue has no grilling")
	return "", "", ""
}

type installedReview struct {
	Result struct {
		Commit string   `json:"commit"`
		Choose []string `json:"choose"`
		Skill  *struct {
			skillShape
		} `json:"skill"`
	} `json:"result"`
}

func TestSkills_ACatalogueSkillIsReviewedThenInstalledWithItsSourceAndCommitInTheSnapshot(t *testing.T) {
	h := start(t)
	h.login(t)
	source, path, commit := catalogueGrilling(t)
	h.skills.loader.answer = domain.WebDownload{Status: 200, Data: skillArchive(t, commit, map[string]string{path + "/SKILL.md": skillText("grilling", "Use when grilling.", "ask")})}

	review := decode[installedReview](t, h.command(t, "c1", skillCommand("skill.preview", map[string]any{"catalogue": "grilling"})))

	require.Equal(t, commit, review.Result.Commit)
	require.Equal(t, "https://codeload.github.com/"+source+"/tar.gz/"+commit, h.skills.loader.asked[0].String())
	denied := h.command(t, "c2", skillCommand("skill.install", map[string]any{"catalogue": "grilling", "hash": "0000"}))
	require.Equal(t, http.StatusConflict, denied.StatusCode)
	ok := h.command(t, "c3", skillCommand("skill.install", map[string]any{"catalogue": "grilling", "hash": review.Result.Skill.Hash}))
	require.Equal(t, http.StatusOK, ok.StatusCode)

	var installed skillShape
	for _, s := range h.skillList(t).Skills {
		if s.ID == "grilling" {
			installed = s
		}
	}
	require.Equal(t, "installed", installed.Source)
	require.Equal(t, "catalogue", installed.Origin.Kind)
	require.Equal(t, source, installed.Origin.Source)
	require.Equal(t, path, installed.Origin.Path)
	require.Equal(t, commit, installed.Origin.Commit)
	require.True(t, h.skillList(t).Catalogue[indexOfCatalogue(t, h.skillList(t), "grilling")].Installed)
}

func indexOfCatalogue(t *testing.T, list skillsShape, name string) int {
	t.Helper()
	for i, c := range list.Catalogue {
		if c.Name == name {
			return i
		}
	}
	t.Fatalf("no %s in the catalogue", name)
	return -1
}

func TestSkills_AGithubAddressListsTheSkillsOfARepositoryThenReviewsTheOnePicked(t *testing.T) {
	h := start(t)
	h.login(t)
	commit := "0123456789abcdef0123456789abcdef01234567"
	h.skills.loader.answer = domain.WebDownload{Status: 200, Data: skillArchive(t, commit, map[string]string{
		"skills/a/SKILL.md": skillText("a-skill", "d", "a"), "skills/b/SKILL.md": skillText("b-skill", "d", "b"),
	})}

	listing := decode[installedReview](t, h.command(t, "g1", skillCommand("skill.preview", map[string]any{"github": map[string]any{"source": "owner/repo"}})))
	require.Equal(t, []string{"skills/a", "skills/b"}, listing.Result.Choose)
	require.Nil(t, listing.Result.Skill)

	picked := decode[installedReview](t, h.command(t, "g2", skillCommand("skill.preview", map[string]any{"github": map[string]any{"source": "owner/repo", "path": "skills/b"}})))
	require.Equal(t, commit, picked.Result.Commit)
	require.Equal(t, "b-skill", picked.Result.Skill.ID)
	require.Equal(t, "github", picked.Result.Skill.Origin.Kind)
	require.Equal(t, "https://codeload.github.com/owner/repo/tar.gz/HEAD", h.skills.loader.asked[1].String())
}

func TestSkills_ASourceIsOneOfTheFourAndAGithubAddressIsValidated(t *testing.T) {
	h := start(t)
	h.login(t)
	for key, payload := range map[string]map[string]any{
		"none":      {},
		"two":       {"catalogue": "grilling", "source": "text", "value": "x"},
		"bad repo":  {"github": map[string]any{"source": "not a repo"}},
		"bad path":  {"github": map[string]any{"source": "a/b", "path": "../x"}},
		"unknown":   {"catalogue": "no-such-skill-anywhere"},
		"bad field": {"github": map[string]any{"source": "a/b", "branch": "main"}},
	} {
		resp := h.command(t, "v-"+key[:2]+key[len(key)-1:], skillCommand("skill.preview", payload))

		require.GreaterOrEqual(t, resp.StatusCode, 400, key)
	}
	require.Empty(t, h.skills.loader.asked)
}

func TestSkills_TheSkillsOfThisComputerAreListedByNameAndCopiedOnlyAfterAReview(t *testing.T) {
	h := start(t)
	h.login(t)
	claude := filepath.Join(h.skills.home, ".claude", "skills")
	agents := filepath.Join(h.skills.home, ".agents", "skills")
	require.NoError(t, os.MkdirAll(claude, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(agents, "mine"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(agents, "mine", "SKILL.md"), []byte(skillText("mine", "Use mine.", "body")), 0o644))
	require.NoError(t, os.Symlink(filepath.Join("..", "..", ".agents", "skills", "mine"), filepath.Join(claude, "mine")))
	require.NoError(t, os.Symlink(filepath.Join("..", "..", ".agents", "skills", "gone"), filepath.Join(claude, "gone")))
	require.NoError(t, os.MkdirAll(filepath.Join(claude, "grilling"), 0o755))

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/skills/global", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	got := decode[struct {
		Skills []struct {
			Name        string `json:"name"`
			Damaged     string `json:"damaged"`
			InLibrary   bool   `json:"in_library"`
			InCatalogue bool   `json:"in_catalogue"`
		} `json:"skills"`
	}](t, resp)
	names := map[string]bool{}
	for _, s := range got.Skills {
		names[s.Name] = s.Damaged != ""
		if s.Name == "grilling" {
			require.True(t, s.InCatalogue)
		}
	}
	require.Equal(t, map[string]bool{"mine": false, "gone": true, "grilling": false}, names)

	review := decode[installedReview](t, h.command(t, "k1", skillCommand("skill.copy_global", map[string]any{"name": "mine"})))
	require.Equal(t, "mine", review.Result.Skill.ID)
	require.Equal(t, "global", review.Result.Skill.Origin.Kind)
	require.NoDirExists(t, filepath.Join(h.skills.dir, "installed", "mine"))
	require.Equal(t, http.StatusBadRequest, h.command(t, "k2", skillCommand("skill.copy_global", map[string]any{"name": "gone", "hash": "abc"})).StatusCode)
	require.Equal(t, http.StatusOK, h.command(t, "k3", skillCommand("skill.copy_global", map[string]any{"name": "mine", "hash": review.Result.Skill.Hash})).StatusCode)
	require.DirExists(t, filepath.Join(h.skills.dir, "installed", "mine"))
	require.FileExists(t, filepath.Join(agents, "mine", "SKILL.md"), "the owner's own folder is untouched")
}

type bulkReviewShape struct {
	Result struct {
		Items []struct {
			Name string `json:"name"`
			Hash string `json:"hash"`
		} `json:"items"`
		Failed []struct {
			Name   string `json:"name"`
			Reason string `json:"reason"`
		} `json:"failed"`
		Left []struct {
			Name   string `json:"name"`
			Reason string `json:"reason"`
		} `json:"left"`
	} `json:"result"`
}

func TestSkills_RecommendedSkillsAreReviewedAsOneListThenInstalledByTheirReviewedHashes(t *testing.T) {
	h := start(t)
	h.login(t)
	_, path, commit := catalogueGrilling(t)
	h.skills.loader.answer = domain.WebDownload{Status: 200, Data: skillArchive(t, commit, map[string]string{path + "/SKILL.md": skillText("grilling", "Use when grilling.", "ask")})}

	review := decode[bulkReviewShape](t, h.command(t, "b1", skillCommand("skill.preview_recommended", map[string]any{"scope": "role", "role": "host"})))

	require.Len(t, review.Result.Items, 1)
	require.Equal(t, "grilling", review.Result.Items[0].Name)
	require.NotEmpty(t, review.Result.Failed)
	require.NoDirExists(t, filepath.Join(h.skills.dir, "installed", "grilling"))

	hashes := map[string]string{"grilling": review.Result.Items[0].Hash}
	done := decode[struct {
		Result struct {
			Installed []string `json:"installed"`
			Failed    []any    `json:"failed"`
		} `json:"result"`
	}](t, h.command(t, "b2", skillCommand("skill.install_recommended", map[string]any{"scope": "role", "role": "host", "hashes": hashes})))
	require.Equal(t, []string{"grilling"}, done.Result.Installed)
	require.Empty(t, done.Result.Failed)
	require.DirExists(t, filepath.Join(h.skills.dir, "installed", "grilling"))

	progress := decode[struct {
		Phase string `json:"phase"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/skills/bulk", "", nil))
	require.Equal(t, "idle", progress.Phase)
	require.GreaterOrEqual(t, h.command(t, "b3", skillCommand("skill.preview_recommended", map[string]any{"scope": "role", "role": "wizard"})).StatusCode, 400)
}
