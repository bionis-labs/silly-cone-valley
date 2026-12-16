package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestCheckDiff_AProtectedTextFileThatBecameBinaryIsFullyGutted(t *testing.T) {
	got := domain.CheckDiff(guard(t), nil, "", []domain.FileChange{{Path: "a_test.go", Kind: domain.ChangeModified, LinesBefore: 10, Binary: true}})

	require.Len(t, got, 1)
	require.Equal(t, domain.GuardGutted, got[0].Rule)
	require.Contains(t, got[0].Detail, "10 of 10")
}

func TestCheckDiff_AProtectedBinaryFileThatWasAlreadyBinaryIsNotGuttedByAnUpdate(t *testing.T) {
	got := domain.CheckDiff(guard(t), nil, "", []domain.FileChange{{Path: ".github/logo.png", Kind: domain.ChangeModified, LinesBefore: 0, Binary: true}})

	require.Empty(t, got)
}

func TestCheckDiff_ABinaryChangeToAFileThatIsNotProtectedIsFree(t *testing.T) {
	got := domain.CheckDiff(guard(t), nil, "", []domain.FileChange{{Path: "src/x.go", Kind: domain.ChangeModified, LinesBefore: 20, Binary: true}})

	require.Empty(t, got)
}

func TestCheckDiff_ABinaryFileAddsItsWholeSizeToTheRatioOfTheOtherProtectedFiles(t *testing.T) {
	got := domain.CheckDiff(guard(t), nil, "", []domain.FileChange{
		{Path: "a_test.go", Kind: domain.ChangeModified, LinesBefore: 10, LinesGone: 1},
		{Path: "b_test.go", Kind: domain.ChangeModified, LinesBefore: 90, Binary: true},
	})

	require.Len(t, got, 1)
	require.Contains(t, got[0].Detail, "91 of 100")
}
