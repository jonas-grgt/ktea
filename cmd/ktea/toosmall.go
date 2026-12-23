package main

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jonas-grgt/ktea/styles"
)

const (
	// minWindowWidth fits the tab bar (all tabs plus the help hint) without cutting it off.
	minWindowWidth = 90
	// minWindowHeight fits the logo, the tab bar, the footer and a page with a few table rows.
	minWindowHeight = 24
)

// windowTooSmall reports whether the window is smaller than ktea can render.
// A window of 0x0 means no size was received yet, which is not too small.
func (m *Model) windowTooSmall() bool {
	w, h := m.ktx.WindowWidth, m.ktx.WindowHeight
	if w == 0 && h == 0 {
		return false
	}
	return w < minWindowWidth || h < minWindowHeight
}

// tooSmallView asks to enlarge the window, in place of the UI. The dimension that is too small is flagged.
func (m *Model) tooSmallView() string {
	w, h := m.ktx.WindowWidth, m.ktx.WindowHeight
	warn := lipgloss.NewStyle().Foreground(styles.Current.Error).Bold(true)
	mark := func(val, min int) string {
		s := fmt.Sprint(val)
		if val < min {
			return warn.Render(s)
		}
		return s
	}

	lines := []string{
		warn.Render("Terminal too small"),
		fmt.Sprintf("Current:  %sx%s", mark(w, minWindowWidth), mark(h, minWindowHeight)),
		fmt.Sprintf("Required: %dx%d", minWindowWidth, minWindowHeight),
		"Enlarge the window to continue.",
	}

	// a tiny window gets shorter text instead of wrapped text
	if w < 34 {
		lines = []string{
			warn.Render("Too small"),
			fmt.Sprintf("%sx%s < %dx%d", mark(w, minWindowWidth), mark(h, minWindowHeight), minWindowWidth, minWindowHeight),
		}
	}
	if h < len(lines) {
		lines = lines[:max(h, 1)]
	}

	for i, l := range lines {
		lines[i] = ansi.Truncate(l, max(w, 1), "")
	}

	return lipgloss.Place(max(w, 1), max(h, 1), lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
}
