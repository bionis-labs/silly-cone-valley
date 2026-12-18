package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	PairCodeDigits    = 6
	PairPort          = 22822
	PairNonceBytes    = 16
	PairMaxPins       = 3
	PairMaxUser       = 64
	PairWindowSeconds = 180

	pairCommitLabel = "scv-pair-v1/commit"
	pairCodeLabel   = "scv-pair-v1/code"
	pairPinHash     = "SHA256:"
	pairPinDigest   = 32
	pairCodeModulus = 1_000_000
)

var pairPinKeyTypes = []string{"ssh-ed25519", "ecdsa-sha2-nistp256", "ssh-rsa"}

type PairOffer struct {
	MacNonce []byte
	HostKeys []string
	User     string
	Seconds  int
}

func SpacedPairCode(code string) string {
	if len(code) != PairCodeDigits {
		return code
	}
	half := PairCodeDigits / 2
	return code[:half] + " " + code[half:]
}

func PairCommit(key PhoneKey, phoneNonce []byte) []byte {
	var h pairHash
	h.label(pairCommitLabel)
	h.field(pairWireKey(key))
	h.field(phoneNonce)
	return h.sum()
}

func PairCode(phoneNonce, macNonce []byte, key PhoneKey, user string, pins []string) string {
	var h pairHash
	h.label(pairCodeLabel)
	h.field(phoneNonce)
	h.field(macNonce)
	h.field(pairWireKey(key))
	h.field([]byte(user))
	for _, pin := range pins {
		h.field([]byte(pin))
	}
	number := binary.BigEndian.Uint64(h.sum()[:8]) % pairCodeModulus
	return fmt.Sprintf("%0*d", PairCodeDigits, number)
}

func (o PairOffer) Check() error {
	switch {
	case len(o.MacNonce) != PairNonceBytes:
		return invalid("mac_nonce", fmt.Sprintf("must be %d bytes", PairNonceBytes))
	case len(o.HostKeys) < 1 || len(o.HostKeys) > PairMaxPins:
		return invalid("host_keys", fmt.Sprintf("must hold 1 to %d host keys", PairMaxPins))
	case o.Seconds < 1 || o.Seconds > PairWindowSeconds:
		return invalid("seconds", fmt.Sprintf("must be from 1 to %d", PairWindowSeconds))
	}
	if reason := pairUserFault(o.User); reason != "" {
		return invalid("user", reason)
	}
	for _, pin := range o.HostKeys {
		if !pairPinWellFormed(pin) {
			return invalid("host_keys", "holds a host key that is not <type> SHA256:<fingerprint>")
		}
	}
	return nil
}

func PairPinKept(saved string, offered []string) (pin string, replaced bool) {
	switch {
	case slices.Contains(offered, saved):
		return saved, false
	case len(offered) == 0:
		return saved, false
	case saved == "":
		return offered[0], false
	}
	return offered[0], true
}

type pairHash struct{ data []byte }

func (h *pairHash) label(s string) { h.data = append(h.data, s...) }

func (h *pairHash) field(b []byte) {
	h.data = binary.BigEndian.AppendUint32(h.data, uint32(len(b)))
	h.data = append(h.data, b...)
}

func (h *pairHash) sum() []byte {
	digest := sha256.Sum256(h.data)
	return digest[:]
}

func pairWireKey(key PhoneKey) []byte {
	wire, _ := base64.StdEncoding.Strict().DecodeString(key.blob)
	return wire
}

func pairUserFault(user string) string {
	switch {
	case user == "":
		return "is empty"
	case !utf8.ValidString(user), strings.ContainsFunc(user, hiddenRune):
		return "has a hidden character"
	case utf8.RuneCountInString(user) > PairMaxUser:
		return fmt.Sprintf("is longer than %d characters", PairMaxUser)
	}
	return ""
}

func pairPinWellFormed(pin string) bool {
	keyType, fingerprint, ok := strings.Cut(pin, " ")
	if !ok || !slices.Contains(pairPinKeyTypes, keyType) {
		return false
	}
	encoded, ok := strings.CutPrefix(fingerprint, pairPinHash)
	if !ok {
		return false
	}
	digest, err := base64.RawStdEncoding.Strict().DecodeString(encoded)
	return err == nil && len(digest) == pairPinDigest
}
