package desktop

import (
	"fmt"
	"os/exec"
	"strings"
)

func Alert(title, message string) {
	script := fmt.Sprintf("display alert %s message %s as critical buttons {\"OK\"} default button \"OK\"", appleScriptText(title), appleScriptText(message))
	_ = exec.Command("/usr/bin/osascript", "-e", script).Run()
}

func appleScriptText(text string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(text) + `"`
}
