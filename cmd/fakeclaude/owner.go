package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	askPlanMarker   = "[askplan]"
	askReviewMarker = "[askreview]"
	askRoomMarker   = "[askroom]"
	answerPrefix    = "Answer to "
	answerInTurnFor = 30 * time.Second
)

func ownerAskArguments(header string, blocking bool) string {
	return fmt.Sprintf(`{"questions":[{"header":%q,"question":"Which store should the cache use?","options":[{"label":"SQLite","description":"One file next to the app."},{"label":"Postgres","description":"The database we already run."}],"recommended":["SQLite"]}],"why":"It decides where the cache lives. Meanwhile I do the parts that do not depend on it.","blocking":%t}`, header, blocking)
}

func (f *fake) askOwner(header string, blocking bool) string {
	reply, err := f.hookedCall("owner_ask", ownerAskArguments(header, blocking))
	if err != nil {
		return "owner_ask failed: " + err.Error()
	}
	return reply.text
}

func (f *fake) askAndGoOnTurn() {
	f.init()
	f.text(f.askOwner("Cache store", false))
	f.text("Going on with the parts the answer does not change.")
	if answer, ok := f.answerInTurn(answerInTurnFor); ok {
		first, _, _ := strings.Cut(answer, "\n")
		f.text("Read the answer in the same turn: " + first)
	}
	f.result("asked", false, "completed")
}

func (f *fake) answerInTurn(wait time.Duration) (string, bool) {
	for i, msg := range f.later {
		if text := userText(msg); strings.HasPrefix(text, answerPrefix) {
			f.later = slices.Delete(f.later, i, i+1)
			return text, true
		}
	}
	deadline := time.After(wait)
	for {
		select {
		case msg, ok := <-f.in:
			if !ok {
				return "", false
			}
			switch msg["type"] {
			case "control_request":
				f.handleControl(msg)
			case "user":
				if text := userText(msg); strings.HasPrefix(text, answerPrefix) {
					return text, true
				}
			}
		case <-deadline:
			return "", false
		}
	}
}

func (f *fake) askAndEndTurn(header string) {
	f.init()
	f.text(f.askOwner(header, true))
	f.result("waiting for the owner's answer", false, "completed")
}
