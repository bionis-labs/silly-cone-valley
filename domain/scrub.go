package domain

import "regexp"

const (
	authorizationForm  = `(?:proxy-)?authorization\s*[:=]\s*(?:(?:token|bearer|basic)\s+)?`
	secretNames        = `(?:SECRET|TOKEN|PASSWORD|PASSWD|PASSPHRASE|API[_-]?KEY|PRIVATE[_-]?KEY|ACCESS[_-]?KEY|AUTHORIZATION)`
	urlCredentialsForm = `(://)(?:[^\s/?#]*|[^\s/?#:.]+:[^\s@]*)@`
)

var secretPatterns = []struct {
	pattern *regexp.Regexp
	with    string
}{
	{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`), "[private key]"},
	{regexp.MustCompile(`\b(?:github_pat_[A-Za-z0-9_]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|sk-[A-Za-z0-9_-]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{30,})`), "[secret]"},
	{regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{16,}`), "${1}[secret]"},
	{regexp.MustCompile(`(?i)([A-Z0-9_-]*` + secretNames + `[A-Z0-9_-]*\\*["']\s*:\s*)(?:"(?:\\.|[^"\\])*(?:"|$)|'(?:\\.|[^'\\])*(?:'|$)|\\+"[^"]*(?:"|$))`), `${1}"[secret]"`},
	{regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:SECRET|TOKEN|PASSWORD|PASSWD|API_?KEY|PRIVATE_KEY|ACCESS_KEY)[A-Z0-9_]*)(\s*[=:]\s*)\S+`), "${1}${2}[secret]"},
	{regexp.MustCompile(urlCredentialsForm), "${1}[secret]@"},
	{regexp.MustCompile(`(?i)(` + authorizationForm + `)\S+`), "${1}[secret]"},
}

func scrubSecrets(text string) string {
	for _, rule := range secretPatterns {
		text = rule.pattern.ReplaceAllString(text, rule.with)
	}
	return text
}
