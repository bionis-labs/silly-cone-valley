package e2e_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const phoneKeyType = "ecdsa-sha2-nistp256"

func phoneKeyBlob(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	point, err := key.PublicKey.Bytes()
	require.NoError(t, err)
	var wire []byte
	for _, field := range [][]byte{[]byte(phoneKeyType), []byte("nistp256"), point} {
		wire = binary.BigEndian.AppendUint32(wire, uint32(len(field)))
		wire = append(wire, field...)
	}
	return base64.StdEncoding.EncodeToString(wire)
}

func TestPhonesWalk_AKeyIsWrittenOnlyAfterTheOwnerAllowsTheCard(t *testing.T) {
	t.Parallel()
	w := newTaskWorld(t)
	a := serveAPI(t, w)
	address, err := url.Parse(a.base)
	require.NoError(t, err)
	port, err := strconv.Atoi(address.Port())
	require.NoError(t, err)
	scvd := filepath.Join(t.TempDir(), "scvd")
	require.NoError(t, w.b.Listening(port, scvd))
	keysFile := filepath.Join(w.cfg.Home, ".ssh", "authorized_keys")

	var host struct {
		Port    int    `json:"port"`
		Command string `json:"command"`
	}
	a.get("/api/v1/snapshot/phone-host", &host)
	require.Equal(t, port, host.Port)
	require.Equal(t, fmt.Sprintf("/usr/bin/env '%s' open", scvd), host.Command)

	blob := phoneKeyBlob(t)
	payload := fmt.Sprintf(`{"public_key":%q,"port":%d,"command":%q}`, phoneKeyType+" "+blob+" alex-phone", host.Port, host.Command)
	want := fmt.Sprintf("restrict,port-forwarding,permitopen=\"127.0.0.1:%d\",command=\"%s\" %s %s alex-phone\n", host.Port, host.Command, phoneKeyType, blob)

	stranger := &client{t: t, base: a.base, http: &http.Client{Timeout: time.Minute}, keyPrefix: "stranger", patience: time.Minute}
	status, body := stranger.doKeyed(http.MethodGet, "/api/v1/snapshot/phone-host", "", "")
	require.Equal(t, http.StatusUnauthorized, status, "%s", body)
	status, body = stranger.raw("phone.authorize_key", payload)
	require.Equal(t, http.StatusUnauthorized, status, "%s", body)
	require.NoFileExists(t, keysFile, "a request with no session writes nothing")

	parked := a.parkKeyed("phone-1", "phone.authorize_key", payload)

	require.Contains(t, parked.Text, want[:len(want)-1])
	require.NoDirExists(t, filepath.Dir(keysFile), "~/.ssh is not even made while the card waits")
	require.Contains(t, a.needs(), "confirmation:"+parked.ID)

	var added struct {
		Added bool `json:"added"`
	}
	require.NoError(t, json.Unmarshal(a.decideConfirmation(parked.ID, "allow"), &added))

	require.True(t, added.Added)
	written, err := os.ReadFile(keysFile)
	require.NoError(t, err)
	require.Equal(t, want, string(written))
	info, err := os.Stat(keysFile)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	again := a.parkKeyed("phone-2", "phone.authorize_key", payload)
	require.NotEqual(t, parked.ID, again.ID)
	require.NoError(t, json.Unmarshal(a.decideConfirmation(again.ID, "allow"), &added))

	require.False(t, added.Added, "the same key is not added twice")
	written, err = os.ReadFile(keysFile)
	require.NoError(t, err)
	require.Equal(t, want, string(written), "the line is there once")
}
