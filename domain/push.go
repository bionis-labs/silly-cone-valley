package domain

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const pushDataLimit = 3000

var pushKeys = []string{"title", "body", "href", "remote"}

type FirebaseSettings struct {
	ProjectID string
	AppID     string
	APIKey    string
	SenderID  string
}

type jsonObject map[string]any

func (o jsonObject) text(name string) string {
	text, _ := o[name].(string)
	return text
}

func (o jsonObject) object(name string) jsonObject {
	child, _ := o[name].(map[string]any)
	return child
}

func (o jsonObject) objects(name string) []jsonObject {
	var out []jsonObject
	list, _ := o[name].([]any)
	for _, item := range list {
		if child, ok := item.(map[string]any); ok {
			out = append(out, child)
		}
	}
	return out
}

func ParseGoogleServices(data []byte, packageName string) (FirebaseSettings, error) {
	var file jsonObject
	if err := json.Unmarshal(data, &file); err != nil || file == nil {
		return FirebaseSettings{}, invalid("google_services", "is not a google-services.json file")
	}
	info := file.object("project_info")
	if info.text("project_id") == "" || info.text("project_number") == "" {
		return FirebaseSettings{}, invalid("google_services", "has no project id or project number")
	}
	for _, client := range file.objects("client") {
		clientInfo := client.object("client_info")
		if clientInfo.object("android_client_info").text("package_name") != packageName {
			continue
		}
		keys := client.objects("api_key")
		if clientInfo.text("mobilesdk_app_id") == "" || len(keys) == 0 || keys[0].text("current_key") == "" {
			return FirebaseSettings{}, invalid("google_services", "has no app id or API key for the app")
		}
		return FirebaseSettings{
			ProjectID: info.text("project_id"),
			AppID:     clientInfo.text("mobilesdk_app_id"),
			APIKey:    keys[0].text("current_key"),
			SenderID:  info.text("project_number"),
		}, nil
	}
	return FirebaseSettings{}, invalid("google_services", fmt.Sprintf("is not for the app %s", packageName))
}

type ServiceAccount struct {
	ProjectID   string
	ClientEmail string
	PrivateKey  Secret
}

func ParseServiceAccount(data []byte) (ServiceAccount, error) {
	var file jsonObject
	if err := json.Unmarshal(data, &file); err != nil || file == nil {
		return ServiceAccount{}, invalid("service_account", "is not a service account key file")
	}
	account := ServiceAccount{ProjectID: file.text("project_id"), ClientEmail: file.text("client_email"), PrivateKey: NewSecret(file.text("private_key"))}
	if file.text("type") != "service_account" || account.ProjectID == "" || account.ClientEmail == "" || account.PrivateKey.Empty() {
		return ServiceAccount{}, invalid("service_account", "is not a service account key file")
	}
	if _, err := account.SigningKey(); err != nil {
		return ServiceAccount{}, err
	}
	return account, nil
}

func (a ServiceAccount) SigningKey() (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(a.PrivateKey.Reveal()))
	if block == nil {
		return nil, invalid("service_account", "has a private key that is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, invalid("service_account", "has a private key that is not PKCS8")
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, invalid("service_account", "has a private key that is not RSA")
	}
	return key, nil
}

type PushMessage struct {
	Token  string
	Title  string
	Body   string
	Href   string
	Remote string
}

func (m PushMessage) Data() map[string]string {
	data := map[string]string{
		"title":  dropInvisible(m.Title),
		"body":   dropInvisible(m.Body),
		"href":   dropInvisible(m.Href),
		"remote": dropInvisible(m.Remote),
	}
	for {
		encoded, err := json.Marshal(data)
		if err != nil || len(encoded) <= pushDataLimit {
			return data
		}
		longest := slices.MaxFunc(pushKeys, func(a, b string) int { return len(data[a]) - len(data[b]) })
		data[longest] = cutBytes(data[longest], min(len(encoded)-pushDataLimit, max(1, len(data[longest])/2)))
	}
}

func cutBytes(text string, drop int) string {
	end := max(0, len(text)-drop)
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return strings.TrimSpace(text[:end])
}
