package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestProjectsSection_NamesEveryProjectWithEachRootsFolderAndBranchBetweenMarkersWithTheRunsID(t *testing.T) {
	shopRepo, err := domain.ParseRepository("/home/me/shop")
	require.NoError(t, err)
	webRepo, err := domain.ParseRepository("/home/me/shop-web")
	require.NoError(t, err)
	notesFolder, err := domain.ParseRepository("/home/me/notes")
	require.NoError(t, err)
	main, err := domain.ParseBranch("main")
	require.NoError(t, err)
	trunk, err := domain.ParseBranch("trunk")
	require.NoError(t, err)
	shopName, err := domain.ParseName("Shop")
	require.NoError(t, err)
	notesName, err := domain.ParseName("Notes")
	require.NoError(t, err)
	shop, _ := domain.AddProject("p1", shopName, domain.NewRepositoryRoot("shop", shopRepo, main), at)
	shop, _, err = shop.AddRoot(domain.NewRepositoryRoot("web", webRepo, trunk), at)
	require.NoError(t, err)
	notes, _ := domain.AddProject("p2", notesName, domain.NewFolderRoot("notes", notesFolder), at)

	section := domain.ProjectsSection("run-1", []domain.Project{shop, notes})

	require.Equal(t, "===== PROJECTS run-1 BEGIN =====\n"+
		"The owner's projects, with the folder of each root (the engine writes this list):\n"+
		"- Shop: shop at /home/me/shop, branch main; web at /home/me/shop-web, branch trunk\n"+
		"- Notes: notes at /home/me/notes, a folder\n"+
		"===== PROJECTS run-1 END =====", section)
	require.Empty(t, domain.ProjectsSection("run-1", nil), "an owner with no project gets no section")
}

func TestConversationGuidance_LetsAChatChangeAProjectOnlyWhenTheOwnerAsksAndSaysWhatSuchAChangeLacks(t *testing.T) {
	require.Contains(t, domain.ConversationGuidance, "read the owner's projects and run read-only commands")
	require.Contains(t, domain.ConversationGuidance, "Change a project's files only when the owner asks you to in so many words")
	require.Contains(t, domain.ConversationGuidance, "no branch, no review and no push card")
}
