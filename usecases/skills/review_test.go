package skills_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

func TestSnapshot_AnInstalledSkillWithTheNameOfAShippedOneIsNeverOnByTheRolesDefault(t *testing.T) {
	r := newRig(t)
	r.lib.packages["change-safely"] = pkgOf(t, "change-safely", "mine", "mine")
	r.lib.sources["change-safely"] = domain.SkillInstalled

	snap, err := r.svc.Snapshot(t.Context())

	require.NoError(t, err)
	for _, p := range snap.Personas {
		require.NotContains(t, p.Enabled, domain.SkillID("change-safely"), p.ID)
	}
	for _, s := range snap.Skills {
		if s.ID() == "change-safely" {
			require.Empty(t, s.DefaultRoles)
			require.Empty(t, s.EnabledFor)
		}
	}
	offer, err := r.svc.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-1", "/d")
	require.NoError(t, err)
	for _, ref := range offer.Refs {
		require.NotEqual(t, domain.SkillID("change-safely"), ref.ID)
	}
}

func TestInstallSkill_ASkillInstalledUnderANameThatHadStaleChoicesInheritsNone(t *testing.T) {
	r := newRig(t)
	r.choices.value = domain.SkillChoices{}.With("dinesh", "my-skill", true).With("erlich", "my-skill", true).With("dinesh", "find-the-edge-cases", false)
	text := md("my-skill", "d", "b")
	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginText, Value: text})
	require.NoError(t, err)

	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: text}, Hash: review.Package.Hash()})

	require.NoError(t, err)
	_, chosen := r.choices.value.Choice("dinesh", "my-skill")
	require.False(t, chosen)
	_, chosen = r.choices.value.Choice("erlich", "my-skill")
	require.False(t, chosen)
	off, chosen := r.choices.value.Choice("dinesh", "find-the-edge-cases")
	require.True(t, chosen)
	require.False(t, off, "the choices about other skills are kept")
	snap, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	for _, s := range snap.Skills {
		if s.ID() == "my-skill" {
			require.Empty(t, s.EnabledFor)
		}
	}
}

func TestRestoreSkills_ASkillUpdatedSinceTheRunWasOfferedItIsPutBackAsItIsNow(t *testing.T) {
	r := newRig(t)
	offered := r.lib.packages["change-safely"].Ref()
	r.lib.packages["change-safely"] = pkgOf(t, "change-safely", "Use when you edit.", "UPDATED AFTER THE RUN STARTED")

	err := r.svc.RestoreSkills(t.Context(), []domain.OfferedSkill{offered, r.lib.packages["find-the-edge-cases"].Ref()}, "/d")

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"change-safely", "find-the-edge-cases"}, r.lib.placed["/d"])
}

type brokenLibrary struct {
	*fakeLibrary
	broken domain.SkillID
}

func (l brokenLibrary) Package(ctx context.Context, id domain.SkillID) (domain.SkillPackage, error) {
	if id == l.broken {
		return domain.SkillPackage{}, errors.New("unreadable")
	}
	return l.fakeLibrary.Package(ctx, id)
}

func TestOfferSkills_OneSkillThatCannotBeReadIsLeftOutAndTheRestAreOffered(t *testing.T) {
	r := newRig(t)
	svc := skills.New(brokenLibrary{r.lib, "change-safely"}, r.choices, fakePeople{floor: []skills.Person{{ID: "dinesh", Name: "Dinesh", Role: domain.RoleBuilder}}}, func() time.Time { return at })

	offer, err := svc.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-1", "/d")

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"find-the-edge-cases"}, r.lib.placed["/d"])
	require.Len(t, offer.Refs, 1)
}

func TestRestoreSkills_OneSkillThatCannotBeReadIsLeftOutAndTheRestArePutBack(t *testing.T) {
	r := newRig(t)
	svc := skills.New(brokenLibrary{r.lib, "change-safely"}, r.choices, fakePeople{}, func() time.Time { return at })

	err := svc.RestoreSkills(t.Context(), []domain.OfferedSkill{r.lib.packages["change-safely"].Ref(), r.lib.packages["find-the-edge-cases"].Ref()}, "/d")

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"find-the-edge-cases"}, r.lib.placed["/d"])
}

func TestDamagedSkill_IsListedWithItsReasonCanBeRemovedAndIsNeverOfferedOrSwitchedOn(t *testing.T) {
	r := newRig(t)
	r.lib.damaged = []skills.Entry{{Source: domain.SkillInstalled, Damaged: "its files no longer make a skill", DamagedID: "broken-one"}}

	snap, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	var found bool
	for _, s := range snap.Skills {
		if s.ID() == "broken-one" {
			found = true
			require.Equal(t, "its files no longer make a skill", s.Damaged)
			require.Empty(t, s.EnabledFor)
		}
	}
	require.True(t, found)

	_, err = r.svc.SetSkillEnabled(t.Context(), "dinesh", "broken-one", true)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "is damaged")
	_, err = r.svc.Detail(t.Context(), "broken-one")
	require.ErrorIs(t, err, domain.ErrConflict)

	require.NoError(t, r.svc.RemoveSkill(t.Context(), "broken-one"))
	require.Equal(t, []string{"broken-one"}, r.lib.removed)
}
