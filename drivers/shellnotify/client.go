package shellnotify

import (
	"context"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/enginehttp"
)

type client struct {
	*enginehttp.Client
}

func dial(ctx context.Context, address string) (*client, error) {
	engine, err := enginehttp.Dial(ctx, address)
	if err != nil {
		return nil, err
	}
	return &client{engine}, nil
}

type needsWire struct {
	AsOfSeq int64 `json:"as_of_seq"`
	Needs   []struct {
		Key    string `json:"key"`
		Kind   string `json:"kind"`
		Detail string `json:"detail"`
		Href   string `json:"href"`
		Card   string `json:"card"`
	} `json:"needs"`
}

func (c *client) needs(ctx context.Context) ([]domain.Need, int64, error) {
	var wire needsWire
	if err := c.Get(ctx, "/api/v1/snapshot/needs", &wire); err != nil {
		return nil, 0, err
	}
	return needsOf(wire), wire.AsOfSeq, nil
}

func needsOf(wire needsWire) []domain.Need {
	needs := make([]domain.Need, 0, len(wire.Needs))
	for _, need := range wire.Needs {
		kind, err := domain.ParseNeedKind(need.Kind)
		if err != nil {
			continue
		}
		href := need.Href
		if !strings.HasPrefix(href, "#/") {
			href = "#/inbox"
		}
		needs = append(needs, domain.Need{Key: need.Key, Kind: kind, Detail: domain.PlainDetail(need.Detail), Href: href, Card: need.Card})
	}
	return needs
}

func (c *client) stream(ctx context.Context, after int64, changed func()) error {
	return c.Stream(ctx, after, func(line string) {
		if strings.HasPrefix(line, "id: ") {
			changed()
		}
	})
}

type decisionPayload struct {
	ApprovalID string `json:"approval_id"`
	Decision   string `json:"decision"`
	Note       string `json:"note"`
}

func (c *client) decide(ctx context.Context, card domain.ApprovalID, action domain.NoticeAction) error {
	return c.Command(ctx, "notice-"+string(action)+"-"+card.String(), "approval.decide", decisionPayload{ApprovalID: card.String(), Decision: string(action.Decision())})
}
