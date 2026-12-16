package vaultfs

import (
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	logFields    = 4
	followFormat = "--format=%H%x00%at%x00%an%x00%s"
)

type stepKind int

const (
	stepEdited stepKind = iota
	stepCreated
	stepDeleted
	stepMoved
)

type logStep struct {
	revision records.Revision
	kind     stepKind
	from     string
	to       string
}

func followArgs(p string, limit int) []string {
	args := []string{"log", "--follow", "--no-color", "-z", "--name-status"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	return append(args, followFormat, "--", p)
}

func followed(out []byte, p string) []logStep {
	tokens := strings.Split(string(out), "\x00")
	var steps []logStep
	current := p
	for i := 0; i+logFields <= len(tokens); {
		revision, ok := revisionOf(tokens[i : i+logFields])
		if !ok {
			break
		}
		i += logFields
		if i >= len(tokens) || !strings.HasPrefix(tokens[i], "\n") {
			continue
		}
		status := tokens[i][1:]
		i++
		names := 1
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			names = 2
		}
		if status == "" || i+names > len(tokens) {
			break
		}
		got := tokens[i : i+names]
		i += names
		step := logStep{revision: revision, to: got[len(got)-1]}
		if step.to != current {
			continue
		}
		if _, err := recordIDOf(step.to); err != nil {
			break
		}
		switch status[0] {
		case 'M', 'T':
			step.kind = stepEdited
		case 'A':
			step.kind = stepCreated
		case 'D':
			step.kind = stepDeleted
		case 'C':
			step.kind = stepCreated
			steps = append(steps, step)
			return steps
		case 'R':
			step.kind, step.from = stepMoved, got[0]
			if _, err := recordIDOf(step.from); err != nil {
				step.kind, step.from = stepCreated, ""
				steps = append(steps, step)
				return steps
			}
			current = step.from
		default:
			return steps
		}
		steps = append(steps, step)
	}
	return steps
}

func revisionOf(header []string) (records.Revision, bool) {
	seconds, err := strconv.ParseInt(header[1], 10, 64)
	if _, hashErr := domain.ParseGitHash(header[0]); err != nil || hashErr != nil {
		return records.Revision{}, false
	}
	return records.Revision{Commit: header[0], At: time.Unix(seconds, 0).UTC(), Author: header[2], Subject: header[3]}, true
}

func revisionsOf(steps []logStep, limit int) []records.Revision {
	revisions := make([]records.Revision, 0, min(limit, len(steps)))
	for _, step := range steps[:min(limit, len(steps))] {
		revisions = append(revisions, step.revision)
	}
	return revisions
}
