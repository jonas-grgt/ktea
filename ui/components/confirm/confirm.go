// Package confirm asks, in a popup, to confirm a destructive action such as a delete.
package confirm

import (
	"strings"

	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	lg "charm.land/lipgloss/v2"
)

const maxWidth = 72

// Model is a confirmation popup. It is closed until Open is called; while open
// it takes all key presses and mouse events, so the page routes them through Intercept.
type Model struct {
	title     string
	message   string
	onConfirm tea.Cmd
	choice    *huh.Confirm
	// action is what confirming does, shown on the button and the key hint
	action string
}

func New() *Model {
	return &Model{}
}

// Open shows the popup. onConfirm runs when the user confirms; cancelling runs nothing.
// Cancel is selected initially, so a stray enter never confirms.
func (m *Model) Open(title, message string, onConfirm tea.Cmd) {
	m.OpenWithAction(title, message, "Delete", onConfirm)
}

// OpenWithAction shows the popup like Open, with a button named after action, e.g. "Discard", for confirming.
func (m *Model) OpenWithAction(title, message, action string, onConfirm tea.Cmd) {
	m.title = title
	m.message = message
	m.onConfirm = onConfirm
	m.action = action
	m.choice = newChoice(action)
}

func (m *Model) IsOpen() bool {
	return m.choice != nil
}

func (m *Model) close() {
	m.choice = nil
	m.onConfirm = nil
}

// Intercept takes msg while the popup is open: a key press goes to Update, a mouse event is dropped so it
// does not reach the page below. It reports whether msg was taken.
func (m *Model) Intercept(msg tea.Msg) (tea.Cmd, bool) {
	if !m.IsOpen() {
		return nil, false
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.Update(msg), true
	case tea.MouseMsg:
		return nil, true
	}
	return nil, false
}

// Update handles a key press while the popup is open and returns the action
// to run once confirmed.
func (m *Model) Update(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "f2":
		m.close()
		return nil
	case "enter":
		confirmed := m.choice.GetValue().(bool)
		cmd := m.onConfirm
		m.close()
		if confirmed {
			return cmd
		}
		return nil
	}
	choice, _ := m.choice.Update(msg)
	if c, ok := choice.(*huh.Confirm); ok {
		m.choice = c
	}
	return nil
}

// View draws the popup centered on top of base when open, otherwise it returns base.
func (m *Model) View(base string, width, height int) string {
	if !m.IsOpen() {
		return base
	}
	w := min(maxWidth, max(20, width-8))
	modal := styles.Help.Modal.Render(lg.JoinVertical(lg.Left,
		styles.Help.Title.Render(m.title),
		"",
		lg.NewStyle().Width(w).Foreground(styles.Current.Text).Render(m.message),
		"",
		m.choice.View(),
		"",
		styles.Help.Footer.Width(w).Render(m.acceptKey()+" "+strings.ToLower(m.action)+" · c cancel · enter confirm · esc close"),
	))
	return ui.Overlay(base, modal, width, height)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{Name: "Confirm", Keybinding: "enter"},
		{Name: "Select Cancel", Keybinding: "c"},
		{Name: "Select " + m.action, Keybinding: m.acceptKey()},
		{Name: "Close", Keybinding: "esc"},
	}
}

// acceptKey is the first letter of the action, "c" is for cancelling.
func acceptKey(action string) string {
	return strings.ToLower(action[:1])
}

func (m *Model) acceptKey() string {
	return acceptKey(m.action)
}

func newChoice(action string) *huh.Confirm {
	c := huh.NewConfirm().
		Inline(true).
		Affirmative(action + "!").
		Negative("Cancel.").
		WithButtonAlignment(lg.Left).
		WithKeyMap(&huh.KeyMap{
			Confirm: huh.ConfirmKeyMap{
				Toggle: key.NewBinding(key.WithKeys("h", "l", "right", "left", "tab", "shift+tab")),
				Accept: key.NewBinding(key.WithKeys(acceptKey(action))),
				Reject: key.NewBinding(key.WithKeys("c")),
			},
		}).(*huh.Confirm)
	c.WithTheme(styles.Huh)
	c.Focus()
	return c
}
