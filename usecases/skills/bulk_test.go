package skills_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

type repoDownloader struct {
	mu      sync.Mutex
	answers map[string]domain.WebDownload
	asked   []string
}

func (d *repoDownloader) Download(_ context.Context, a domain.WebAddress, _ int, _ []string) (domain.WebDownload, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, a.String())
	return d.answers[a.String()], nil
}

func repoAddress(source string) string {
	return "https://codeload.github.com/" + source + "/tar.gz/" + commitA
}

func entryAt(t *testing.T, name, source, path string) domain.CatalogueSkill {
	t.Helper()
	return catalogueEntry(t, name, source, path)
}

func bulkRig(t *testing.T) (rig, *repoDownloader) {
	t.Helper()
	r := newRig(t)
	d := &repoDownloader{answers: map[string]domain.WebDownload{
		repoAddress("a/one"): {Status: 200, Data: archiveOf(t, commitA,
			file("one-"+commitA+"/ponytail/SKILL.md", md("ponytail", "Be lazy.", "v1")),
			file("one-"+commitA+"/karpathy/SKILL.md", md("karpathy-guidelines", "Be careful.", "v1")))},
		repoAddress("b/two"):   {Status: 200, Data: archiveOf(t, commitA, file("two-"+commitA+"/tdd/SKILL.md", md("tdd", "Test first.", "v1")))},
		repoAddress("c/grill"): {Status: 200, Data: archiveOf(t, commitA, file("grill-"+commitA+"/grilling/SKILL.md", md("grilling", "Grill.", "v1")))},
	}}
	r.svc.WithDownloader(d).WithCatalogue([]domain.CatalogueSkill{
		entryAt(t, "ponytail", "a/one", "ponytail"),
		entryAt(t, "karpathy-guidelines", "a/one", "karpathy"),
		entryAt(t, "tdd", "b/two", "tdd"),
		entryAt(t, "grilling", "c/grill", "grilling"),
	})
	return r, d
}

func names(items []skills.BulkItem) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Name.String()
	}
	return out
}

func TestPreviewRecommended_ReadsEachRepositoryOnceAndListsWhatIsLeftWithAReason(t *testing.T) {
	r, d := bulkRig(t)

	review, err := r.svc.PreviewRecommended(t.Context(), skills.RecommendScope{Kind: skills.ScopeRole, Role: domain.RoleBuilder})

	require.NoError(t, err)
	require.ElementsMatch(t, []string{"ponytail", "karpathy-guidelines", "tdd"}, names(review.Items))
	require.Len(t, d.asked, 2)
	require.Empty(t, review.Failed)
	require.Contains(t, review.Left, skills.BulkLeft{Name: "diagnosing-bugs", Reason: "not in the catalogue"})
	total := 0
	for _, item := range review.Items {
		require.NotEmpty(t, item.Hash)
		require.Equal(t, commitA, item.Commit)
		total += item.Size
	}
	require.Equal(t, total, review.Size)
	require.Empty(t, r.lib.placed)
	_, installed := r.lib.packages["ponytail"]
	require.False(t, installed)
}

func TestPreviewRecommended_TheFloorScopeCoversOnlyTheRolesOnTheFloor(t *testing.T) {
	r, _ := bulkRig(t)

	floor, err := r.svc.PreviewRecommended(t.Context(), skills.RecommendScope{Kind: skills.ScopeFloor})
	require.NoError(t, err)
	all, err := r.svc.PreviewRecommended(t.Context(), skills.RecommendScope{Kind: skills.ScopeAll})
	require.NoError(t, err)

	require.ElementsMatch(t, []string{"ponytail", "karpathy-guidelines", "tdd", "grilling"}, names(floor.Items))
	require.ElementsMatch(t, names(floor.Items), names(all.Items))
}

func TestPreviewRecommended_SkipsWhatIsInTheLibraryAndAnEntryWithNoPin(t *testing.T) {
	r, _ := bulkRig(t)
	r.lib.add(pkgOf(t, "ponytail", "Mine.", "mine"), domain.SkillInstalled)

	review, err := r.svc.PreviewRecommended(t.Context(), skills.RecommendScope{Kind: skills.ScopeRole, Role: domain.RoleBuilder})

	require.NoError(t, err)
	require.ElementsMatch(t, []string{"karpathy-guidelines", "tdd"}, names(review.Items))
	require.Contains(t, review.Left, skills.BulkLeft{Name: "ponytail", Reason: "already in the library"})
}

func TestPreviewRecommended_AFailedRepositoryFailsItsSkillsWithTheEngineSentenceAndTheRestGoOn(t *testing.T) {
	r, d := bulkRig(t)
	d.answers[repoAddress("b/two")] = domain.WebDownload{Status: 404}

	review, err := r.svc.PreviewRecommended(t.Context(), skills.RecommendScope{Kind: skills.ScopeRole, Role: domain.RoleBuilder})

	require.NoError(t, err)
	require.ElementsMatch(t, []string{"ponytail", "karpathy-guidelines"}, names(review.Items))
	require.Len(t, review.Failed, 1)
	require.Equal(t, domain.SkillID("tdd"), review.Failed[0].Name)
	require.Contains(t, review.Failed[0].Reason, "GitHub has no b/two")
}

func TestInstallRecommended_InstallsExactlyTheReviewedHashesAndARerunInstallsNothingMore(t *testing.T) {
	r, _ := bulkRig(t)
	scope := skills.RecommendScope{Kind: skills.ScopeRole, Role: domain.RoleBuilder}
	review, err := r.svc.PreviewRecommended(t.Context(), scope)
	require.NoError(t, err)
	hashes := map[domain.SkillID]string{}
	for _, item := range review.Items {
		hashes[item.Name] = item.Hash
	}

	first, err := r.svc.InstallRecommended(t.Context(), scope, hashes)
	require.NoError(t, err)
	second, err := r.svc.InstallRecommended(t.Context(), scope, hashes)
	require.NoError(t, err)

	require.Equal(t, []domain.SkillID{"karpathy-guidelines", "ponytail", "tdd"}, first.Installed)
	require.Empty(t, first.Failed)
	require.Empty(t, second.Installed)
	require.Equal(t, first.Installed, second.Already)
	require.Empty(t, second.Failed)
	require.Equal(t, "a/one", r.lib.origins["ponytail"].Source)
}

func TestInstallRecommended_AChangedUpstreamIsRefusedForThatSkillOnly(t *testing.T) {
	r, d := bulkRig(t)
	scope := skills.RecommendScope{Kind: skills.ScopeRole, Role: domain.RoleBuilder}
	review, err := r.svc.PreviewRecommended(t.Context(), scope)
	require.NoError(t, err)
	hashes := map[domain.SkillID]string{}
	for _, item := range review.Items {
		hashes[item.Name] = item.Hash
	}
	d.answers[repoAddress("b/two")] = domain.WebDownload{Status: 200, Data: archiveOf(t, commitA, file("two-"+commitA+"/tdd/SKILL.md", md("tdd", "Test first.", "v2")))}

	got, err := r.svc.InstallRecommended(t.Context(), scope, hashes)

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"karpathy-guidelines", "ponytail"}, got.Installed)
	require.Len(t, got.Failed, 1)
	require.Equal(t, domain.SkillID("tdd"), got.Failed[0].Name)
	require.Contains(t, got.Failed[0].Reason, "not what you reviewed")
	_, present := r.lib.packages["tdd"]
	require.False(t, present)
}

func TestInstallRecommended_ANameOutsideTheScopeIsRefusedAndNothingIsFetchedForIt(t *testing.T) {
	r, d := bulkRig(t)

	got, err := r.svc.InstallRecommended(t.Context(), skills.RecommendScope{Kind: skills.ScopeRole, Role: domain.RoleBuilder}, map[domain.SkillID]string{"grilling": "abc"})

	require.NoError(t, err)
	require.Empty(t, got.Installed)
	require.Len(t, got.Failed, 1)
	require.Empty(t, d.asked)
}

func TestPreviewRecommended_TheCatalogueScopeTakesEverySkillTheLibraryLacksWhateverTheRole(t *testing.T) {
	r, d := bulkRig(t)
	r.lib.add(pkgOf(t, "ponytail", "Mine.", "mine"), domain.SkillInstalled)

	review, err := r.svc.PreviewRecommended(t.Context(), skills.RecommendScope{Kind: skills.ScopeCatalogue})

	require.NoError(t, err)
	require.ElementsMatch(t, []string{"karpathy-guidelines", "tdd", "grilling"}, names(review.Items))
	require.Contains(t, review.Left, skills.BulkLeft{Name: "ponytail", Reason: "already in the library"})
	require.Len(t, d.asked, 3)
}

func TestInstallRecommended_TheCatalogueScopeInstallsTheReviewedSkillsAndRefusesOthers(t *testing.T) {
	r, _ := bulkRig(t)
	scope := skills.RecommendScope{Kind: skills.ScopeCatalogue}
	review, err := r.svc.PreviewRecommended(t.Context(), scope)
	require.NoError(t, err)
	hashes := map[domain.SkillID]string{}
	for _, item := range review.Items {
		hashes[item.Name] = item.Hash
	}
	hashes["nowhere"] = "abc"

	got, err := r.svc.InstallRecommended(t.Context(), scope, hashes)

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"grilling", "karpathy-guidelines", "ponytail", "tdd"}, got.Installed)
	require.Len(t, got.Failed, 1)
	require.Equal(t, domain.SkillID("nowhere"), got.Failed[0].Name)
}

func TestParseRecommendScope_RefusesAnUnknownScopeAndARoleWithoutAKnownName(t *testing.T) {
	_, err := skills.ParseRecommendScope("everyone", "")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = skills.ParseRecommendScope("role", "wizard")
	require.ErrorIs(t, err, domain.ErrInvalid)
	catalogue, err := skills.ParseRecommendScope("catalogue", "")
	require.NoError(t, err)
	require.Equal(t, skills.ScopeCatalogue, catalogue.Kind)
	got, err := skills.ParseRecommendScope("role", "qa")
	require.NoError(t, err)
	require.Equal(t, domain.RoleQA, got.Role)
}
