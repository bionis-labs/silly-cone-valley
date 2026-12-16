package domain

import "slices"

const WebFetchTool = GatewayToolPrefix + "web_fetch"

type webReach int

const (
	webNone webReach = iota
	webCited
)

type WebAccess struct {
	reach webReach
	cited []WebAddress
}

func CitedWeb(cited ...WebAddress) WebAccess {
	return WebAccess{reach: webCited, cited: slices.Clone(cited)}
}

func (w WebAccess) Reaches() bool { return w.reach != webNone }

func (w WebAccess) Cited() []WebAddress { return slices.Clone(w.cited) }

type WebFetchInput struct {
	URL    string
	Offset int
}

func ParseWebFetchInput(raw []byte) (WebFetchInput, error) {
	url, offset, err := textAndOffset(raw, "url", "a url")
	return WebFetchInput{URL: url, Offset: offset}, err
}
