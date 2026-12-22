package configs_page

import (
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	lg "charm.land/lipgloss/v2"
)

const maxModalWidth = 72

// editModal edits the value of one topic config. It stays open until the update
// succeeds, so a rejected value can be corrected instead of typed again.
type editModal struct {
	topic    string
	key      string
	current  string
	value    string
	input    *huh.Input
	updating bool
	err      string
}

// editClosedMsg is returned by the modal when the user closes it.
type editClosedMsg struct{}

func newEditModal(topic, key, current string) *editModal {
	m := &editModal{topic: topic, key: key, current: current, value: current}
	m.input = huh.NewInput().
		Value(&m.value).
		Title("New value")
	m.input.WithTheme(styles.Huh)
	m.input.Init()
	m.input.Focus()
	return m
}

// Update handles a key press and returns the update to run once the value is submitted.
func (m *editModal) Update(msg tea.KeyPressMsg, updater kadmin.ConfigUpdater) tea.Cmd {
	// the update cannot be cancelled once sent
	if m.updating {
		return nil
	}
	switch msg.String() {
	case "esc":
		return func() tea.Msg { return editClosedMsg{} }
	case "enter":
		m.updating = true
		m.err = ""
		update := kadmin.TopicConfigToUpdate{Topic: m.topic, Key: m.key, Value: m.value}
		return func() tea.Msg { return updater.UpdateConfig(update) }
	}
	input, cmd := m.input.Update(msg)
	if i, ok := input.(*huh.Input); ok {
		m.input = i
	}
	return cmd
}

// failed shows why the update was rejected and lets the user correct the value.
func (m *editModal) failed(reason string) {
	m.updating = false
	m.err = reason
}

// View renders the modal sized to fit within the given window width.
func (m *editModal) View(windowWidth int) string {
	width := min(maxModalWidth, max(20, windowWidth-8))
	m.input.WithWidth(width)

	footer := "enter update · esc close"
	if m.updating {
		footer = "updating…"
	}

	parts := []string{
		styles.Help.Title.Render("Edit " + m.key),
		"",
		lg.NewStyle().Width(width).Render(
			styles.Help.Footer.Render("Current value ") + styles.Help.Desc.Render(m.current)),
		"",
		m.input.View(),
	}
	if m.err != "" {
		parts = append(parts, styles.Notifier.Error.UnsetMarginLeft().Width(width).Render(m.err))
	}
	parts = append(parts, "", styles.Help.Footer.Width(width).Render(footer))
	return styles.Help.Modal.Render(lg.JoinVertical(lg.Left, parts...))
}

func (m *editModal) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{Name: "Update", Keybinding: "enter"},
		{Name: "Close", Keybinding: "esc"},
	}
}
