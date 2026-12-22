package ui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	lg "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/mouse"
)

func TestOverlay(t *testing.T) {
	t.Run("draws the modal in the center", func(t *testing.T) {
		got := ui.Overlay("aaaaaa\nbbbbbb\ncccccc", "XX", 6, 3)

		assert.Equal(t, "aaaaaa\nbbXXbb\ncccccc", ansi.Strip(got))
	})

	t.Run("pads short lines and adds missing ones", func(t *testing.T) {
		got := ui.Overlay("a", "XX\nY", 6, 4)

		assert.Equal(t, "a\n  XX\n  Y ", ansi.Strip(got))
	})

	t.Run("keeps wide characters cut by the modal from shifting the line", func(t *testing.T) {
		// columns: a, 界 on 1-2, b on 3, 界 on 4-5, c
		onTheLeft := ui.Overlay("a界b界c", "XX", 6, 1)
		onTheRight := ui.Overlay("a界b界c", "XX", 8, 1)

		assert.Equal(t, "a XX界c", ansi.Strip(onTheLeft))
		assert.Equal(t, "a界XX c", ansi.Strip(onTheRight))
	})

	t.Run("keeps the style of the text around the modal", func(t *testing.T) {
		red := lg.NewStyle().Foreground(lg.Color("1"))

		got := ui.Overlay(red.Render("aaaaaa"), "XX", 6, 1)

		assert.Contains(t, got, "\x1b[31maa")
		right := got[strings.Index(got, "XX"):]
		assert.Less(t, strings.Index(right, "\x1b[31m"), strings.Index(right, "aa"))
	})

	t.Run("only the modal can be clicked", func(t *testing.T) {
		base := mouse.Mark("overlay-test-base", "aaaaaa")

		screen := tests.Screen(t, ui.Overlay(base, mouse.Mark("overlay-test-modal", "XX"), 6, 1))

		assert.True(t, mouse.In("overlay-test-modal", tests.Click(t, screen, "XX")))
		assert.False(t, mouse.In("overlay-test-base", tea.MouseClickMsg{X: 0, Y: 0}))
	})
}
