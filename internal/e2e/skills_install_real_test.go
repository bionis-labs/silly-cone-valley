package e2e_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
	"github.com/bionis-labs/silly-cone-valley/drivers/webfetch"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

const realNetworkGate = "SCV_E2E_REAL_NETWORK"

type noPeople struct{}

func (noPeople) Floor(context.Context) ([]skills.Person, error) { return nil, nil }
func (noPeople) Known(_ context.Context, id domain.PersonaID) (skills.Person, error) {
	return skills.Person{}, domain.NotFound("persona", id)
}

func TestSkillsInstallReal_GrillingAtItsCatalogueCommitHasTheHashOfTheSameFilesReadFromRawGithub(t *testing.T) {
	t.Parallel()
	if os.Getenv(realNetworkGate) != "1" {
		t.Skipf("set %s=1 to fetch mattpocock/skills from GitHub", realNetworkGate)
	}
	catalogue, err := skillfs.Catalogue()
	require.NoError(t, err)
	now := func() time.Time { return time.Now() }
	log := slog.New(slog.DiscardHandler)
	dir := filepath.Join(t.TempDir(), "skills")
	fetcher := webfetch.New(webfetch.Network{})
	svc := skills.New(skillfs.New(dir, skillfs.Shipped(), now, log), skillfs.NewChoices(dir, now, log), noPeople{}, now).WithFetcher(fetcher).WithDownloader(fetcher).WithCatalogue(catalogue)
	require.NoError(t, svc.Start(t.Context()))

	review, err := svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"})
	require.NoError(t, err)
	require.Equal(t, domain.SkillID("grilling"), review.Package.ID())
	require.Equal(t, "1fffdf0c54d934d4cde43044cdf7477ec5284dfd", review.Origin.Commit)

	base := "https://raw.githubusercontent.com/mattpocock/skills/" + review.Origin.Commit + "/skills/productivity/grilling/"
	var files []domain.SkillFileData
	for _, name := range []string{"SKILL.md", "agents/openai.yaml"} {
		resp, err := http.Get(base + name)
		require.NoError(t, err)
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, name)
		files = append(files, domain.SkillFileData{Path: name, Data: data})
	}
	same, err := domain.ParseSkillIn("grilling", files)
	require.NoError(t, err)
	require.Equal(t, same.Hash(), review.Package.Hash())

	entry, err := svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"}, Hash: review.Package.Hash()})
	require.NoError(t, err)
	require.Equal(t, "catalogue", entry.Origin.Kind)
}

func TestSkillsInstallReal_EveryCatalogueSkillExtractsAndParsesAtItsPinnedCommit(t *testing.T) {
	t.Parallel()
	if os.Getenv(realNetworkGate) != "1" {
		t.Skipf("set %s=1 to fetch every catalogue repository from GitHub", realNetworkGate)
	}
	catalogue, err := skillfs.Catalogue()
	require.NoError(t, err)
	fetcher := webfetch.New(webfetch.Network{})
	archives := map[string][]byte{}
	var problems []string
	for _, entry := range catalogue {
		ref := entry.Ref
		key := ref.Source() + "@" + ref.Commit()
		if _, ok := archives[key]; !ok {
			gh, err := domain.ParseGithubSkill(ref.Source(), "", ref.Commit())
			require.NoError(t, err)
			address, err := gh.ArchiveAddress()
			require.NoError(t, err)
			got, err := fetcher.Download(t.Context(), address, skills.MaxArchiveBytes, domain.SkillArchiveHosts)
			if err != nil || got.Status != http.StatusOK {
				problems = append(problems, fmt.Sprintf("%s: download: %v (status %d)", key, err, got.Status))
			}
			archives[key] = got.Data
		}
		if archives[key] == nil {
			continue
		}
		extracted, err := skills.ExtractSkill(archives[key], ref.Path())
		if err != nil {
			problems = append(problems, ref.Name().String()+": "+err.Error())
			continue
		}
		require.Equal(t, ref.Commit(), extracted.Commit, ref.Name())
		pkg, err := domain.ParseSkillIn(ref.Name().String(), extracted.Files)
		switch {
		case err != nil:
			problems = append(problems, ref.Name().String()+": "+err.Error())
		case pkg.ID() != ref.Name():
			problems = append(problems, ref.Name().String()+": calls itself "+pkg.ID().String())
		}
	}
	require.Empty(t, problems, "catalogue skills a limit of the library refuses")
}

func TestSkillsInstallReal_AllRecommendedForARoleIsReviewedThenInstalledOnlyInTheLibraryAndARerunAddsNothing(t *testing.T) {
	t.Parallel()
	if os.Getenv(realNetworkGate) != "1" {
		t.Skipf("set %s=1 to fetch the recommended skills of the builder role from GitHub", realNetworkGate)
	}
	catalogue, err := skillfs.Catalogue()
	require.NoError(t, err)
	now := func() time.Time { return time.Now() }
	log := slog.New(slog.DiscardHandler)
	root := t.TempDir()
	dir := filepath.Join(root, "skills")
	home := filepath.Join(root, "home")
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755))
	fetcher := webfetch.New(webfetch.Network{})
	svc := skills.New(skillfs.New(dir, skillfs.Shipped(), now, log), skillfs.NewChoices(dir, now, log), noPeople{}, now).WithFetcher(fetcher).WithDownloader(fetcher).WithCatalogue(catalogue)
	require.NoError(t, svc.Start(t.Context()))
	scope := skills.RecommendScope{Kind: skills.ScopeRole, Role: domain.RoleBuilder}

	review, err := svc.PreviewRecommended(t.Context(), scope)
	require.NoError(t, err)
	require.NotEmpty(t, review.Items)
	require.Empty(t, review.Failed)
	before, err := os.ReadDir(filepath.Join(dir, "installed"))
	require.NoError(t, err)
	require.Empty(t, before, "a review writes nothing")
	hashes := map[domain.SkillID]string{}
	for _, item := range review.Items {
		hashes[item.Name] = item.Hash
	}

	first, err := svc.InstallRecommended(t.Context(), scope, hashes)
	require.NoError(t, err)
	second, err := svc.InstallRecommended(t.Context(), scope, hashes)
	require.NoError(t, err)

	require.Len(t, first.Installed, len(review.Items))
	require.Empty(t, first.Failed)
	require.Empty(t, second.Installed)
	require.Len(t, second.Already, len(review.Items))
	for _, name := range first.Installed {
		require.DirExists(t, filepath.Join(dir, "installed", name.String()))
	}
	owners, err := os.ReadDir(filepath.Join(home, ".claude", "skills"))
	require.NoError(t, err)
	require.Empty(t, owners)
	t.Logf("installed %d skills, %d KB reviewed", len(first.Installed), review.Size/1024)
}
