package bridges

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/drivers/brewupgrade"
	"github.com/bionis-labs/silly-cone-valley/drivers/githubrelease"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/drivers/webfetch"
	"github.com/bionis-labs/silly-cone-valley/usecases/update"
)

func newUpdate(now func() time.Time, fetcher *webfetch.Fetcher) *update.Service {
	return update.New(httpapi.Version, githubrelease.New(fetcher), brewupgrade.New(), now)
}
