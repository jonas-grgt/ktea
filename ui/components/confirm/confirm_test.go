package confirm

import (
	"github.com/jonas-grgt/ktea/tests"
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

	t.Run("an action of its own", func(t *testing.T) {
		m := New()
		m.OpenWithAction("Register", "this registers the schema", "Register", func() tea.Msg { return deletedMsg{} })

		render := ansi.Strip(m.View("", 80, 20))
		assert.Regexp(t, "Register!\\W+Cancel.", render)
		assert.Contains(t, render, "r register")

		m.Update(press('d'))
		assert.Nil(t, m.Update(press(tea.KeyEnter)), "d is not the key of this action")

		m.OpenWithAction("Register", "this registers the schema", "Register", func() tea.Msg { return deletedMsg{} })
		m.Update(press('r'))
		cmd := m.Update(press(tea.KeyEnter))
		assert.IsType(t, deletedMsg{}, cmd())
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

func TestIntercept(t *testing.T) {
	t.Run("closed popup takes nothing", func(t *testing.T) {
		_, ok := New().Intercept(press(tea.KeyEnter))

		assert.False(t, ok)
	})

	t.Run("open popup takes key presses", func(t *testing.T) {
		m := open()

		_, ok := m.Intercept(press(tea.KeyEscape))

		assert.True(t, ok)
		assert.False(t, m.IsOpen(), "the key reached the popup")
	})

	t.Run("open popup drops mouse events", func(t *testing.T) {
		m := open()

		cmd, ok := m.Intercept(tea.MouseClickMsg{Button: tea.MouseLeft})

		assert.True(t, ok)
		assert.Nil(t, cmd)
		assert.True(t, m.IsOpen())
	})

	t.Run("open popup lets other messages through", func(t *testing.T) {
		_, ok := open().Intercept(deletedMsg{})

		assert.False(t, ok)
	})
}
