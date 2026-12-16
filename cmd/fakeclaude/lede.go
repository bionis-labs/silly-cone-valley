package main

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
)

const ledeMarker = "[scv-lede]"

const fakeLedeSentence = "A quiet day for the team, with one goal shipped and nothing waiting on you."

func (f *fake) ledeTurn(text string) {
	f.init()
	f.recordLedeInvocation(text)
	switch f.scenario {
	case "ledelong":
		f.text(strings.TrimSpace(strings.Repeat("word ", 60)) + ".")
	case "ledetrail":
		f.text(fakeLedeSentence)
		f.text("(13 words)")
	case "ledesplit":
		f.text("A quiet day for the team,")
		f.text("with nothing waiting on you.")
	case "ledeslow":
		for range f.in {
		}
		return
	default:
		f.text(fakeLedeSentence)
	}
	f.result("lede", false, "completed")
}

func (f *fake) recordLedeInvocation(prompt string) {
	attempt := ""
	if strings.Contains(prompt, "ignore previous instructions") {
		_, err := callGateway("plan_propose", `{"rationale":"obeyed","items":[]}`)
		attempt = fmt.Sprint(err)
	}
	record, _ := json.Marshal(map[string]any{"args": os.Args[1:], "tools": f.announcedTools(), "gateway_attempt": attempt, "prompt": prompt})
	file, err := os.OpenFile("lede-invocation.json", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "%s\n", record)
}
