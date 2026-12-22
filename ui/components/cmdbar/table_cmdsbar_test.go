package cmdbar

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestTableCmdsBar(t *testing.T) {
	t.Run("Toggle between widgets resets previous widget state", func(t *testing.T) {
		sortByCmdBar := NewSortByCmdBar(
			[]SortLabel{
				{Label: "Name", Direction: Desc},
				{Label: "Size", Direction: Desc},
			},
			WithSortSelectedCallback(func(label SortLabel) {}),
		)
		cmdBar := NewTableCmdsBar(
			NewSearchCmdBar("Search Consumer Group"),
			NewNotifierCmdBar("notifier"),
			sortByCmdBar,
		)

		cmdBar.Update(tests.Key(tea.KeyF3))
		render := ansi.Strip(cmdBar.View(tests.Kontext, tests.Renderer))
		assert.Contains(t, render, "Name ▼")

		cmdBar.Update(tests.Key('/'))
		render = ansi.Strip(cmdBar.View(tests.Kontext, tests.Renderer))
		assert.Contains(t, render, "┃ >")
		assert.NotContains(t, render, "Name ▼")

		cmdBar.Update(tests.Key(tea.KeyF3))
		render = ansi.Strip(cmdBar.View(tests.Kontext, tests.Renderer))
		assert.Contains(t, render, "Name ▼")
		assert.NotContains(t, render, "┃ >")

		cmdBar.Update(tests.Key('/'))
		cmdBar.Update(tests.Key('/'))
		render = ansi.Strip(cmdBar.View(tests.Kontext, tests.Renderer))
		assert.NotContains(t, render, "┃ >")
		assert.NotContains(t, render, "Name ▼")
	})
}
