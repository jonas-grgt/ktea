// Package mouse finds what a click lands on. Views mark their clickable parts with Mark, the root view
// passes the whole screen through Scan, which records where each mark ended up and removes the marks.
// Update then asks with In or Get whether a mouse event falls within a mark of the last rendered screen.
package mouse

import (
	"regexp"

	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"
)

func init() {
	zone.NewGlobal()
}

// Mark wraps s in zero-width marks, so Scan can find where s is drawn on the screen.
func Mark(id, s string) string {
	return zone.Mark(id, s)
}

// marks matches the zero-width sequences that Mark adds.
var marks = regexp.MustCompile("\x1b\\[[0-9]+z")

// Strip removes the marks from s, so nothing in it can be clicked.
func Strip(s string) string {
	return marks.ReplaceAllString(s, "")
}

// Scan records the position of the marks in the screen s and returns s without them.
// It is called once per frame, on the whole screen. The positions are recorded in the background,
// so they are known shortly after, at the latest when the next mouse event arrives.
func Scan(s string) string {
	return zone.Scan(s)
}

// Get is the position of the mark id on the last scanned screen, nil when it was not drawn.
func Get(id string) *zone.ZoneInfo {
	return zone.Get(id)
}

// In reports whether msg falls within the mark id on the last scanned screen.
func In(id string, msg tea.MouseMsg) bool {
	return zone.Get(id).InBounds(msg)
}
