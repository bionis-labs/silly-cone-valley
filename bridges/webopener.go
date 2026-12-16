package bridges

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/opener"
)

type webOpener struct{ browser *opener.Opener }

func (o webOpener) Open(ctx context.Context, address domain.WebAddress) error {
	return o.browser.Open(ctx, address.String())
}
