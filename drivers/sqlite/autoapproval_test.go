package sqlite_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
)

func TestStore_AFreshInstallStartsWithAutoApprovalOn(t *testing.T) {
	s := open(t, newPath(t))

	project := addedProject(t, s, "Fresh")

	stored, err := s.GetProject(t.Context(), project.ID())
	require.NoError(t, err)
	require.True(t, stored.AutoApproval().On())
}

func addedProject(t *testing.T, s *sqlite.Store, label string) domain.Project {
	t.Helper()
	name, err := domain.ParseName(label)
	require.NoError(t, err)
	repository, err := domain.ParseRepository("/data/" + strings.ToLower(label))
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	id, err := domain.ParseProjectID("7d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	require.NoError(t, err)
	project, events := domain.AddProject(id, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), time.Now())
	require.NoError(t, s.SaveProject(t.Context(), project, events...))
	return project
}

func TestStore_AProjectsHoldSurvivesAReopenAndItsEventKeepsAHoldOfNone(t *testing.T) {
	path := newPath(t)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	project := addedProject(t, first, "Held")
	settings, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: true, MaxItems: 3, MaxSize: "S", Kinds: []string{"code"}, HoldSeconds: 0})
	require.NoError(t, err)
	changed, events := project.SetAutoApproval(settings, time.Now())
	require.NoError(t, first.SaveProject(t.Context(), changed, events...))
	require.NoError(t, first.Close())

	reopened := open(t, path)
	stored, err := reopened.GetProject(t.Context(), project.ID())
	require.NoError(t, err)
	entries, err := reopened.After(t.Context(), 0, 10)
	require.NoError(t, err)

	require.Equal(t, time.Duration(0), stored.AutoApproval().Hold())
	last := entries[len(entries)-1].Event.(domain.ProjectAutoApprovalSet)
	require.Equal(t, 0, last.Settings.HoldSeconds, "a hold of none is kept as none, not read as the old two minutes")
}
