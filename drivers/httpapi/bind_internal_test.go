package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type numberedPayload struct {
	Count int64   `json:"count"`
	Ratio float64 `json:"ratio"`
	Note  string  `json:"note"`
}

func digestOfRequest(t *testing.T, kind, payload string) domain.ArgsDigest {
	t.Helper()
	got, err := bind(commandRequest{Type: kind, Payload: jsontext.Value(payload)}, "{}", func(context.Context, numberedPayload) (any, error) { return nil, nil })
	require.NoError(t, err)
	return got.digest
}

func TestBind_TheDigestIsOfWhatTheEngineReadsNotOfHowItWasSpelled(t *testing.T) {
	base := digestOfRequest(t, "x.do", `{"count":1,"ratio":1,"note":"a"}`)

	require.Equal(t, base, digestOfRequest(t, "x.do", `{"count":1,"ratio":1.0,"note":"a"}`))
	require.Equal(t, base, digestOfRequest(t, "x.do", `{"count":1,"ratio":1e0,"note":"a"}`))
	require.Equal(t, base, digestOfRequest(t, "x.do", `{ "note": "a", "ratio": 1, "count": 1 }`))
	require.NotEqual(t, base, digestOfRequest(t, "x.do", `{"count":2,"ratio":1,"note":"a"}`))
	require.NotEqual(t, base, digestOfRequest(t, "x.other", `{"count":1,"ratio":1,"note":"a"}`))
}

func TestBind_ANullPayloadAnAbsentOneAndAnEmptyObjectAreTheSameRequest(t *testing.T) {
	empty := digestOfRequest(t, "x.do", `{}`)

	require.Equal(t, empty, digestOfRequest(t, "x.do", `null`))
	require.Equal(t, empty, digestOfRequest(t, "x.do", ``))
}

func TestBind_TwoIntegersAboveTwoToTheFiftyThreeDoNotShareADigest(t *testing.T) {
	first := digestOfRequest(t, "x.do", `{"count":9007199254740993}`)
	second := digestOfRequest(t, "x.do", `{"count":9007199254740992}`)

	require.NotEqual(t, first, second, "the ledger would replay one request's answer for the other")
}
