package diff

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/styles"
)

// tabWidth is what a tab is shown as. Tabs are only expanded for display, the texts are compared as they are.
const tabWidth = 4

// minWidth is the narrowest a diff is wrapped at, narrower and a line is more marker than text.
const minWidth = 12

// Render draws the hunks as a unified diff, one row per line of the terminal: a header per hunk, then its lines
// each with a + or - marker, or a space when unchanged. A line longer than width is wrapped, its continuation rows
// have a blank marker.
func Render(hunks []Hunk, width int) []string {
	width = max(width, minWidth)
	var rows []string
	for _, h := range hunks {
		rows = append(rows, styles.DiffHunk.Render(ansi.Truncate(header(h), width, "…")))
		for _, l := range h.Lines {
			style, marker := styles.DiffContext, " "
			switch l.Op {
			case Insert:
				style, marker = styles.DiffAdded, "+"
			case Delete:
				style, marker = styles.DiffRemoved, "-"
			}
			text := strings.ReplaceAll(l.Text, "\t", strings.Repeat(" ", tabWidth))
			for i, part := range strings.Split(ansi.Hardwrap(text, width-2, true), "\n") {
				m := marker
				if i > 0 {
					m = " "
				}
				rows = append(rows, style.Render(m+" "+part))
			}
		}
	}
	return rows
}

func header(h Hunk) string {
	return fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
}
