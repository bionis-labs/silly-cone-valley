package memory

import (
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (r Recollection) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Memory of %s (%s).\n", r.Persona, r.Role)
	if len(r.Notes) == 0 && len(r.Log) == 0 {
		b.WriteString("Nothing matches.\n")
		return b.String()
	}
	if len(r.Notes) > 0 {
		b.WriteString("\nNotes:\n")
		for _, n := range r.Notes {
			fmt.Fprintf(&b, "- %s (%s): %s\n", n.Title, domain.LocalDate(n.At, r.Zone), domain.OneLine(n.Text))
		}
	}
	if len(r.Log) > 0 {
		b.WriteString("\nWork log, newest first:\n")
		for _, e := range r.Log {
			fmt.Fprintf(&b, "- %s %s: %s\n", domain.LocalStamp(e.At, r.Zone), domain.OneLine(e.Subject), domain.OneLine(e.Text))
		}
	}
	return b.String()
}
