package tests

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/ui/mouse"
)

var screens atomic.Int64

// Screen draws view as the whole screen, as the root view of ktea does, so mouse events can be resolved against it.
// It waits until the positions of the clickable parts are recorded and returns the lines without styling.
func Screen(t *testing.T, view string) []string {
	t.Helper()
	done := fmt.Sprintf("tests-screen-%d", screens.Add(1))
	screen := mouse.Scan(view + "\n" + mouse.Mark(done, "end"))
	require.Eventually(t, func() bool { return mouse.Get(done) != nil }, time.Second, time.Millisecond)
	lines := strings.Split(ansi.Strip(screen), "\n")
	return lines[:len(lines)-1]
}

// Click is a left click on the first cell of text on screen.
func Click(t *testing.T, screen []string, text string) tea.MouseClickMsg {
	t.Helper()
	for y, l := range screen {
		if x := strings.Index(l, text); x >= 0 {
			return tea.MouseClickMsg{X: ansi.StringWidth(l[:x]), Y: y, Button: tea.MouseLeft}
		}
	}
	require.FailNow(t, "not on the screen", text)
	return tea.MouseClickMsg{}
}
