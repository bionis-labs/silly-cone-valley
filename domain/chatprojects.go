package domain

import "strings"

const ConversationGuidance = "In this chat you may read the owner's projects and run read-only commands to answer a question or look into a problem. " +
	"Change a project's files only when the owner asks you to in so many words: a change made here has no branch, no review and no push card. " +
	"Otherwise say what should change; the host can suggest it as a goal."

func ProjectsSection(run RunID, projects []Project) string {
	if len(projects) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("===== PROJECTS " + run.String() + " BEGIN =====\nThe owner's projects, with the folder of each root (the engine writes this list):\n")
	for _, p := range projects {
		roots := make([]string, 0, len(p.roots))
		for _, r := range p.roots {
			where := r.id.String() + " at " + r.repository.String()
			if r.IsFolder() {
				where += ", a folder"
			} else {
				where += ", branch " + r.branch.String()
			}
			roots = append(roots, where)
		}
		b.WriteString(OneLine("- "+p.name.String()+": "+strings.Join(roots, "; ")) + "\n")
	}
	b.WriteString("===== PROJECTS " + run.String() + " END =====")
	return b.String()
}
