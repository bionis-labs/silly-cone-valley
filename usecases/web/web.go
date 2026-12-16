package web

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Fetcher interface {
	Fetch(ctx context.Context, address domain.WebAddress) (domain.WebPage, error)
}

type Reader struct {
	fetcher Fetcher
	newID   func() string
}

func NewReader(fetcher Fetcher, newID func() string) Reader {
	return Reader{fetcher: fetcher, newID: newID}
}

func (r Reader) Read(ctx context.Context, url string, offset int, record func(asked domain.WebAddress, page domain.WebPage) error) (string, error) {
	asked, err := domain.ParseWebAddress(url)
	if err != nil {
		return "", err
	}
	if r.fetcher == nil {
		return "", fmt.Errorf("%w: this engine has no web fetcher", domain.ErrConflict)
	}
	page, err := r.fetcher.Fetch(ctx, asked)
	if err != nil {
		return "", fmt.Errorf("%w: %s was not opened: %v", domain.ErrConflict, asked, err)
	}
	if !domain.OpensPage(page.Status) {
		if err := record(asked, page); err != nil {
			return "", err
		}
		return "", fmt.Errorf("%w: %s answered with the status %d, so it was not opened and nothing of it is shown", domain.ErrConflict, page.Final, page.Status)
	}
	text, err := domain.PageOfWeb(page.Text, offset)
	if err != nil {
		return "", err
	}
	marker, err := domain.FreshMarker(text.Text, r.newID)
	if err != nil {
		return "", err
	}
	if err := record(asked, page); err != nil {
		return "", err
	}
	return domain.FrameWebPage(asked, page, marker, text), nil
}
