package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestPickProject_AnExactIDWinsAndANameThatFitsTwoIsRefusedWithTheirIDs(t *testing.T) {
	named := func(id domain.ProjectID, name string) domain.Project {
		parsed, err := domain.ParseName(name)
		require.NoError(t, err)
		return domain.RestoreProject(domain.ProjectSnapshot{ID: id, Name: parsed})
	}
	projects := []domain.Project{named("p2", "Shop"), named("p1", "shop"), named("p3", "Blog")}

	id, err := domain.PickProject(projects, "p2")
	require.NoError(t, err)
	require.Equal(t, domain.ProjectID("p2"), id)

	id, err = domain.PickProject(projects, "blog")
	require.NoError(t, err)
	require.Equal(t, domain.ProjectID("p3"), id)

	_, err = domain.PickProject(projects, "Shop")
	require.ErrorContains(t, err, `several projects are named "Shop": give one of the ids p1, p2`)

	_, err = domain.PickProject(nil, "Shop")
	require.ErrorContains(t, err, "there is no project yet")
}
