package domain

import (
	"fmt"
	"strings"
)

const (
	maxBoardNameRunes  = 40
	maxBoardTitleRunes = 60
)

type BoardRow struct {
	Name    string
	Role    Role
	Doing   string
	Project string
	Waiting int
	Busy    bool
}

func TeamBoardSection(marker string, rows []BoardRow) string {
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("===== TEAM " + marker + " BEGIN =====\nWho is on what right now (the engine writes this list; use it to see who is free before you plan or answer):\n")
	for _, row := range rows {
		b.WriteString(boardLine(row) + "\n")
	}
	b.WriteString("===== TEAM " + marker + " END =====")
	return b.String()
}

func boardLine(row BoardRow) string {
	name := boardText(row.Name, maxBoardNameRunes)
	line := fmt.Sprintf("- %s, %s: ", name, row.Role.String())
	switch {
	case row.Doing == "" && row.Busy:
		line += "busy"
	case row.Doing == "":
		line += "free"
	default:
		line += "working on " + quoted(boardText(row.Doing, maxBoardTitleRunes))
		if row.Project != "" {
			line += " in " + boardText(row.Project, maxBoardNameRunes)
		}
	}
	if row.Waiting > 0 {
		line += fmt.Sprintf("; %d more waiting for them", row.Waiting)
	}
	return line
}

func boardText(s string, most int) string {
	return ClipAtWord(OneLine(VisibleText(s)), most)
}
