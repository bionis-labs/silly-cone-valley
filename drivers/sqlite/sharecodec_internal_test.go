package sqlite

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRestoreShareRow_AShareSavedWithoutPairFieldsIsPlainFiles(t *testing.T) {
	const files = `[{"n":1,"name":"shot.png","kind":"image","media":"image/png","size":3,"hash":"ab"}]`

	share, err := restoreShareRow("00000000-0000-4000-9000-000000000001", "dinesh", "run-1", "", "Result", "", files, "", "")

	require.NoError(t, err)
	require.Equal(t, []domain.SharedFile{{N: 1, Name: "shot.png", Kind: domain.ShareKindImage, Media: "image/png", Size: 3, Hash: "ab"}}, share.Files())
}

func TestSharedFilesOf_APlainFileStoresNoPairFields(t *testing.T) {
	plain, err := json.Marshal(sharedFilesOf([]domain.SharedFile{{N: 1}}))

	require.NoError(t, err)
	require.NotContains(t, string(plain), "pair")
	require.NotContains(t, string(plain), "side")
	require.NotContains(t, string(plain), "label")
}
