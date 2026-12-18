package pairnet_test

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
)

func nonce(fill byte) []byte { return bytes.Repeat([]byte{fill}, domain.PairNonceBytes) }

func commit(fill byte) []byte { return bytes.Repeat([]byte{fill}, 32) }

func pin(keyType string, fill byte) string {
	return keyType + " SHA256:" + base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
}

func goodOffer() pairnet.Offer {
	return pairnet.Offer{PairOffer: domain.PairOffer{
		MacNonce: nonce(9),
		HostKeys: []string{pin("ssh-ed25519", 7), pin("ecdsa-sha2-nistp256", 7)},
		User:     "richard",
		Seconds:  150,
	}}
}

func roundTrip(t *testing.T, f pairnet.Frame) pairnet.Frame {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, pairnet.WriteFrame(&buf, f))
	require.Equal(t, byte('\n'), buf.Bytes()[buf.Len()-1])
	require.Equal(t, 1, bytes.Count(buf.Bytes(), []byte("\n")))
	got, err := pairnet.ReadFrame(bufio.NewReader(&buf), pairnet.MaxFrameBytes)
	require.NoError(t, err)
	return got
}

func TestFrame_EveryTypeRoundTrips(t *testing.T) {
	key := "ecdsa-sha2-nistp256 AAAA phone"
	frames := []pairnet.Frame{
		pairnet.Hello{Commit: commit(1)},
		goodOffer(),
		pairnet.Reveal{Key: key, PhoneNonce: nonce(2)},
		pairnet.Confirm{Match: true},
		pairnet.Confirm{Match: false},
		pairnet.Result{Status: pairnet.ResultAdded},
		pairnet.Busy{},
	}
	for _, f := range frames {
		require.Equal(t, f, roundTrip(t, f))
	}
}

func TestFrame_CarriesTheVersionAndTheTypeOnTheWire(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, pairnet.WriteFrame(&buf, pairnet.Busy{}))
	require.Equal(t, `{"v":1,"type":"busy"}`+"\n", buf.String())
}

func readOne(t *testing.T, wire string) (pairnet.Frame, error) {
	t.Helper()
	return pairnet.ReadFrame(bufio.NewReader(strings.NewReader(wire)), pairnet.MaxFrameBytes)
}

func TestReadFrame_Refusals(t *testing.T) {
	commitText := base64.StdEncoding.EncodeToString(commit(1))
	nonceText := base64.StdEncoding.EncodeToString(nonce(2))
	cases := map[string]string{
		"wrong version":           `{"v":2,"type":"busy"}` + "\n",
		"no version":              `{"type":"busy"}` + "\n",
		"unknown type":            `{"v":1,"type":"hug"}` + "\n",
		"no type":                 `{"v":1}` + "\n",
		"unknown field":           `{"v":1,"type":"busy","extra":1}` + "\n",
		"unknown field on hello":  `{"v":1,"type":"hello","commit":"` + commitText + `","user":"x"}` + "\n",
		"two objects on a line":   `{"v":1,"type":"busy"}{"v":1,"type":"busy"}` + "\n",
		"not json":                "garbage\n",
		"empty line":              "\n",
		"an array":                `[1]` + "\n",
		"short commit":            `{"v":1,"type":"hello","commit":"AAAA"}` + "\n",
		"no commit":               `{"v":1,"type":"hello"}` + "\n",
		"commit that is not text": `{"v":1,"type":"hello","commit":5}` + "\n",
		"short nonce in a reveal": `{"v":1,"type":"reveal","key":"k","phoneNonce":"AAAA"}` + "\n",
		"empty key in a reveal":   `{"v":1,"type":"reveal","key":"","phoneNonce":"` + nonceText + `"}` + "\n",
		"confirm with no match":   `{"v":1,"type":"confirm"}` + "\n",
		"confirm with text match": `{"v":1,"type":"confirm","match":"yes"}` + "\n",
		"unknown result status":   `{"v":1,"type":"result","status":"maybe"}` + "\n",
		"empty result status":     `{"v":1,"type":"result","status":""}` + "\n",
	}
	for name, wire := range cases {
		t.Run(name, func(t *testing.T) {
			f, err := readOne(t, wire)
			require.Nil(t, f)
			require.Error(t, err)
		})
	}
}

func TestReadFrame_RefusalsAreBadFrames(t *testing.T) {
	_, err := readOne(t, `{"v":1,"type":"hug"}`+"\n")
	require.ErrorIs(t, err, pairnet.ErrBadFrame)
}

func TestReadFrame_AnOversizedLineIsRefused(t *testing.T) {
	long := `{"v":1,"type":"result","status":"` + strings.Repeat("a", pairnet.MaxFrameBytes) + `"}` + "\n"
	_, err := readOne(t, long)
	require.ErrorIs(t, err, pairnet.ErrBadFrame)
}

func TestReadFrame_ALineAtTheLimitIsRead(t *testing.T) {
	head := `{"v":1,"type":"result","status":"added"}`
	padded := head[:len(head)-1] + strings.Repeat(" ", pairnet.MaxFrameBytes-len(head)-1) + "}\n"
	require.Len(t, padded, pairnet.MaxFrameBytes)
	f, err := readOne(t, padded)
	require.NoError(t, err)
	require.Equal(t, pairnet.Result{Status: pairnet.ResultAdded}, f)
	_, err = readOne(t, padded[:len(padded)-1]+" \n")
	require.ErrorIs(t, err, pairnet.ErrBadFrame)
}

func TestReadFrame_TwoLinesInOneReadAreTwoFrames(t *testing.T) {
	r := bufio.NewReader(strings.NewReader(`{"v":1,"type":"busy"}` + "\n" + `{"v":1,"type":"confirm","match":true}` + "\n"))
	first, err := pairnet.ReadFrame(r, pairnet.MaxFrameBytes)
	require.NoError(t, err)
	require.Equal(t, pairnet.Busy{}, first)
	second, err := pairnet.ReadFrame(r, pairnet.MaxFrameBytes)
	require.NoError(t, err)
	require.Equal(t, pairnet.Confirm{Match: true}, second)
	_, err = pairnet.ReadFrame(r, pairnet.MaxFrameBytes)
	require.ErrorIs(t, err, io.EOF)
}

func TestReadFrame_ALineCutShortIsAnUnexpectedEnd(t *testing.T) {
	_, err := readOne(t, `{"v":1,"type":"bu`)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

func TestWriteFrame_RefusesAnOversizedFrame(t *testing.T) {
	err := pairnet.WriteFrame(io.Discard, pairnet.Result{Status: strings.Repeat("a", pairnet.MaxFrameBytes)})
	require.True(t, errors.Is(err, pairnet.ErrBadFrame))
}
