package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const pairedBlob = "AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEPGh9H9fhA37NaHq5yFzjMhA6dYWmevWIT/D2oL1Xjz+YYREQ0xmDF3YT4gZ2LNaWgquYYea8jrM4l6b0BrSS4="

const pairedCommandText = "/usr/bin/env '/Applications/Silly-Cone Valley.app/Contents/MacOS/scvd' open"

func phoneKeyText(comment string) string {
	if comment == "" {
		return "ecdsa-sha2-nistp256 " + pairedBlob
	}
	return "ecdsa-sha2-nistp256 " + pairedBlob + " " + comment
}

func pairedLineOf(t *testing.T, comment string) string {
	t.Helper()
	key, err := domain.ParsePhoneKey(phoneKeyText(comment))
	require.NoError(t, err)
	line, err := domain.AuthorizedLine(key, 52000, pairedCommandText)
	require.NoError(t, err)
	return line
}

func TestPhoneKey_FingerprintIsTheOpenSSHOneOfTheSameKey(t *testing.T) {
	text := phoneKeyText("alex-phone")
	key, err := domain.ParsePhoneKey(text)
	require.NoError(t, err)
	public, _, _, _, err := ssh.ParseAuthorizedKey([]byte(text))
	require.NoError(t, err)

	require.Equal(t, ssh.FingerprintSHA256(public), key.Fingerprint())
}

func TestPairedPhoneOf_RecognisesTheLineTheEngineWrites(t *testing.T) {
	phone, ok := domain.PairedPhoneOf(pairedLineOf(t, "alex-phone"), pairedCommandText)

	require.True(t, ok)
	require.Equal(t, "alex-phone", phone.Comment)
	require.Regexp(t, `^SHA256:[A-Za-z0-9+/]{43}$`, phone.Fingerprint)
}

func TestPairedPhoneOf_RecognisesALineWithNoComment(t *testing.T) {
	phone, ok := domain.PairedPhoneOf(pairedLineOf(t, ""), pairedCommandText)

	require.True(t, ok)
	require.Empty(t, phone.Comment)
}

func TestPairedPhoneOf_NeverRecognisesTheOwnersOwnKeys(t *testing.T) {
	line := pairedLineOf(t, "alex-phone")
	plain := phoneKeyText("alex-phone")
	cases := map[string]string{
		"a bare key":                plain,
		"a comment":                 "# " + line,
		"another command":           strings.Replace(line, "scvd", "scvx", 1),
		"no restrict":               "command=\"" + pairedCommandText + "\" " + plain,
		"a port that is not a port": `restrict,port-forwarding,permitopen="127.0.0.1:0",command="` + pairedCommandText + `" ` + plain,
		"a padded port":             `restrict,port-forwarding,permitopen="127.0.0.1:052000",command="` + pairedCommandText + `" ` + plain,
		"an extra option":           `restrict,port-forwarding,permitopen="127.0.0.1:52000",no-pty,command="` + pairedCommandText + `" ` + plain,
		"another key type":          `restrict,port-forwarding,permitopen="127.0.0.1:52000",command="` + pairedCommandText + `" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPhoneKeyBlobForTests0000000000000000000`,
		"an empty line":             "",
	}
	for name, text := range cases {
		_, ok := domain.PairedPhoneOf(text, pairedCommandText)
		require.False(t, ok, name)
	}
	_, ok := domain.PairedPhoneOf(line, "/bin/sh")
	require.False(t, ok, "a line for another command")
	_, ok = domain.PairedPhoneOf(line, "")
	require.False(t, ok, "an engine with no command")
}
