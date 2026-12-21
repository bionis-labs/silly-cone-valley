package pushfile_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pushfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/push"
)

func open(t *testing.T) (*pushfile.Store, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "root", "push")
	return pushfile.New(dir, func() time.Time { return time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC) }, slog.New(slog.DiscardHandler)), dir
}

func TestStore_NothingSavedMeansAnEmptyStateAndNoKey(t *testing.T) {
	s, _ := open(t)

	state, err := s.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, push.State{}, state)
	_, found, err := s.ReadServiceAccount(t.Context())
	require.NoError(t, err)
	require.False(t, found)
}

func TestStore_AStateComesBackAndItsFileIsPrivateAndAtomic(t *testing.T) {
	s, dir := open(t)
	want := push.State{
		Enabled:  true,
		Settings: &domain.FirebaseSettings{ProjectID: "demo-project", AppID: "1:1:android:a", APIKey: "demo-api-key", SenderID: "1"},
		Registrations: []push.Registration{
			{Token: "token-a", Remote: "remote-1", Phone: "SHA256:a", At: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)},
			{Token: "token-b", Remote: "remote-2", Phone: "SHA256:b", At: time.Date(2026, 12, 21, 9, 5, 0, 0, time.UTC)},
		},
	}

	require.NoError(t, s.Save(t.Context(), want))

	got, err := s.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, want, got)
	info, err := os.Stat(filepath.Join(dir, "state.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	folder, err := os.Stat(dir)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), folder.Mode().Perm())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary file is left behind")
}

func TestStore_TheKeyFileIsWrittenPrivateAndReadBackAsAnAccount(t *testing.T) {
	s, dir := open(t)
	data := keyFile(t)

	require.NoError(t, s.WriteServiceAccount(t.Context(), data))

	info, err := os.Stat(filepath.Join(dir, "service-account.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	onDisk, err := os.ReadFile(filepath.Join(dir, "service-account.json"))
	require.NoError(t, err)
	require.Equal(t, data, onDisk)
	account, found, err := s.ReadServiceAccount(t.Context())
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "demo-project", account.ProjectID)
	_, err = account.SigningKey()
	require.NoError(t, err)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestStore_ReplacingTheKeyKeepsItPrivate(t *testing.T) {
	s, dir := open(t)
	require.NoError(t, s.WriteServiceAccount(t.Context(), keyFile(t)))
	require.NoError(t, os.Chmod(filepath.Join(dir, "service-account.json"), 0o644))

	require.NoError(t, s.WriteServiceAccount(t.Context(), keyFile(t)))

	info, err := os.Stat(filepath.Join(dir, "service-account.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestStore_AStateFileThatCannotBeUsedIsMovedAsideAndTheStateIsEmpty(t *testing.T) {
	for name, content := range map[string]string{
		"not json":      "hello",
		"other version": `{"version":9,"enabled":true}`,
		"unknown field": `{"version":1,"enabled":true,"surprise":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, dir := open(t)
			require.NoError(t, os.MkdirAll(dir, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(content), 0o600))

			state, err := s.Load(t.Context())

			require.NoError(t, err)
			require.Equal(t, push.State{}, state)
			require.NoFileExists(t, filepath.Join(dir, "state.json"))
			require.FileExists(t, filepath.Join(dir, "state.json.bad-20261221T100000Z"))
		})
	}
}

func TestStore_AKeyFileThatIsNotAKeyIsMovedAsideAndThereIsNoKey(t *testing.T) {
	s, dir := open(t)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "service-account.json"), []byte("hello"), 0o600))

	_, found, err := s.ReadServiceAccount(t.Context())

	require.NoError(t, err)
	require.False(t, found)
	require.NoFileExists(t, filepath.Join(dir, "service-account.json"))
	require.FileExists(t, filepath.Join(dir, "service-account.json.bad-20261221T100000Z"))
}

func TestStore_ALinkInPlaceOfTheStateFileIsNotFollowed(t *testing.T) {
	s, dir := open(t)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	outside := filepath.Join(t.TempDir(), "outside.json")
	require.NoError(t, os.WriteFile(outside, []byte(`{"version":1,"enabled":true}`), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "state.json")))

	state, err := s.Load(t.Context())

	require.NoError(t, err)
	require.False(t, state.Enabled)
}

func TestStore_AnOversizedKeyFileIsNotRead(t *testing.T) {
	s, dir := open(t)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "service-account.json"), []byte(strings.Repeat("x", 80<<10)), 0o600))

	_, found, err := s.ReadServiceAccount(t.Context())

	require.NoError(t, err)
	require.False(t, found)
}

func TestStore_ALoopReadingWhileTheOwnerSavesNeverBreaksASave(t *testing.T) {
	s, _ := open(t)
	key := keyFile(t)
	stop := make(chan struct{})
	reads := make(chan struct{})
	go func() {
		defer close(reads)
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = s.Load(t.Context())
				_, _, _ = s.ReadServiceAccount(t.Context())
			}
		}
	}()

	for i := range 200 {
		require.NoError(t, s.Save(t.Context(), push.State{Enabled: i%2 == 0}))
		require.NoError(t, s.WriteServiceAccount(t.Context(), key))
	}

	close(stop)
	<-reads
}

func TestStore_AFileThatCannotBeOpenedForNowIsAnErrorAndStaysWhereItIs(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a file cannot be made unreadable for root")
	}
	s, dir := open(t)
	require.NoError(t, s.Save(t.Context(), push.State{Enabled: true}))
	require.NoError(t, s.WriteServiceAccount(t.Context(), keyFile(t)))
	for _, name := range []string{"state.json", "service-account.json"} {
		require.NoError(t, os.Chmod(filepath.Join(dir, name), 0o000))
	}

	_, loadErr := s.Load(t.Context())
	_, _, readErr := s.ReadServiceAccount(t.Context())

	require.Error(t, loadErr)
	require.Error(t, readErr)
	for _, name := range []string{"state.json", "service-account.json"} {
		require.FileExists(t, filepath.Join(dir, name))
	}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 2, "nothing was moved aside")
	for _, name := range []string{"state.json", "service-account.json"} {
		require.NoError(t, os.Chmod(filepath.Join(dir, name), 0o600))
	}
	state, err := s.Load(t.Context())
	require.NoError(t, err)
	require.True(t, state.Enabled)
}

func TestReadPicked_ReadsAPlainFileAtAFullPathUpToTheLimit(t *testing.T) {
	s, _ := open(t)
	path := filepath.Join(t.TempDir(), "picked.json")
	require.NoError(t, os.WriteFile(path, []byte("0123456789"), 0o600))

	whole, err := s.ReadPicked(t.Context(), path, 100)
	require.NoError(t, err)
	require.Equal(t, "0123456789", string(whole))

	cut, err := s.ReadPicked(t.Context(), path, 4)
	require.NoError(t, err)
	require.Equal(t, "0123", string(cut))
}

func TestReadPicked_RefusesWhatIsNotAPlainFileAtAFullPath(t *testing.T) {
	s, _ := open(t)
	folder := t.TempDir()
	file := filepath.Join(folder, "picked.json")
	require.NoError(t, os.WriteFile(file, []byte("{}"), 0o600))

	for name, path := range map[string]string{
		"relative": "picked.json",
		"missing":  filepath.Join(folder, "gone.json"),
		"folder":   folder,
		"empty":    "",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.ReadPicked(t.Context(), path, 100)
			require.ErrorIs(t, err, push.ErrFileUnreadable)
		})
	}
}
