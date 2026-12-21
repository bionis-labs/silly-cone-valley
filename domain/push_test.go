package domain_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	stdjson "encoding/json"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const demoPackage = "com.example.demoapp"

func googleServicesFile(t *testing.T, packageName string) []byte {
	t.Helper()
	file := map[string]any{
		"project_info": map[string]any{"project_number": "123456789", "project_id": "demo-project"},
		"client": []any{
			map[string]any{
				"client_info": map[string]any{
					"mobilesdk_app_id":    "1:123456789:android:abc123",
					"android_client_info": map[string]any{"package_name": packageName},
				},
				"api_key": []any{map[string]any{"current_key": "demo-api-key"}},
			},
		},
	}
	data, err := json.Marshal(file)
	require.NoError(t, err)
	return data
}

func pemOf(t *testing.T, key any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func serviceAccountFile(t *testing.T, changes map[string]any) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	file := map[string]any{
		"type":         "service_account",
		"project_id":   "demo-project",
		"client_email": "pusher@demo-project.iam.example.test",
		"private_key":  pemOf(t, key),
	}
	for name, value := range changes {
		if value == nil {
			delete(file, name)
			continue
		}
		file[name] = value
	}
	data, err := json.Marshal(file)
	require.NoError(t, err)
	return data
}

func TestParseGoogleServices_ReadsTheClientOfThePackage(t *testing.T) {
	settings, err := domain.ParseGoogleServices(googleServicesFile(t, demoPackage), demoPackage)

	require.NoError(t, err)
	require.Equal(t, domain.FirebaseSettings{ProjectID: "demo-project", AppID: "1:123456789:android:abc123", APIKey: "demo-api-key", SenderID: "123456789"}, settings)
}

func TestParseGoogleServices_RefusesAnotherPackage(t *testing.T) {
	_, err := domain.ParseGoogleServices(googleServicesFile(t, "com.example.other"), demoPackage)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Contains(t, err.Error(), demoPackage)
	require.NotContains(t, err.Error(), "demo-api-key")
}

func TestParseGoogleServices_RefusesWhatIsNotAGoogleServicesFile(t *testing.T) {
	for name, data := range map[string][]byte{
		"not json":    []byte("hello"),
		"empty":       nil,
		"no project":  []byte(`{"client":[]}`),
		"no key":      []byte(`{"project_info":{"project_number":"1","project_id":"p"},"client":[{"client_info":{"mobilesdk_app_id":"1:1:android:a","android_client_info":{"package_name":"` + demoPackage + `"}},"api_key":[]}]}`),
		"no app id":   []byte(`{"project_info":{"project_number":"1","project_id":"p"},"client":[{"client_info":{"android_client_info":{"package_name":"` + demoPackage + `"}},"api_key":[{"current_key":"k"}]}]}`),
		"no number":   []byte(`{"project_info":{"project_id":"p"},"client":[{"client_info":{"mobilesdk_app_id":"1:1:android:a","android_client_info":{"package_name":"` + demoPackage + `"}},"api_key":[{"current_key":"k"}]}]}`),
		"no clients":  []byte(`{"project_info":{"project_number":"1","project_id":"p"}}`),
		"json object": []byte(`[]`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParseGoogleServices(data, demoPackage)

			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestParseServiceAccount_ReadsAKey(t *testing.T) {
	account, err := domain.ParseServiceAccount(serviceAccountFile(t, nil))

	require.NoError(t, err)
	require.Equal(t, "demo-project", account.ProjectID)
	require.Equal(t, "pusher@demo-project.iam.example.test", account.ClientEmail)
	_, err = account.SigningKey()
	require.NoError(t, err)
}

func TestParseServiceAccount_RefusesAFileThatIsNotAServiceAccountKey(t *testing.T) {
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	for name, data := range map[string][]byte{
		"not json":       []byte("hello"),
		"another type":   serviceAccountFile(t, map[string]any{"type": "authorized_user"}),
		"no type":        serviceAccountFile(t, map[string]any{"type": nil}),
		"no project":     serviceAccountFile(t, map[string]any{"project_id": nil}),
		"no email":       serviceAccountFile(t, map[string]any{"client_email": nil}),
		"no key":         serviceAccountFile(t, map[string]any{"private_key": nil}),
		"key is no pem":  serviceAccountFile(t, map[string]any{"private_key": "not a key"}),
		"key is not rsa": serviceAccountFile(t, map[string]any{"private_key": pemOf(t, ecKey)}),
		"key is garbage": serviceAccountFile(t, map[string]any{"private_key": "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParseServiceAccount(data)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.NotContains(t, err.Error(), "BEGIN")
			require.NotContains(t, err.Error(), "MII")
		})
	}
}

func TestPushMessage_DataCarriesTheFourKeysOnly(t *testing.T) {
	data := domain.PushMessage{Token: "device-token", Title: "Approval", Body: "A card is waiting", Href: "#/inbox", Remote: "remote-1"}.Data()

	require.Equal(t, map[string]string{"title": "Approval", "body": "A card is waiting", "href": "#/inbox", "remote": "remote-1"}, data)
}

func TestPushMessage_DataCleansBidiAndCuttingKeepsItUnder3KB(t *testing.T) {
	message := domain.PushMessage{
		Token:  "device-token",
		Title:  "\u202eAppro\u0000val\u200b\n",
		Body:   strings.Repeat("é\u2066x\u2069", 5000),
		Href:   "#/goals/" + strings.Repeat("a", 5000),
		Remote: "\u200fremote\u2028-1",
	}

	data := message.Data()

	require.Equal(t, "Approval", data["title"])
	require.Equal(t, "remote-1", data["remote"])
	require.NotContains(t, data["body"], "\u2066")
	require.NotEmpty(t, data["body"])
	require.NotEmpty(t, data["href"])
	for _, value := range data {
		require.True(t, utf8.ValidString(value))
	}
	encoded, err := json.Marshal(data)
	require.NoError(t, err)
	require.Less(t, len(encoded), 3*1024)
	require.Len(t, data, 4)
}

func TestPushMessage_DataCutsOnWholeCharacters(t *testing.T) {
	data := domain.PushMessage{Title: "t", Body: strings.Repeat("日", 4000), Href: "h", Remote: "r"}.Data()

	require.True(t, utf8.ValidString(data["body"]))
	require.NotEmpty(t, data["body"])
}

func TestServiceAccount_NeverPrintsItsPrivateKey(t *testing.T) {
	data := serviceAccountFile(t, nil)
	account, err := domain.ParseServiceAccount(data)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(data, &raw))
	key := raw["private_key"].(string)
	body := strings.Trim(strings.Split(key, "-----")[2], "\n")
	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("account", "account", account)
	var logJSON strings.Builder
	slog.New(slog.NewJSONHandler(&logJSON, nil)).Info("account", slog.Any("account", account))
	encoded, err := json.Marshal(account)
	require.NoError(t, err)
	legacy, err := stdjson.Marshal(account)
	require.NoError(t, err)

	for name, shown := range map[string]string{
		"%v":       fmt.Sprintf("%v", account),
		"%+v":      fmt.Sprintf("%+v", account),
		"%#v":      fmt.Sprintf("%#v", account),
		"%s":       fmt.Sprintf("%s", account),
		"slog":     logged.String(),
		"slogjson": logJSON.String(),
		"json v2":  string(encoded),
		"json v1":  string(legacy),
	} {
		require.NotContains(t, shown, body, name)
		require.NotContains(t, shown, "BEGIN", name)
	}
	_, err = account.SigningKey()
	require.NoError(t, err)
}
