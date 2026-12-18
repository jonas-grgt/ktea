package confirm

import (
	"ktea/tests"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

type deletedMsg struct{}

func open() *Model {
	m := New()
	m.Open("Delete Topic", "orders will be deleted permanently", func() tea.Msg { return deletedMsg{} })
	return m
}

func press(k tests.AKey) tea.KeyPressMsg {
	return tests.Key(k).(tea.KeyPressMsg)
}

func TestConfirm(t *testing.T) {
	t.Run("closed popup leaves the page as is", func(t *testing.T) {
		m := New()

		assert.False(t, m.IsOpen())
		assert.Equal(t, "base", m.View("base", 80, 20))
	})

	t.Run("open popup shows title, message and choices", func(t *testing.T) {
		render := ansi.Strip(open().View("", 80, 20))

		assert.Contains(t, render, "Delete Topic")
		assert.Contains(t, render, "orders will be deleted permanently")
		assert.Regexp(t, "Delete!\\W+Cancel.", render)
	})

	t.Run("enter without choosing cancels", func(t *testing.T) {
		m := open()

		cmd := m.Update(press(tea.KeyEnter))

		assert.Nil(t, cmd)
		assert.False(t, m.IsOpen())
	})

	t.Run("d then enter confirms", func(t *testing.T) {
		m := open()

		m.Update(press('d'))
		cmd := m.Update(press(tea.KeyEnter))

		assert.IsType(t, deletedMsg{}, cmd())
		assert.False(t, m.IsOpen())
	})

	t.Run("c after d cancels", func(t *testing.T) {
		m := open()

		m.Update(press('d'))
		m.Update(press('c'))
		cmd := m.Update(press(tea.KeyEnter))

		assert.Nil(t, cmd)
	})

	t.Run("esc and F2 close without confirming", func(t *testing.T) {
		for _, k := range []rune{tea.KeyEsc, tea.KeyF2} {
			m := open()
			m.Update(press('d'))

			cmd := m.Update(press(k))

			assert.Nil(t, cmd)
			assert.False(t, m.IsOpen())
		}
	})
}
