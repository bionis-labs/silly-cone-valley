package records

import (
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var ErrCannotOpen = errors.New("the address could not be opened in your browser")

type Opener interface {
	Open(ctx context.Context, address domain.WebAddress) error
}

type Source struct {
	ID     string
	URL    string
	Title  string
	Opened bool
	Record string
}

func (s *Service) WithOpener(opener Opener) *Service {
	s.opener = opener
	return s
}

func sourcesOf(idx index, body string) []Source {
	var out []Source
	for _, source := range domain.ResearchSourcesOf(body) {
		out = append(out, Source{ID: source.ID().String(), URL: source.Ref(), Title: source.Title(), Opened: source.Opened(), Record: heldResearchRecord(idx, source.Record())})
	}
	return out
}

func heldResearchRecord(idx index, id domain.RecordID) string {
	if e, held := idx.byID[id]; held && e.readable() && e.kind() == domain.RecordResearch {
		return id.String()
	}
	return ""
}

func (s *Service) OpenSource(ctx context.Context, recordID, sourceID, expectHost string) error {
	content, err := s.Body(ctx, recordID)
	if err != nil {
		return err
	}
	address, err := openableSource(content, sourceID, expectHost)
	if err != nil {
		return err
	}
	return s.open(ctx, address)
}

func (s *Service) OpenLink(ctx context.Context, raw string) error {
	address, err := domain.ParseWebAddress(raw)
	if err != nil {
		return err
	}
	return s.open(ctx, address)
}

func (s *Service) open(ctx context.Context, address domain.WebAddress) error {
	if s.opener == nil {
		return ErrCannotOpen
	}
	if err := s.opener.Open(ctx, address); err != nil {
		return fmt.Errorf("%w: %w", ErrCannotOpen, err)
	}
	return nil
}

func openableSource(content Content, sourceID, expectHost string) (domain.WebAddress, error) {
	noSource := fmt.Errorf("%w: this record has no web address with that source id", domain.ErrNotFound)
	if content.Type != domain.RecordResearch {
		return "", noSource
	}
	for _, source := range domain.ResearchSourcesOf(content.Body) {
		if source.ID().String() != sourceID || source.Record() != "" {
			continue
		}
		if expectHost != "" && source.Address().Host() != expectHost {
			return "", noSource
		}
		return source.Address(), nil
	}
	return "", noSource
}
