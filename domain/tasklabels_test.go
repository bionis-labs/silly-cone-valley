package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseTaskLabels_EveryFieldIsOptional(t *testing.T) {
	labels, err := domain.ParseTaskLabels(domain.TaskLabelsInput{})

	require.NoError(t, err)
	require.Equal(t, domain.TaskLabels{}, labels)
}

func TestParseTaskLabels_AcceptsTheClosedSetsAndAPersonaId(t *testing.T) {
	for _, workType := range domain.WorkTypes() {
		labels, err := domain.ParseTaskLabels(domain.TaskLabelsInput{WorkType: " " + string(workType) + " ", Owner: " erlich ", Size: "xl"})

		require.NoError(t, err, workType)
		require.Equal(t, workType, labels.WorkType())
		require.Equal(t, domain.PersonaID("erlich"), labels.Owner())
		require.Equal(t, domain.SizeXL, labels.Size())
	}
	require.Equal(t, []domain.WorkType{"feature", "fix", "refactor", "tests", "chore", "spike"}, domain.WorkTypes())
}

func TestParseTaskLabels_RefusesWhatIsOutsideTheSets(t *testing.T) {
	cases := map[string]domain.TaskLabelsInput{
		"a work type that is not listed":         {WorkType: "party"},
		"a kind is not a work type":              {WorkType: "code"},
		"docs is a kind of task, not a type":     {WorkType: "docs"},
		"research is a kind of task, not a type": {WorkType: "research"},
		"document is a kind of task, not a type": {WorkType: "document"},
		"a size beyond XL":                       {Size: "XXL"},
		"a size in words":                        {Size: "big"},
		"an owner with spaces inside":            {Owner: "big head"},
		"an owner in capitals":                   {Owner: "Erlich"},
	}
	for name, in := range cases {
		_, err := domain.ParseTaskLabels(in)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestParseSize_TheSizeOfAPlanStaysSToLWhileATaskMayAlsoBeXL(t *testing.T) {
	_, err := domain.ParseSize("XL")
	require.ErrorIs(t, err, domain.ErrInvalid)

	size, err := domain.ParseTaskSize("XL")
	require.NoError(t, err)
	require.Equal(t, domain.SizeXL, size)

	for _, in := range []string{"S", "m", " L "} {
		planned, err := domain.ParseSize(in)
		require.NoError(t, err)
		sized, err := domain.ParseTaskSize(in)
		require.NoError(t, err)
		require.Equal(t, planned, sized)
	}
}

func TestCreateLabelledTask_CarriesTheLabelsOnTheTaskAndTheEvent(t *testing.T) {
	labels, err := domain.ParseTaskLabels(domain.TaskLabelsInput{WorkType: "fix", Owner: "dinesh", Size: "L"})
	require.NoError(t, err)

	task, events := domain.CreateLabelledTask(taskID(t), projectOf(t), goodContract(t), labels, at)

	require.Equal(t, domain.WorkFix, task.WorkType())
	require.Equal(t, domain.PersonaID("dinesh"), task.Owner())
	require.Equal(t, domain.SizeL, task.Size())
	require.Equal(t, domain.TaskStateDraft, task.State())
	require.Len(t, events, 1)
	created, ok := events[0].(domain.TaskCreated)
	require.True(t, ok)
	require.Equal(t, domain.WorkFix, created.WorkType)
	require.Equal(t, domain.PersonaID("dinesh"), created.Owner)
	require.Equal(t, domain.SizeL, created.Size)
}

func TestCreateTask_WithoutLabelsLeavesThemEmpty(t *testing.T) {
	task, events := domain.CreateTask(taskID(t), projectOf(t), goodContract(t), at)

	require.Empty(t, task.WorkType())
	require.Empty(t, task.Owner())
	require.Empty(t, task.Size())
	created, ok := events[0].(domain.TaskCreated)
	require.True(t, ok)
	require.Empty(t, created.WorkType)
	require.Empty(t, created.Owner)
	require.Empty(t, created.Size)
}

func TestRestoreTask_ALabelledSingleTaskSurvivesItsSnapshotAndEveryLaterStep(t *testing.T) {
	labels, err := domain.ParseTaskLabels(domain.TaskLabelsInput{WorkType: "refactor", Owner: "jared", Size: "XL"})
	require.NoError(t, err)
	task, _ := domain.CreateLabelledTask(taskID(t), projectOf(t), goodContract(t), labels, at)

	restored, err := domain.RestoreTask(task.Snapshot())
	require.NoError(t, err)
	require.Equal(t, task.Snapshot(), restored.Snapshot())

	ready, _, err := restored.MakeReady(at)
	require.NoError(t, err)
	require.Equal(t, domain.WorkRefactor, ready.WorkType())
	require.Equal(t, domain.SizeXL, ready.Size())
	require.Equal(t, domain.PersonaID("jared"), ready.Owner())
}
