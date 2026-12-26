package run_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestStartIn_TheOwnersConversationIsToldWhereItsProjectsAreAfterItsSkillsAndMayChangeThemOnlyWhenAsked(t *testing.T) {
	r, _, _ := knowingRig(t)
	erlich, err := r.store.Get(t.Context(), "erlich")
	require.NoError(t, err)
	req := skilledRequest()
	req.Owner = true
	req.Task.Opening = "PROJECTS-SECTION"

	view, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, []string{"do the task\n\nSKILLS-SECTION " + view.ID + "\n\nPROJECTS-SECTION\n\nKNOWLEDGE-SECTION " + view.ID}, r.rt.last().sentTexts())
	require.Equal(t, "do the task", ownerSaidOf(t, r, view.ID), "the projects are never recorded as the owner's words")
	require.Equal(t, domain.SessionPrompt(erlich, domain.RunID(view.ID), nil, nil)+"\n\n"+domain.SessionToolsGuidance(nil)+"\n\n"+domain.BackgroundGuidance+"\n\n"+domain.ConversationGuidance, r.rt.last().spec.Prompt)
}

func TestStartIn_ARunThatIsNotTheOwnersConversationGetsNoConversationGuidance(t *testing.T) {
	r, _, _ := knowingRig(t)

	_, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.NoError(t, err)
	require.NotContains(t, r.rt.last().spec.Prompt, domain.ConversationGuidance)
}
