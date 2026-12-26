package domain

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxLineComments      = 50
	MaxLineQuoteRunes    = 200
	maxLineCommentRunes  = 4000
	maxLineCommentsRunes = 40000
)

const (
	LineOnNewSide = "new"
	LineOnOldSide = "old"
)

type LineComment struct {
	Path  string
	Side  string
	Line  int
	Quote string
	Text  string
}

func ParseLineComments(in []LineComment) ([]LineComment, error) {
	if len(in) == 0 || len(in) > MaxLineComments {
		return nil, invalid("comments", "got "+strconv.Itoa(len(in))+", send 1 to "+strconv.Itoa(MaxLineComments)+" at a time")
	}
	out := make([]LineComment, len(in))
	for i, c := range in {
		c.Text = strings.TrimSpace(strings.ReplaceAll(c.Text, "\r\n", "\n"))
		field := "comment " + strconv.Itoa(i+1)
		switch {
		case c.Path == "" || utf8.RuneCountInString(c.Path) > maxLineRunes || strings.ContainsRune(c.Path, 0):
			return nil, invalid(field, "the path is 1 to "+strconv.Itoa(maxLineRunes)+" characters")
		case c.Side != LineOnNewSide && c.Side != LineOnOldSide:
			return nil, invalid(field, "the side is new or old")
		case c.Line < 1:
			return nil, invalid(field, "the line is a number from 1")
		case utf8.RuneCountInString(c.Quote) > MaxLineQuoteRunes || strings.ContainsRune(c.Quote, 0):
			return nil, invalid(field, "the quoted line is at most "+strconv.Itoa(MaxLineQuoteRunes)+" characters")
		case c.Text == "" || utf8.RuneCountInString(c.Text) > maxLineCommentRunes:
			return nil, invalid(field, "the text is 1 to "+strconv.Itoa(maxLineCommentRunes)+" characters")
		case strings.ContainsFunc(c.Text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }):
			return nil, invalid(field, "the text has control characters")
		}
		out[i] = c
	}
	if written := utf8.RuneCountInString(WrittenLineComments(out)); written > maxLineCommentsRunes {
		return nil, invalid("comments", fmt.Sprintf("are %d characters written out and at most %d fit, so send fewer or shorter ones", written, maxLineCommentsRunes))
	}
	return out, nil
}

func WrittenLineComments(comments []LineComment) string {
	var b strings.Builder
	for i, c := range comments {
		fmt.Fprintf(&b, "%d. %s\n   The line in the file, as data: %s\n   The owner's comment: %s\n", i+1, c.Place(), strconv.Quote(c.Quote), strings.ReplaceAll(c.Text, "\n", "\n   "))
	}
	return b.String()
}

func (c LineComment) Place() string {
	side := ""
	if c.Side == LineOnOldSide {
		side = " of the old file (a removed or unchanged line)"
	}
	return strconv.Quote(c.Path) + " line " + strconv.Itoa(c.Line) + side
}

type CommentRoute string

const (
	CommentsToTask        CommentRoute = "task"
	CommentsToGoal        CommentRoute = "goal"
	CommentsToPullRequest CommentRoute = "pull_request"
)

func (t Task) CommentsRoute(g Goal) (CommentRoute, error) {
	switch {
	case t.delivery.IsZero():
		return "", conflict("nothing has been handed in yet, so there is no line to comment on")
	case t.delivery.InFolders():
		return "", conflict("this task changed a folder and not a commit, so it takes no comments")
	}
	switch t.state {
	case TaskStateVerified:
		if t.InGoal() {
			return "", conflict("this task is still being checked, so send the comments when it has finished")
		}
		return CommentsToTask, nil
	case TaskStateVerifying:
		return "", conflict("this task is still being checked, so send the comments when it has finished")
	case TaskStateActive:
		return "", conflict("the builder is working on this task now, so send the comments when it hands in")
	case TaskStateDone:
		return t.routeWhenDone(g)
	case TaskStateCancelled:
		return "", conflict("this task is cancelled, so it takes no comments")
	case TaskStateFrozen:
		return "", conflict("this task is frozen, so unfreeze it first")
	}
	return "", conflict("this task has nothing waiting for your comments, so wait until it hands in again")
}

func (t Task) routeWhenDone(g Goal) (CommentRoute, error) {
	landings := t.landings
	if t.InGoal() {
		if t.Kind() == KindResearch {
			return "", conflict("a research report is kept in Records, so it takes no comments here")
		}
		if g.Amendable() {
			return CommentsToGoal, nil
		}
		if g.state == GoalStateCancelled {
			return "", conflict("the goal of this task is cancelled, so it takes no comments")
		}
		landings = g.landings
	}
	if slices.ContainsFunc(landings, func(l RootLanding) bool { return l.Landing.pullRequest != "" }) {
		return CommentsToPullRequest, nil
	}
	return "", conflict("this work is finished and has no open pull request, so it takes no comments")
}

type OwnerAsk struct {
	After    int
	Commit   string
	Comments []LineComment
}

func (t Task) OwnerAsk() OwnerAsk {
	return OwnerAsk{After: t.ask.After, Commit: t.ask.Commit, Comments: slices.Clone(t.ask.Comments)}
}

func (t Task) OwnerAskWaits() bool { return len(t.ask.Comments) > 0 && t.attempts == t.ask.After }

func (t Task) SendBack(commit string, comments []LineComment, at time.Time) (Task, []Event, error) {
	if err := t.require("be sent back with comments", TaskStateVerified); err != nil {
		return t, nil, err
	}
	switch {
	case t.goal != "":
		return t, nil, conflict("a goal task is answered by a new task of its goal")
	case commit != t.delivery.Subject().Commit().String():
		return t, nil, ErrOlderCommit
	}
	t.state, t.stalled = TaskStateChangesRequested, ""
	t.ask = OwnerAsk{After: t.attempts, Commit: commit, Comments: slices.Clone(comments)}
	return t, []Event{TaskSentBack{TaskScope: TaskScope{TaskID: t.id}, Commit: commit, Comments: slices.Clone(comments), At: at}}, nil
}

var ErrOlderCommit = conflict("you commented on an older commit than the one handed in, so read the new changes first")
