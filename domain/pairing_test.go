package domain_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type pairVector struct {
	Name       string   `json:"name"`
	Key        string   `json:"key"`
	PhoneNonce string   `json:"phone_nonce"`
	MacNonce   string   `json:"mac_nonce"`
	User       string   `json:"user"`
	Pins       []string `json:"pins"`
	Commit     string   `json:"commit"`
	Code       string   `json:"code"`
}

type pairInputs struct {
	key        domain.PhoneKey
	phoneNonce []byte
	macNonce   []byte
	user       string
	pins       []string
}

func (v pairVector) inputs(t *testing.T) pairInputs {
	t.Helper()
	key, err := domain.ParsePhoneKey(v.Key)
	require.NoError(t, err)
	phoneNonce, err := hex.DecodeString(v.PhoneNonce)
	require.NoError(t, err)
	macNonce, err := hex.DecodeString(v.MacNonce)
	require.NoError(t, err)
	return pairInputs{key: key, phoneNonce: phoneNonce, macNonce: macNonce, user: v.User, pins: v.Pins}
}

func (in pairInputs) code() string {
	return domain.PairCode(in.phoneNonce, in.macNonce, in.key, in.user, in.pins)
}

func loadPairVectors(t *testing.T) []pairVector {
	t.Helper()
	raw, err := os.ReadFile("testdata/pairing_vectors.json")
	require.NoError(t, err)
	var vectors []pairVector
	require.NoError(t, json.Unmarshal(raw, &vectors))
	require.GreaterOrEqual(t, len(vectors), 6)
	return vectors
}

func TestPairCode_GoldenVectors(t *testing.T) {
	for _, v := range loadPairVectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			in := v.inputs(t)
			require.Equal(t, v.Commit, hex.EncodeToString(domain.PairCommit(in.key, in.phoneNonce)))
			require.Equal(t, v.Code, in.code())
			require.Len(t, v.Code, domain.PairCodeDigits)
		})
	}
}

func TestPairCode_TheKeyCommentIsNotPartOfTheNumber(t *testing.T) {
	vectors := loadPairVectors(t)
	with, without := vectors[0].inputs(t), vectors[2].inputs(t)
	require.NotEqual(t, with.key.Comment(), without.key.Comment())
	require.Equal(t, with.code(), without.code())
	require.Equal(t, domain.PairCommit(with.key, with.phoneNonce), domain.PairCommit(without.key, without.phoneNonce))
}

func flipped(b []byte) []byte {
	out := bytes.Clone(b)
	out[0] ^= 1
	return out
}

func TestPairCode_EveryInputChangesTheNumber(t *testing.T) {
	vectors := loadPairVectors(t)
	base := vectors[1].inputs(t)
	other := vectors[5].inputs(t)
	want := base.code()

	changes := map[string]func(pairInputs) pairInputs{
		"phone nonce": func(in pairInputs) pairInputs { in.phoneNonce = flipped(in.phoneNonce); return in },
		"mac nonce":   func(in pairInputs) pairInputs { in.macNonce = flipped(in.macNonce); return in },
		"key":         func(in pairInputs) pairInputs { in.key = other.key; return in },
		"user":        func(in pairInputs) pairInputs { in.user = in.user + "x"; return in },
		"first pin":   func(in pairInputs) pairInputs { in.pins = slices.Clone(in.pins); in.pins[0] += "A"; return in },
		"second pin":  func(in pairInputs) pairInputs { in.pins = slices.Clone(in.pins); in.pins[1] += "A"; return in },
		"third pin":   func(in pairInputs) pairInputs { in.pins = slices.Clone(in.pins); in.pins[2] += "A"; return in },
		"a pin dropped": func(in pairInputs) pairInputs {
			in.pins = in.pins[:2]
			return in
		},
		"pin order": func(in pairInputs) pairInputs {
			in.pins = []string{in.pins[1], in.pins[0], in.pins[2]}
			return in
		},
		"a pin split in two": func(in pairInputs) pairInputs {
			half := len(in.pins[0]) / 2
			in.pins = append([]string{in.pins[0][:half], in.pins[0][half:]}, in.pins[1:]...)
			return in
		},
		"two pins joined into one": func(in pairInputs) pairInputs {
			in.pins = []string{in.pins[0] + in.pins[1], in.pins[2]}
			return in
		},
		"user moved into a pin": func(in pairInputs) pairInputs {
			in.pins = slices.Clone(in.pins)
			in.pins[0] = in.user + in.pins[0]
			in.user = ""
			return in
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			require.NotEqual(t, want, change(base).code())
		})
	}
}

func TestPairCommit_ChangesWithKeyAndNonce(t *testing.T) {
	vectors := loadPairVectors(t)
	a, b := vectors[1].inputs(t), vectors[5].inputs(t)
	commit := domain.PairCommit(a.key, a.phoneNonce)
	require.Len(t, commit, 32)
	require.NotEqual(t, commit, domain.PairCommit(b.key, a.phoneNonce))
	require.NotEqual(t, commit, domain.PairCommit(a.key, flipped(a.phoneNonce)))
}

func validOffer(t *testing.T) domain.PairOffer {
	t.Helper()
	v := loadPairVectors(t)[1]
	in := v.inputs(t)
	return domain.PairOffer{MacNonce: in.macNonce, HostKeys: in.pins, User: in.user, Seconds: 120}
}

func TestPairOffer_Check(t *testing.T) {
	good := validOffer(t).HostKeys[0]
	fingerprint := strings.TrimPrefix(good, "ssh-ed25519 SHA256:")
	require.Len(t, fingerprint, 43)

	cases := []struct {
		name   string
		mutate func(*domain.PairOffer)
		field  string
	}{
		{"valid", func(*domain.PairOffer) {}, ""},
		{"one pin", func(o *domain.PairOffer) { o.HostKeys = o.HostKeys[:1] }, ""},
		{"no pins", func(o *domain.PairOffer) { o.HostKeys = nil }, "host_keys"},
		{"four pins", func(o *domain.PairOffer) { o.HostKeys = append(o.HostKeys, good) }, "host_keys"},
		{"unknown type", func(o *domain.PairOffer) { o.HostKeys = []string{"ssh-dss SHA256:" + fingerprint} }, "host_keys"},
		{"no type", func(o *domain.PairOffer) { o.HostKeys = []string{"SHA256:" + fingerprint} }, "host_keys"},
		{"wrong hash name", func(o *domain.PairOffer) { o.HostKeys = []string{"ssh-ed25519 MD5:" + fingerprint} }, "host_keys"},
		{"short fingerprint", func(o *domain.PairOffer) { o.HostKeys = []string{"ssh-ed25519 SHA256:" + fingerprint[:42]} }, "host_keys"},
		{"long fingerprint", func(o *domain.PairOffer) { o.HostKeys = []string{"ssh-ed25519 SHA256:" + fingerprint + "A"} }, "host_keys"},
		{"padded fingerprint", func(o *domain.PairOffer) { o.HostKeys = []string{"ssh-ed25519 SHA256:" + fingerprint[:42] + "="} }, "host_keys"},
		{"not base64", func(o *domain.PairOffer) { o.HostKeys = []string{"ssh-ed25519 SHA256:" + fingerprint[:42] + "!"} }, "host_keys"},
		{"trailing text", func(o *domain.PairOffer) { o.HostKeys = []string{good + " extra"} }, "host_keys"},
		{"empty user", func(o *domain.PairOffer) { o.User = "" }, "user"},
		{"64 character user", func(o *domain.PairOffer) { o.User = strings.Repeat("a", 64) }, ""},
		{"65 character user", func(o *domain.PairOffer) { o.User = strings.Repeat("a", 65) }, "user"},
		{"user with a newline", func(o *domain.PairOffer) { o.User = "a\nb" }, "user"},
		{"short nonce", func(o *domain.PairOffer) { o.MacNonce = o.MacNonce[:15] }, "mac_nonce"},
		{"long nonce", func(o *domain.PairOffer) { o.MacNonce = append(o.MacNonce, 0) }, "mac_nonce"},
		{"no nonce", func(o *domain.PairOffer) { o.MacNonce = nil }, "mac_nonce"},
		{"zero seconds", func(o *domain.PairOffer) { o.Seconds = 0 }, "seconds"},
		{"negative seconds", func(o *domain.PairOffer) { o.Seconds = -1 }, "seconds"},
		{"one second", func(o *domain.PairOffer) { o.Seconds = 1 }, ""},
		{"180 seconds", func(o *domain.PairOffer) { o.Seconds = 180 }, ""},
		{"181 seconds", func(o *domain.PairOffer) { o.Seconds = 181 }, "seconds"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			offer := validOffer(t)
			offer.HostKeys = slices.Clone(offer.HostKeys)
			offer.MacNonce = bytes.Clone(offer.MacNonce)
			c.mutate(&offer)
			err := offer.Check()
			if c.field == "" {
				require.NoError(t, err)
				return
			}
			require.Equal(t, c.field, refusedField(t, err))
		})
	}
}

func TestPairOffer_CheckAcceptsEveryKnownKeyType(t *testing.T) {
	fingerprint := strings.TrimPrefix(validOffer(t).HostKeys[0], "ssh-ed25519 SHA256:")
	for _, keyType := range []string{"ssh-ed25519", "ecdsa-sha2-nistp256", "ssh-rsa"} {
		offer := validOffer(t)
		offer.HostKeys = []string{keyType + " SHA256:" + fingerprint}
		require.NoError(t, offer.Check(), keyType)
	}
}

func TestPairPinKept(t *testing.T) {
	offered := []string{"ssh-ed25519 SHA256:aaa", "ecdsa-sha2-nistp256 SHA256:bbb", "ssh-rsa SHA256:ccc"}

	pin, replaced := domain.PairPinKept("ecdsa-sha2-nistp256 SHA256:bbb", offered)
	require.Equal(t, "ecdsa-sha2-nistp256 SHA256:bbb", pin)
	require.False(t, replaced)

	pin, replaced = domain.PairPinKept("", offered)
	require.Equal(t, "ssh-ed25519 SHA256:aaa", pin)
	require.False(t, replaced)

	pin, replaced = domain.PairPinKept("ssh-ed25519 SHA256:zzz", offered)
	require.Equal(t, "ssh-ed25519 SHA256:aaa", pin)
	require.True(t, replaced)
}

func TestSpacedPairCode_ShowsTwoGroupsOfThree(t *testing.T) {
	require.Equal(t, "048 213", domain.SpacedPairCode("048213"))
	require.Equal(t, "12", domain.SpacedPairCode("12"))
}
