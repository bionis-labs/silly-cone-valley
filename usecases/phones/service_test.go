package phones_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const (
	blob       = "AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEPGh9H9fhA37NaHq5yFzjMhA6dYWmevWIT/D2oL1Xjz+YYREQ0xmDF3YT4gZ2LNaWgquYYea8jrM4l6b0BrSS4="
	keyLine    = "ecdsa-sha2-nistp256 " + blob + " alex-phone"
	hostPort   = 52000
	hostCmd    = "/usr/bin/env SCV_ROOT=/Users/alex/.scv '/Applications/Silly-Cone Valley.app/Contents/MacOS/scvd' open"
	staleReply = "The engine's address changed, nothing was written."
)

type fakeStore struct {
	calls []string
	blobs []string
	added bool
	err   error
	lines []string
}

func (f *fakeStore) Lines(context.Context) ([]string, error) { return f.lines, f.err }

func (f *fakeStore) Remove(_ context.Context, drop func(string) bool) (int, error) {
	before := len(f.lines)
	f.lines = slices.DeleteFunc(f.lines, drop)
	return before - len(f.lines), f.err
}

func (f *fakeStore) Append(_ context.Context, line, blob string) (bool, error) {
	f.calls = append(f.calls, line)
	f.blobs = append(f.blobs, blob)
	return f.added, f.err
}

type fakeHost struct{ host phones.Host }

func (f fakeHost) Host() phones.Host { return f.host }

func newService(store *fakeStore) *phones.Service {
	return phones.New(store, fakeHost{phones.Host{Port: hostPort, Command: hostCmd}})
}

func input() phones.Input {
	return phones.Input{PublicKey: keyLine, Port: hostPort, Command: hostCmd}
}

func wantLine(t *testing.T) string {
	t.Helper()
	key, err := domain.ParsePhoneKey(keyLine)
	require.NoError(t, err)
	line, err := domain.AuthorizedLine(key, hostPort, hostCmd)
	require.NoError(t, err)
	return line
}

func TestAuthorize_WritesTheRenderedLineOnce(t *testing.T) {
	store := &fakeStore{added: true}
	result, err := newService(store).Authorize(t.Context(), input())
	require.NoError(t, err)
	require.True(t, result.Added)
	require.Equal(t, []string{wantLine(t)}, store.calls)
	require.Equal(t, []string{blob}, store.blobs)
}

func TestAuthorize_RefusesAPortThatIsNotTheEnginesOwn(t *testing.T) {
	store := &fakeStore{added: true}
	in := input()
	in.Port = hostPort + 1
	_, err := newService(store).Authorize(t.Context(), in)
	conflict, ok := errors.AsType[*domain.ConflictError](err)
	require.True(t, ok)
	require.Equal(t, staleReply, conflict.Reason)
	require.Empty(t, store.calls)
}

func TestAuthorize_RefusesACommandThatIsNotTheEnginesOwn(t *testing.T) {
	store := &fakeStore{added: true}
	in := input()
	in.Command = "/bin/sh"
	_, err := newService(store).Authorize(t.Context(), in)
	conflict, ok := errors.AsType[*domain.ConflictError](err)
	require.True(t, ok)
	require.Equal(t, staleReply, conflict.Reason)
	require.Empty(t, store.calls)
}

func TestAuthorize_AnInvalidKeyIsRefusedBeforeTheStoreIsTouched(t *testing.T) {
	store := &fakeStore{added: true}
	in := input()
	in.PublicKey = "ssh-rsa AAAA"
	_, err := newService(store).Authorize(t.Context(), in)
	validation, ok := errors.AsType[*domain.ValidationError](err)
	require.True(t, ok)
	require.Equal(t, "key", validation.Field)
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, store.calls)
}

func TestAuthorize_ReportsAlreadyThereWhenTheStoreSaysSo(t *testing.T) {
	store := &fakeStore{added: false}
	result, err := newService(store).Authorize(t.Context(), input())
	require.NoError(t, err)
	require.False(t, result.Added)
	require.Len(t, store.calls, 1)
}

func TestAuthorize_ReturnsTheStoresRefusal(t *testing.T) {
	refusal := &domain.ConflictError{Reason: "authorized_keys is a link"}
	store := &fakeStore{err: refusal}
	_, err := newService(store).Authorize(t.Context(), input())
	require.ErrorIs(t, err, refusal)
}

func TestLine_IsAPureFunctionOfTheInput(t *testing.T) {
	store := &fakeStore{added: true}
	service := newService(store)
	first, err := service.Line(input())
	require.NoError(t, err)
	second, err := service.Line(input())
	require.NoError(t, err)
	require.Equal(t, wantLine(t), first)
	require.Equal(t, first, second)
	require.Empty(t, store.calls)
}

func TestLine_RefusesWhatAuthorizeWouldRefuse(t *testing.T) {
	service := newService(&fakeStore{})
	in := input()
	in.Port = 1
	_, err := service.Line(in)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestHost_IsTheEnginesOwn(t *testing.T) {
	require.Equal(t, phones.Host{Port: hostPort, Command: hostCmd}, newService(&fakeStore{}).Host())
}

func TestAuthorize_AnEngineThatCouldNotBuildItsHostSaysSoAndWritesNothing(t *testing.T) {
	store := &fakeStore{added: true}
	service := phones.New(store, fakeHost{})
	_, err := service.Authorize(t.Context(), phones.Input{PublicKey: keyLine})
	conflict, ok := errors.AsType[*domain.ConflictError](err)
	require.True(t, ok)
	require.Equal(t, "This engine cannot pair phones; the engine log says why.", conflict.Reason)
	require.Empty(t, store.calls)
}

type slowStore struct {
	mu    sync.Mutex
	lines []string
}

func (s *slowStore) Lines(context.Context) ([]string, error) { return nil, nil }

func (s *slowStore) Remove(context.Context, func(string) bool) (int, error) { return 0, nil }

func (s *slowStore) Append(_ context.Context, line, blob string) (bool, error) {
	s.mu.Lock()
	seen := slices.Contains(s.lines, line)
	s.mu.Unlock()
	time.Sleep(20 * time.Millisecond)
	if seen {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, line)
	return true, nil
}

func TestAuthorize_TwoCallsForTheSameKeyAtOnceWriteOneLine(t *testing.T) {
	store := &slowStore{}
	service := phones.New(store, fakeHost{phones.Host{Port: hostPort, Command: hostCmd}})
	var added atomic.Int32
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			result, err := service.Authorize(t.Context(), input())
			require.NoError(t, err)
			if result.Added {
				added.Add(1)
			}
		})
	}
	group.Wait()
	require.Equal(t, []string{wantLine(t)}, store.lines)
	require.EqualValues(t, 1, added.Load())
}

func pairedLine(t *testing.T) string {
	t.Helper()
	return strings.TrimSuffix(wantLine(t), "\n")
}

func TestPaired_ListsOnlyTheLinesTheEngineWroteForItsOwnCommand(t *testing.T) {
	own := pairedLine(t)
	strangers := []string{
		"ssh-rsa AAAAB3one a@b",
		"# " + own,
		"restrict,port-forwarding,permitopen=\"127.0.0.1:52000\",command=\"/bin/sh\" ecdsa-sha2-nistp256 " + blob + " other",
		"ecdsa-sha2-nistp256 " + blob + " bare",
		"",
	}
	store := &fakeStore{lines: append(strangers, own)}

	paired, err := newService(store).Paired(t.Context())

	require.NoError(t, err)
	require.Len(t, paired, 1)
	require.Equal(t, "alex-phone", paired[0].Comment)
	require.Regexp(t, `^SHA256:[A-Za-z0-9+/]{43}$`, paired[0].Fingerprint)
}

func TestPaired_AnEngineThatCannotPairListsNothing(t *testing.T) {
	store := &fakeStore{lines: []string{pairedLine(t)}}

	paired, err := phones.New(store, fakeHost{}).Paired(t.Context())

	require.NoError(t, err)
	require.Empty(t, paired)
}

func TestRemove_TakesOutOnlyTheLineOfThatPhoneAndLeavesTheOwnersKeys(t *testing.T) {
	own := pairedLine(t)
	theirs := "ecdsa-sha2-nistp256 " + blob + " same-key-added-by-hand"
	store := &fakeStore{lines: []string{"ssh-rsa AAAAB3one a@b", theirs, own}}
	service := newService(store)
	paired, err := service.Paired(t.Context())
	require.NoError(t, err)

	removed, err := service.Remove(t.Context(), paired[0].Fingerprint)

	require.NoError(t, err)
	require.Equal(t, 1, removed)
	require.Equal(t, []string{"ssh-rsa AAAAB3one a@b", theirs}, store.lines)
}

func TestRemove_AFingerprintNobodyHoldsRemovesNothing(t *testing.T) {
	store := &fakeStore{lines: []string{pairedLine(t)}}

	removed, err := newService(store).Remove(t.Context(), "SHA256:nobody")

	require.NoError(t, err)
	require.Zero(t, removed)
	require.Len(t, store.lines, 1)
}

func TestRemovalLines_ShowTheExactLineAndRefuseAFingerprintNobodyHolds(t *testing.T) {
	store := &fakeStore{lines: []string{pairedLine(t)}}
	service := newService(store)
	paired, err := service.Paired(t.Context())
	require.NoError(t, err)

	shown, err := service.RemovalLines(t.Context(), paired[0].Fingerprint)
	require.NoError(t, err)
	require.Equal(t, pairedLine(t), shown)

	_, err = service.RemovalLines(t.Context(), "SHA256:nobody")
	conflict, ok := errors.AsType[*domain.ConflictError](err)
	require.True(t, ok)
	require.Equal(t, "No paired phone has that key.", conflict.Reason)
}
