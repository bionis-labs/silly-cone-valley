package skills_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type fakeOwner struct {
	dir   string
	names []string
}

func (o fakeOwner) Dir() string { return o.dir }

func (o fakeOwner) Names(context.Context) ([]string, error) { return o.names, nil }

func userRunCatalogue(t *testing.T, name string) []domain.CatalogueSkill {
	t.Helper()
	ref, err := domain.ParseSkillRef(name, "owner/repo", ".", strings.Repeat("a", 40))
	require.NoError(t, err)
	entry, err := domain.NewCatalogueSkill(ref, true, "does a thing")
	require.NoError(t, err)
	return []domain.CatalogueSkill{entry}
}

func TestOfferSkills_ARecommendedSkillTheOwnerHasStaysOnWithItsPathAndIsNotCopied(t *testing.T) {
	r := newRig(t)
	owner := fakeOwner{dir: "/home/u/.claude/skills", names: []string{"ponytail", "grilling", "change-safely", "Odd \"name\""}}
	svc := r.svc.WithOwnerSkills(owner).WithCatalogue(userRunCatalogue(t, "ponytail"))

	offer, err := svc.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-3", "/d")

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"find-the-edge-cases"}, r.lib.placed["/d"], "a name the owner has is never copied")
	require.Equal(t, []string{"Odd \"name\"", "grilling"}, offer.Hidden)
	require.Contains(t, offer.Section, "\n- change-safely\n")
	require.Contains(t, offer.Section, "\n- ponytail: /home/u/.claude/skills/ponytail/SKILL.md\n")
	require.Contains(t, offer.Section, "\n- find-the-edge-cases\n")
	require.NotContains(t, offer.Section, "grilling")
}

func TestOfferSkills_AUserRunSkillOfTheLibraryIsNamedWithThePathOfTheRunsCopy(t *testing.T) {
	r := newRig(t)
	pkg, err := domain.ParseSkillIn("", []domain.SkillFileData{{Path: "SKILL.md", Data: []byte("---\nname: manual-only\ndescription: d\ndisable-model-invocation: true\n---\nbody")}})
	require.NoError(t, err)
	r.lib.add(pkg, domain.SkillInstalled)
	_, err = r.svc.SetSkillEnabled(t.Context(), "dinesh", "manual-only", true)
	require.NoError(t, err)

	offer, err := r.svc.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-4", "/runs/run-4")

	require.NoError(t, err)
	require.Contains(t, offer.Section, "\n- manual-only: /runs/run-4/.claude/skills/manual-only/SKILL.md\n")
}

func TestOfferSkills_ForARuntimeWithNoSkillToolEverySkillIsNamedWithAPath(t *testing.T) {
	r := newRig(t)
	pkg, err := domain.ParseSkillIn("", []domain.SkillFileData{{Path: "SKILL.md", Data: []byte("---\nname: plain-skill\ndescription: d\n---\nbody")}})
	require.NoError(t, err)
	r.lib.add(pkg, domain.SkillInstalled)
	_, err = r.svc.SetSkillEnabled(t.Context(), "dinesh", "plain-skill", true)
	require.NoError(t, err)

	offer, err := r.svc.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-4", "/runs/run-4", domain.SkillsByPath)

	require.NoError(t, err)
	require.Contains(t, offer.Section, "\n- plain-skill: /runs/run-4/.claude/skills/plain-skill/SKILL.md\n")
}

func TestOfferSkills_AGlobalSkillOffTheListIsHiddenAndNamedNowhere(t *testing.T) {
	r := newRig(t)
	svc := r.svc.WithOwnerSkills(fakeOwner{dir: "/o", names: []string{"grilling"}})

	offer, err := svc.OfferSkills(t.Context(), "gilfoyle", domain.RoleReviewer, "run-5", "/d")
	require.NoError(t, err)
	hidden, err := svc.HiddenSkills(t.Context(), "gilfoyle", domain.RoleReviewer)

	require.NoError(t, err)
	require.Equal(t, []string{"grilling"}, offer.Hidden)
	require.Equal(t, offer.Hidden, hidden, "a resume hides the same names")
	require.NotContains(t, offer.Section, "grilling")
}
