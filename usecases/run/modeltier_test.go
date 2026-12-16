package run_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var tierTable = domain.ModelTable{
	Host:     domain.ModelSetting{Model: "opus"},
	Builder:  domain.ModelSetting{Model: "sonnet"},
	Reviewer: domain.ModelSetting{Model: "opus"},
	Fast:     domain.ModelSetting{Model: "haiku-fast"},
	Deep:     domain.ModelSetting{Model: "opus-deep"},
}

func tierRig(t *testing.T, tier domain.ModelTier) *rig {
	t.Helper()
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{Models: tierTable} }})
	erlich, err := r.store.Get(t.Context(), "erlich")
	require.NoError(t, err)
	tiered, _, err := erlich.SetModel(tier, domain.Model{}, time.Now())
	require.NoError(t, err)
	require.NoError(t, r.store.Save(t.Context(), tiered))
	return r
}

func startedModel(t *testing.T, r *rig, task run.TaskRun) string {
	t.Helper()
	req := startRequest()
	req.Task = task
	_, err := r.svc.StartIn(t.Context(), req)
	require.NoError(t, err)
	return r.rt.last().spec.Model
}

func TestStartIn_ThePersonasTierReplacesTheModelTheCallerPlannedForThatPersonasRuns(t *testing.T) {
	deep := tierRig(t, domain.ModelTierDeep)
	fast := tierRig(t, domain.ModelTierFast)
	none := tierRig(t, domain.ModelTierNone)

	require.Equal(t, "opus-deep", startedModel(t, deep, run.TaskRun{Model: "sonnet"}))
	require.Equal(t, "haiku-fast", startedModel(t, fast, run.TaskRun{Model: "opus"}))
	require.Equal(t, "sonnet", startedModel(t, none, run.TaskRun{Model: "sonnet"}), "no tier keeps the planned model")
}

func TestStartIn_APinnedModelIsTheEnginesOwnChoiceAndNoTierChangesIt(t *testing.T) {
	r := tierRig(t, domain.ModelTierDeep)

	require.Equal(t, "haiku", startedModel(t, r, run.TaskRun{Model: "haiku", ModelPinned: true}))
}

func TestStart_AnOwnersConversationRunFollowsThePersonasTier(t *testing.T) {
	r := tierRig(t, domain.ModelTierFast)

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello", Model: "opus"})

	require.NoError(t, err)
	require.Equal(t, "haiku-fast", r.rt.last().spec.Model)
}

func TestStartIn_ATierOfAnotherPersonaDoesNotLeakIntoThisOne(t *testing.T) {
	r := tierRig(t, domain.ModelTierDeep)
	req := startRequest()
	req.PersonaID = "richard"
	req.Task.Model = "sonnet"

	_, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, "sonnet", r.rt.last().spec.Model)
}
