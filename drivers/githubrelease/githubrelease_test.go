package githubrelease_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/githubrelease"
)

type fetcher struct {
	asked  []string
	hosts  [][]string
	status int
	data   string
	err    error
}

func (f *fetcher) Download(_ context.Context, address domain.WebAddress, _ int, hosts []string) (domain.WebDownload, error) {
	f.asked = append(f.asked, address.String())
	f.hosts = append(f.hosts, hosts)
	return domain.WebDownload{Status: f.status, Data: []byte(f.data)}, f.err
}

func TestLatest_ReadsTheTagOfTheLatestReleaseFromGitHubOnly(t *testing.T) {
	f := &fetcher{status: 200, data: `{"tag_name":"v0.1.15","name":"v0.1.15"}`}

	got, err := githubrelease.New(f).Latest(t.Context())

	require.NoError(t, err)
	require.Equal(t, "0.1.15", got.String())
	require.Equal(t, []string{"https://api.github.com/repos/bionis-labs/silly-cone-valley/releases/latest"}, f.asked)
	require.Equal(t, [][]string{{"api.github.com"}}, f.hosts)
}

func TestLatest_AnythingButATagOfThreeNumbersIsAnError(t *testing.T) {
	for name, f := range map[string]*fetcher{
		"not found":   {status: 404, data: `{"message":"Not Found"}`},
		"odd tag":     {status: 200, data: `{"tag_name":"nightly"}`},
		"not json":    {status: 200, data: `<html>`},
		"unreachable": {err: errors.New("offline")},
	} {
		_, err := githubrelease.New(f).Latest(t.Context())
		require.Error(t, err, name)
	}
}
