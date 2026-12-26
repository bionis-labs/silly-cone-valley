package domain

import (
	"strconv"
	"strings"
	"time"
)

const (
	ColleagueAskTool    = "colleague_ask"
	ColleagueAnswerTool = "colleague_answer"
)

type AskHandOff struct {
	Persona PersonaID
	Run     RunID
	At      time.Time
}

func (h AskHandOff) Handed() bool { return h.Persona != "" }

func (r Role) Colleague() string {
	if r == RoleHost {
		return "the host"
	}
	return r.Indefinite()
}

func parseAskTo(in AskInput, problems *askProblems) {
	if in.To == "" {
		return
	}
	if _, err := ParseRole(string(in.To)); err != nil {
		problems.add("role", "is not a known role")
		return
	}
	if in.Kind == AskPlan {
		problems.add("role", "a colleague is asked questions; propose a plan to the owner with owner_propose")
	}
}

func restoreColleague(s AskSnapshot) error {
	if s.To != "" {
		if _, err := ParseRole(string(s.To)); err != nil {
			return err
		}
	}
	if s.Handed.Handed() && s.To == "" {
		return invalid("handed", "only a colleague question is handed to a persona")
	}
	if s.AnsweredBy != "" && (s.To == "" || s.State != AskStateAnswered) {
		return invalid("answered_by", "only an answered colleague question has a persona who answered it")
	}
	return nil
}

func (a Ask) To() Role { return a.to }

func (a Ask) ForColleague() bool { return a.to != "" }

func (a Ask) HandedTo() AskHandOff { return a.handed }

func (a Ask) AnsweredBy() PersonaID { return a.answeredBy }

func (a Ask) HandTo(persona PersonaID, run RunID, at time.Time) (Ask, []Event, error) {
	if a.to == "" {
		return a, nil, invalid("to", "only a colleague question is handed to a persona")
	}
	if err := a.refuseClosed(); err != nil {
		return a, nil, err
	}
	if persona == a.origin.Persona {
		return a, nil, invalid("persona", "a question is never handed to the persona who asked it")
	}
	if a.handed.Persona == persona && a.handed.Run == run {
		return a, nil, nil
	}
	a.handed = AskHandOff{Persona: persona, Run: run, At: at}
	return a, []Event{AskDelivered{AskID: a.id, RunID: run, Route: AskRouteColleague, Persona: persona, At: at}}, nil
}

func (a Ask) RespondAs(by PersonaID, answer AskAnswer, at time.Time) (Ask, []Event, error) {
	if a.to == "" || a.handed.Persona != by {
		return a, nil, NotFound("question", a.id)
	}
	if err := a.refuseClosed(); err != nil {
		return a, nil, err
	}
	parsed, err := a.parseAnswer(answer)
	if err != nil {
		return a, nil, err
	}
	a.state, a.answer, a.closedAt, a.answeredBy = AskStateAnswered, parsed, at, by
	return a, []Event{AskAnswered{AskID: a.id, Answers: parsed.Picks, Note: parsed.Note, By: by, At: at}}, nil
}

func CheckColleagueAsk(asker Role, persona PersonaID, in AskInput, open []Ask) error {
	if in.To == "" {
		return nil
	}
	if in.To == asker {
		return invalid("role", "you are "+asker.Colleague()+": ask another role, or the owner with owner_ask")
	}
	for _, a := range open {
		if a.Open() && a.origin.Persona == persona && a.to == in.To {
			return conflict("Your question " + a.id.String() + " to " + in.To.Colleague() + " is still open, and every question for one role goes in one ask. " +
				"Wait for its answer, or withdraw it with owner_ask_withdraw and ask again with all your questions in one call.")
		}
	}
	return nil
}

func (p AskPlace) theirs() string {
	title := quoted(ClipAtWord(OneLine(p.Title), maxAskTitleRunes))
	switch {
	case p.In == AskedInConversation:
		return "in a chat with the owner"
	case p.Title == "":
		return ""
	case p.In == AskedInTask || p.In == AskedInResearch:
		return "in the task " + title
	case p.In == AskedInReview:
		return "while reviewing " + title
	case p.In == AskedInPlanning:
		return "while planning " + title
	case p.In == AskedInRoom:
		return "in the war room on " + title
	}
	return ""
}

func (a Ask) HandedText(asker string, askerRole Role, place AskPlace) string {
	id := a.id.String()
	head := handedQuestion + id + handedFor + a.to.Colleague() + ", from " + asker + " (" + askerRole.Colleague() + ")"
	if phrase := place.theirs(); phrase != "" {
		head += ", " + phrase
	}
	lines := []string{
		head + ".",
		"It is a question, not a task: answer from what you know and what you can read, and do not start the work yourself. " +
			"Answer with " + GatewayToolPrefix + ColleagueAnswerTool + ", ask_id " + id + ", one answer per question: pick options by their label, or write your own in other.",
	}
	for i, item := range a.body.Items {
		lines = append(lines, "", strconv.Itoa(i+1)+". "+item.Header+": "+item.Question)
		for _, o := range item.Options {
			line := "   - " + o.Label
			if o.Description != "" {
				line += ": " + o.Description
			}
			for _, r := range item.Recommended {
				if r == o.Label {
					line += " (recommended by " + asker + ")"
				}
			}
			lines = append(lines, line)
			if o.Preview != "" {
				lines = append(lines, "     "+strings.ReplaceAll(o.Preview, "\n", "\n     "))
			}
		}
		if item.MultiSelect {
			lines = append(lines, "   More than one may be picked.")
		}
	}
	if a.why != "" {
		lines = append(lines, "", "Why "+asker+" asks: "+a.why)
	}
	if a.blocking {
		lines = append(lines, "", asker+" waits for your answer.")
	} else {
		lines = append(lines, "", asker+" keeps working meanwhile.")
	}
	return strings.Join(lines, "\n")
}

func (a Ask) AnsweredText(asker string) string {
	return "Answered question " + a.id.String() + ". " + asker + " gets your answer as a message. Go back to what you were doing."
}
