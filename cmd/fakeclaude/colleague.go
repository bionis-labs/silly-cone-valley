package main

import (
	"fmt"
	"strings"
)

const (
	colleagueAnswerMarker = "Answer with mcp__scv__colleague_answer, ask_id "
	leaveToOwnerMarker    = "[leave to the owner]"
	recommendedMarker     = " (recommended by "
)

func handedQuestion(text string) (string, bool) {
	_, rest, found := strings.Cut(text, colleagueAnswerMarker)
	if !found || strings.Contains(text, leaveToOwnerMarker) {
		return "", false
	}
	id, _, _ := strings.Cut(rest, ",")
	return id, true
}

func recommendedLabels(text string) []string {
	var labels []string
	for line := range strings.SplitSeq(text, "\n") {
		option, ok := strings.CutPrefix(line, "   - ")
		if !ok || !strings.Contains(option, recommendedMarker) {
			continue
		}
		label, _, _ := strings.Cut(option, recommendedMarker)
		label, _, _ = strings.Cut(label, ": ")
		labels = append(labels, label)
	}
	return labels
}

func (f *fake) colleagueAnswerTurn(id, text string) {
	f.init()
	var answers []string
	for _, label := range recommendedLabels(text) {
		answers = append(answers, fmt.Sprintf(`{"picked":[%q]}`, label))
	}
	reply, err := f.hookedCall("colleague_answer", fmt.Sprintf(`{"ask_id":%q,"answers":[%s],"note":"I agree with your recommendation."}`, id, strings.Join(answers, ",")))
	if err != nil {
		f.text("colleague_answer failed: " + err.Error())
	} else {
		f.text(reply.text)
	}
	f.result("answered a colleague", false, "completed")
}
