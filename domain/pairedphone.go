package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
)

const (
	pairedLineStart = `restrict,port-forwarding,permitopen="127.0.0.1:`
	pairedCommand   = `",command="`
)

type PairedPhone struct {
	Fingerprint string
	Comment     string
}

func (k PhoneKey) Fingerprint() string {
	raw, err := base64.StdEncoding.Strict().DecodeString(k.blob)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(raw)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(digest[:])
}

func PairedPhoneOf(line, command string) (PairedPhone, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), pairedLineStart)
	if !ok || !strings.HasPrefix(command, "/") {
		return PairedPhone{}, false
	}
	port, rest, ok := strings.Cut(rest, pairedCommand)
	if n, err := strconv.Atoi(port); !ok || err != nil || n < 1 || n > phoneMaxPort || strconv.Itoa(n) != port {
		return PairedPhone{}, false
	}
	rest, ok = strings.CutPrefix(rest, command+`" `)
	if !ok {
		return PairedPhone{}, false
	}
	key, err := ParsePhoneKey(rest)
	if err != nil {
		return PairedPhone{}, false
	}
	return PairedPhone{Fingerprint: key.Fingerprint(), Comment: key.Comment()}, true
}
