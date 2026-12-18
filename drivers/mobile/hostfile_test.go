package mobile

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var testDay = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

type hostRig struct {
	dir  string
	file *HostFile
	log  *bytes.Buffer
}

func newHostRig(t *testing.T) hostRig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "app")
	logs := &bytes.Buffer{}
	file := NewHostFile(dir)
	file.now = func() time.Time { return testDay }
	file.log = slog.New(slog.NewTextHandler(logs, nil))
	return hostRig{dir: dir, file: file, log: logs}
}

func (r hostRig) names(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(r.dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func savedHost(t *testing.T, name, host string, port, proxy int) domain.SavedHost {
	t.Helper()
	h, err := domain.ParseSavedHost(name, host, port, "alex", proxy)
	require.NoError(t, err)
	return h
}

func TestHostFile_TwoHostsWithAnIPv6AddressAndAPinSurviveAReopen(t *testing.T) {
	r := newHostRig(t)
	home := savedHost(t, "Home Mac", "home.example", 22, 41000).WithHostKey("ecdsa-sha2-nistp256 SHA256:abc")
	v6 := savedHost(t, "Office Mac", "2001:db8::1", 2222, 41001)
	require.NoError(t, r.file.Save(t.Context(), home))
	require.NoError(t, r.file.Save(t.Context(), v6))

	listed, err := NewHostFile(r.dir).List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.SavedHost{home, v6}, listed)
	require.Equal(t, "[2001:db8::1]:2222", listed[1].Address())
	require.Equal(t, "ecdsa-sha2-nistp256 SHA256:abc", listed[0].HostKey())
}

func TestHostFile_ANeverWrittenListIsEmptyAndMakesNoFolder(t *testing.T) {
	r := newHostRig(t)
	listed, err := r.file.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, listed)
	require.NoDirExists(t, r.dir)
}

func TestHostFile_AWriteLeavesOnePrivateFileAndNoTemporaryOne(t *testing.T) {
	r := newHostRig(t)
	require.NoError(t, r.file.Save(t.Context(), savedHost(t, "Home Mac", "home.example", 22, 41000)))
	require.NoError(t, r.file.Save(t.Context(), savedHost(t, "Office Mac", "office.example", 22, 41001)))

	require.Equal(t, []string{"hosts.json"}, r.names(t))
	info, err := os.Stat(filepath.Join(r.dir, "hosts.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestHostFile_ALeftoverTemporaryFileIsRemovedAtTheNextRead(t *testing.T) {
	r := newHostRig(t)
	require.NoError(t, r.file.Save(t.Context(), savedHost(t, "Home Mac", "home.example", 22, 41000)))
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, "hosts.json.tmp-abc"), []byte("half"), 0o600))

	_, err := r.file.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{"hosts.json"}, r.names(t))
}

func TestHostFile_ADamagedFileIsMovedAsideAndTheListStartsEmpty(t *testing.T) {
	for name, content := range map[string]string{
		"not json":        "{{{",
		"unknown member":  `{"version":1,"hosts":[],"extra":1}`,
		"another version": `{"version":2,"hosts":[]}`,
		"a repeated host": `{"version":1,"hosts":[{"name":"a","host":"h.example","port":22,"user":"alex","proxy_port":41000,"host_key":""},{"name":"b","host":"h.example","port":22,"user":"alex","proxy_port":41001,"host_key":""}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newHostRig(t)
			require.NoError(t, os.MkdirAll(r.dir, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(r.dir, "hosts.json"), []byte(content), 0o600))

			listed, err := r.file.List(t.Context())

			require.NoError(t, err)
			require.Empty(t, listed)
			require.Equal(t, []string{"hosts.json.bad-20261214T100000Z"}, r.names(t))
			require.Equal(t, 1, strings.Count(r.log.String(), "\n"))
			require.NoError(t, r.file.Save(t.Context(), savedHost(t, "Home Mac", "home.example", 22, 41000)))
			require.Equal(t, []string{"hosts.json", "hosts.json.bad-20261214T100000Z"}, r.names(t))
		})
	}
}

func TestHostFile_TwoDamagedFilesInTheSameSecondKeepBoth(t *testing.T) {
	r := newHostRig(t)
	require.NoError(t, os.MkdirAll(r.dir, 0o700))
	for range 2 {
		require.NoError(t, os.WriteFile(filepath.Join(r.dir, "hosts.json"), []byte("{{{"), 0o600))
		_, err := r.file.List(t.Context())
		require.NoError(t, err)
	}
	require.Equal(t, []string{"hosts.json.bad-20261214T100000Z", "hosts.json.bad-20261214T100000Z-2"}, r.names(t))
}

func TestHostFile_SaveIsAnUpsertByIDThatStoresExactlyWhatItIsGiven(t *testing.T) {
	r := newHostRig(t)
	pinned := savedHost(t, "Home Mac", "home.example", 22, 41000).WithHostKey("ecdsa-sha2-nistp256 SHA256:abc")
	require.NoError(t, r.file.Save(t.Context(), pinned))
	renamed := savedHost(t, "Renamed", "home.example", 22, 41000)
	require.Equal(t, pinned.ID(), renamed.ID())

	require.NoError(t, r.file.Save(t.Context(), renamed))

	listed, err := r.file.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.SavedHost{renamed}, listed)
	require.Empty(t, listed[0].HostKey())
}

func TestHostFile_RemoveDropsOneHostAndAnUnknownIDChangesNothing(t *testing.T) {
	r := newHostRig(t)
	home := savedHost(t, "Home Mac", "home.example", 22, 41000)
	office := savedHost(t, "Office Mac", "office.example", 22, 41001)
	require.NoError(t, r.file.Save(t.Context(), home))
	require.NoError(t, r.file.Save(t.Context(), office))
	before, err := os.ReadFile(filepath.Join(r.dir, "hosts.json"))
	require.NoError(t, err)

	require.NoError(t, r.file.Remove(t.Context(), "nope"))
	after, err := os.ReadFile(filepath.Join(r.dir, "hosts.json"))
	require.NoError(t, err)
	require.Equal(t, before, after)

	require.NoError(t, r.file.Remove(t.Context(), home.ID()))
	listed, err := r.file.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.SavedHost{office}, listed)
	require.NoError(t, r.file.Remove(t.Context(), office.ID()))
	listed, err = r.file.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, listed)
}

func TestHostFile_RemoveFromAFolderThatDoesNotExistIsNothing(t *testing.T) {
	r := newHostRig(t)
	require.NoError(t, r.file.Remove(t.Context(), "nope"))
}

func TestHostFile_ASixtyFifthHostIsRefusedInPlainWordsAndAnExistingOneStillUpdates(t *testing.T) {
	r := newHostRig(t)
	for i := range maxHosts {
		require.NoError(t, r.file.Save(t.Context(), savedHost(t, fmt.Sprintf("Mac %d", i), fmt.Sprintf("mac%d.example", i), 22, 41000+i)))
	}

	err := r.file.Save(t.Context(), savedHost(t, "One too many", "extra.example", 22, 42000))

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "At most 64 hosts can be saved. Remove one first.")
	listed, err := r.file.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, maxHosts)
	require.NoError(t, r.file.Save(t.Context(), savedHost(t, "Mac 0 again", "mac0.example", 22, 41000)))
}

func TestHostFile_ConcurrentSavesAreAllKept(t *testing.T) {
	r := newHostRig(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			assert.NoError(t, r.file.Save(t.Context(), savedHost(t, fmt.Sprintf("Mac %d", i), fmt.Sprintf("mac%d.example", i), 22, 41000+i)))
		})
	}
	wg.Wait()

	listed, err := r.file.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 20)
	require.Equal(t, []string{"hosts.json"}, r.names(t))
}

const (
	pinEd25519 = "ssh-ed25519 SHA256:O8Z0tUIsDnYGwoW5D0FkQvJm3Zl3XhlcJ0vWb5Rk7aA"
	pinECDSA   = "ecdsa-sha2-nistp256 SHA256:5mMkFhtI3aE6mEGyYC3c1iL3w2Qc3WjB1l2iY9m0vXs"
	pinStale   = "ssh-rsa SHA256:Zk3a9nF0kYw1g1xH4lWq2l0PzXr0uQ2m5oJ8dN7bT1c"
)

func TestHostFile_KeepOrSetPin_ASavedPinThatIsOfferedStaysEvenWhenItIsNotTheFirst(t *testing.T) {
	r := newHostRig(t)
	home := savedHost(t, "Home Mac", "home.example", 22, 41000).WithHostKey(pinECDSA)
	require.NoError(t, r.file.Save(t.Context(), home))

	replaced, err := r.file.KeepOrSetPin(t.Context(), home.ID(), []string{pinEd25519, pinECDSA})

	require.NoError(t, err)
	require.False(t, replaced)
	listed, _ := r.file.List(t.Context())
	require.Equal(t, pinECDSA, listed[0].HostKey())
}

func TestHostFile_KeepOrSetPin_AHostWithNoPinTakesTheFirstOfferedWithoutSayingReplaced(t *testing.T) {
	r := newHostRig(t)
	home := savedHost(t, "Home Mac", "home.example", 22, 41000)
	require.NoError(t, r.file.Save(t.Context(), home))

	replaced, err := r.file.KeepOrSetPin(t.Context(), home.ID(), []string{pinEd25519, pinECDSA})

	require.NoError(t, err)
	require.False(t, replaced)
	listed, _ := r.file.List(t.Context())
	require.Equal(t, pinEd25519, listed[0].HostKey())
}

func TestHostFile_KeepOrSetPin_ASavedPinInNoneOfTheOfferedIsReplacedAndSaidSo(t *testing.T) {
	r := newHostRig(t)
	home := savedHost(t, "Home Mac", "home.example", 22, 41000).WithHostKey(pinStale)
	other := savedHost(t, "Office Mac", "office.example", 22, 41001).WithHostKey(pinStale)
	require.NoError(t, r.file.Save(t.Context(), home))
	require.NoError(t, r.file.Save(t.Context(), other))

	replaced, err := r.file.KeepOrSetPin(t.Context(), home.ID(), []string{pinEd25519, pinECDSA})

	require.NoError(t, err)
	require.True(t, replaced)
	listed, _ := r.file.List(t.Context())
	require.Equal(t, pinEd25519, listed[0].HostKey())
	require.Equal(t, pinStale, listed[1].HostKey())
	require.Equal(t, 41000, listed[0].ProxyPort())
}

func TestHostFile_KeepOrSetPin_RefusesAnUnknownHostAndAnEmptyOffer(t *testing.T) {
	r := newHostRig(t)
	home := savedHost(t, "Home Mac", "home.example", 22, 41000).WithHostKey(pinStale)
	require.NoError(t, r.file.Save(t.Context(), home))

	_, err := r.file.KeepOrSetPin(t.Context(), "nope", []string{pinEd25519})
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.file.KeepOrSetPin(t.Context(), home.ID(), nil)
	require.ErrorIs(t, err, domain.ErrInvalid)
	listed, _ := r.file.List(t.Context())
	require.Equal(t, pinStale, listed[0].HostKey())
}
