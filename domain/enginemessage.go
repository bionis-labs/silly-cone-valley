package domain

import "strings"

const (
	PullBriefingOpening      = "GitHub activity the owner's watch just saw:"
	AmendmentRejectedOpening = "The change you proposed to goal "
	AmendmentApprovedOpening = "The change to goal "
	RequestTakenUpOpening    = "The owner took up your request: "
	RequestNotTakenUpOpening = "The owner did not take up your request: "
	handedQuestion           = "Question "
	handedFor                = " for "
	answerToQuestion         = "Answer to question "
	answerAsked              = " (you asked "
	answerAskedAt            = "at "
	answerFrom               = "), from "
	askAnsweredByOwner       = "the owner"
	askDismissed             = "The owner dismissed your "
)

type EngineMessageKind string

const (
	EngineBriefing  EngineMessageKind = "briefing"
	EngineNews      EngineMessageKind = "news"
	ColleagueAnswer EngineMessageKind = "colleague_answer"
)

type EngineMessage struct {
	Kind EngineMessageKind
	From string
}

func EngineMessageOf(message string) (EngineMessage, bool) {
	line := FirstLine(message)
	if name, ok := answeringColleague(line); ok {
		return EngineMessage{Kind: ColleagueAnswer, From: name}, true
	}
	_, scheduled := ScheduleNoticeOf(message)
	switch {
	case scheduled, line == PullBriefingOpening, namesUUID(line, handedQuestion, handedFor):
		return EngineMessage{Kind: EngineBriefing}, true
	case namesUUID(line, askDismissed+string(AskQuestion)+" ", " "),
		namesUUID(line, askDismissed+string(AskPlan)+" ", " "),
		namesUUID(line, AmendmentRejectedOpening, " "),
		namesUUID(line, AmendmentApprovedOpening, " "),
		strings.HasPrefix(line, RequestTakenUpOpening),
		strings.HasPrefix(line, RequestNotTakenUpOpening):
		return EngineMessage{Kind: EngineNews}, true
	}
	return EngineMessage{}, false
}

func namesUUID(line, before, after string) bool {
	rest, ok := strings.CutPrefix(line, before)
	id, _, named := strings.Cut(rest, after)
	_, err := parseUUID("id", id)
	return ok && named && err == nil
}

func answeringColleague(line string) (string, bool) {
	if !namesUUID(line, answerToQuestion, answerAsked) {
		return "", false
	}
	_, where, _ := strings.Cut(line, answerAsked)
	_, name, found := strings.CutLast(where, answerFrom)
	name = OneLine(strings.TrimSuffix(name, ":"))
	if !found || strings.HasPrefix(where, answerAskedAt) || name == askAnsweredByOwner {
		return "", false
	}
	return name, true
}
