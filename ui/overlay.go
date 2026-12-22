package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jonas-grgt/ktea/ui/mouse"
)

// Overlay draws modal centered on top of base, within an area of width x height.
// The mouse marks of the modal are kept, those of base are dropped as it cannot be clicked.
func Overlay(base, modal string, width, height int) string {
	modalWidth := lipgloss.Width(modal)
	x := max(0, (width-modalWidth)/2)
	y := max(0, (height-lipgloss.Height(modal))/2)

	// the lines are spliced, lipgloss layers would drop the marks of the modal. The marks of base are
	// removed first, as both halves of a cut line repeat the sequences of the whole line.
	lines := strings.Split(mouse.Strip(base), "\n")
	for i, m := range strings.Split(modal, "\n") {
		for len(lines) <= y+i {
			lines = append(lines, "")
		}
		line := lines[y+i]

		left := ansi.Truncate(line, x, "")
		left += spaces(x - ansi.StringWidth(left))

		rightWidth := max(0, ansi.StringWidth(line)-x-modalWidth)
		right := ansi.TruncateLeft(line, x+modalWidth, "")
		// a wide character cut in half by the modal is left out, spaces take its place
		if ansi.StringWidth(right) > rightWidth {
			right = ansi.TruncateLeft(line, x+modalWidth+1, "")
		}
		right = spaces(rightWidth-ansi.StringWidth(right)) + right

		lines[y+i] = left + ansi.ResetStyle + m + spaces(modalWidth-ansi.StringWidth(m)) + ansi.ResetStyle + right
	}
	return strings.Join(lines, "\n")
}

func spaces(n int) string {
	return strings.Repeat(" ", max(0, n))
}
