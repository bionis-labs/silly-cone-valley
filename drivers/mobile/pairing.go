package mobile

import (
	"crypto/ecdsa"
	"crypto/x509"
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"
)

const pairingComment = "scv-phone"

var errNotP256 = errors.New("The phone's key is not an ECDSA P-256 key.")

func pairingLine(key *ecdsa.PublicKey) (string, error) {
	public, err := ssh.NewPublicKey(key)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(public)), "\n") + " " + pairingComment, nil
}

func pairingLineFromSPKI(der []byte) (string, error) {
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return "", err
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok {
		return "", errNotP256
	}
	return pairingLine(key)
}
