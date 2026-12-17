package githubrelease

import (
	"context"
	"encoding/json/v2"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	Host     = "api.github.com"
	address  = "https://" + Host + "/repos/bionis-labs/silly-cone-valley/releases/latest"
	maxBytes = 256 << 10
)

type Downloader interface {
	Download(ctx context.Context, address domain.WebAddress, limit int, hosts []string) (domain.WebDownload, error)
}

type Client struct{ fetch Downloader }

func New(fetch Downloader) *Client { return &Client{fetch: fetch} }

type releaseDTO struct {
	Tag string `json:"tag_name"`
}

func (c *Client) Latest(ctx context.Context) (domain.AppVersion, error) {
	web, err := domain.ParseWebAddress(address)
	if err != nil {
		return domain.AppVersion{}, fmt.Errorf("githubrelease: address: %w", err)
	}
	download, err := c.fetch.Download(ctx, web, maxBytes, []string{Host})
	if err != nil {
		return domain.AppVersion{}, fmt.Errorf("githubrelease: %w", err)
	}
	if !domain.OpensPage(download.Status) {
		return domain.AppVersion{}, fmt.Errorf("githubrelease: answered %d", download.Status)
	}
	var release releaseDTO
	if err := json.Unmarshal(download.Data, &release); err != nil {
		return domain.AppVersion{}, fmt.Errorf("githubrelease: read answer: %w", err)
	}
	return domain.ParseAppVersion(release.Tag)
}
