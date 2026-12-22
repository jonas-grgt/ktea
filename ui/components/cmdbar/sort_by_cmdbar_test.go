package cmdbar

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/stretchr/testify/assert"
	"testing"
)

func newTestBar(callback SortSelectedCallback) *SortByCmdBar {
	return NewSortByCmdBar(
		[]SortLabel{
			{
				Label:     "Name",
				Direction: Desc,
			},
			{
				Label:     "Size",
				Direction: Desc,
			},
			{
				Label:     "Date",
				Direction: Desc,
			},
			{
				Label:     "Type",
				Direction: Desc,
			},
		},
		WithSortSelectedCallback(callback),
	)
}

func TestSortByCmdBar(t *testing.T) {

	t.Run("Renders all options", func(t *testing.T) {
		bar := newTestBar(func(label SortLabel) {})

		render := ansi.Strip(bar.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, `
┏━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓
┃   Name ▼     Size ▼     Date ▼     Type ▼                                                        ┃
┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛`, render)
	})

	t.Run("Sorted by", func(t *testing.T) {
		bar := newTestBar(func(label SortLabel) {
		})

		bar.Update(tests.Key(tea.KeyRight))

		assert.Equal(t, SortLabel{
			Label:     "Name",
			Direction: Desc,
		}, bar.SortedBy())

		bar.Update(tests.Key(tea.KeyRight))
		bar.Update(tests.Key(tea.KeyLeft))
		bar.Update(tests.Key(tea.KeyLeft))
		bar.Update(tests.Key(tea.KeyRight))

		bar.Update(tests.Key(tea.KeyEnter))

		assert.Equal(t, SortLabel{
			Label:     "Size",
			Direction: Desc,
		}, bar.SortedBy())
	})

	t.Run("Enter selects new sorting", func(t *testing.T) {
		var selectedLabel SortLabel
		bar := newTestBar(func(label SortLabel) {
			selectedLabel = label
		})
		bar.Update(tests.Key(tea.KeyRight))

		bar.Update(tests.Key(tea.KeyEnter))

		assert.Equal(t, SortLabel{
			Label:     "Size",
			Direction: Desc,
		}, selectedLabel)
	})

	t.Run("Enter selected toggles sorting directions", func(t *testing.T) {
		var selectedLabel SortLabel
		bar := newTestBar(func(label SortLabel) {
			selectedLabel = label
		})

		bar.Update(tests.Key(tea.KeyRight))

		bar.Update(tests.Key(tea.KeyEnter))
		bar.Update(tests.Key(tea.KeyEnter))

		assert.Equal(t, SortLabel{
			Label:     "Size",
			Direction: Asc,
		}, selectedLabel)
	})
}
